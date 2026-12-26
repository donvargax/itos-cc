package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/metricsdir"
	"github.com/donvargax/itos-cc/internal/project"
	"github.com/donvargax/itos-cc/internal/slices/graph"
	"github.com/donvargax/itos-cc/internal/slices/mutation/adapters/settings"
	snapport "github.com/donvargax/itos-cc/internal/snapshot/port"
	"github.com/donvargax/itos-cc/internal/workdir"
	"github.com/donvargax/itos-cc/server"
)

var serveCommand = &command{
	name:     "serve",
	summary:  "live architecture graph and metrics over HTTP, for the viewer",
	synopsis: "[options] [repo ...]",
	about: `
Serves the architecture of one or more repositories for the viewer:

  GET /             the viewer this binary was built with, or --ui's
  GET /api/graph    repositories, directories, modules, functions, and
                    their dependencies and metrics, as JSON
  GET /api/events   server-sent events: the graph version, on every change
  GET /api/source   ?repo=NAME&file=PATH, the text of a file in the graph

Sources and .metrics snapshots are watched: saving a file updates
complexity and dependencies at once, and rerunning crap, mutate, or dry
updates their numbers. Listens on localhost only, until interrupted.`,
	flags: []flagSpec{
		opt("port", intFlag, "N", "7070", "port to listen on"),
		opt("ui", stringFlag, "DIR", "", "directory of a viewer to serve at / instead of the one built in, such as viewer/dist"),
		opt("interval", durationFlag, "D", "500ms", "how often to check for changes"),
	},
	json: `"address" once it stops`,
	rules: []string{
		"serve.port-in-use      the port is taken: port",
		"serve.repo-unreadable  a repository cannot be read",
	},
	exits: []exitDoc{
		{cli.CodeTemporary, "the port is in use; it may be free later"},
		{cli.CodeUsage, "a usage error: a bad flag, or a repository that cannot be read"},
	},
	examples: []string{
		"itos-cc serve .",
		"itos-cc serve --ui viewer/dist .",
		"itos-cc serve --port 8080 ../api ../web",
	},
	run: runServe,
}

// runServe serves until an interrupt cancels ctx, the command's, which
// shuts the server down: it then reports the address beside the
// interrupted problem, exit 130, as every interrupted command does
// (decision 38). Any other end of ctx's is the failure it is.
func runServe(ctx context.Context, in *invocation) (any, error) {
	roots := in.args
	if len(roots) == 0 {
		roots = []string{"."}
	}
	logger := log.New(os.Stderr, "itos-cc: ", 0)
	srv, err := newServer(ctx, roots, in.str("ui"), logger, in.adapters)
	if err != nil {
		return nil, cli.NewProblem(cli.CodeUsage, "serve.repo-unreadable", err.Error(), "Name repositories that exist.")
	}
	go srv.Watch(ctx, in.duration("interval"))

	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(in.integer("port")))
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, cli.NewProblem(cli.CodeTemporary, "serve.port-in-use", fmt.Sprintf("cannot listen on %s: %v", addr, err),
			"Stop what uses the port, or choose another with --port.").With("port", in.integer("port"))
	}
	httpServer := &http.Server{Handler: srv.Handler()} //nolint:gosec // serves 127.0.0.1 alone, for the person's own viewer; a header timeout would change how serve treats a slow client
	go shutdownWhenDone(ctx, httpServer)
	logger.Printf("serving %v on http://%s", roots, addr)
	if err := httpServer.Serve(listener); err != nil && err != http.ErrServerClosed {
		return nil, err
	}
	served := struct {
		Address string `json:"address"`
	}{addr}
	if ctx.Err() != nil {
		return served, context.Cause(ctx)
	}
	return served, nil
}

// newServer is the server of roots' graph, its first built under ctx,
// reading them from the disk (servedFrom) and asking mutation what check
// knows of their functions through a's snapshot readers, toolchain and
// fingerprints.
func newServer(ctx context.Context, roots []string, ui string, logger *log.Logger, a adapters) (*server.Server, error) {
	mutation, err := newGraphMutation(a.SnapshotReaders, a.Toolchain, a.Fingerprints)
	var b *graph.Builder
	if err == nil {
		reading := servedFrom(mutation)
		reading.Levels, err = servedLevels(roots)
		if err == nil {
			reading.Components, err = servedComponents(roots)
		}
		if err == nil {
			b, err = graph.NewBuilder(roots, reading)
		}
	}
	if err != nil {
		return nil, err
	}
	return server.New(ctx, servedGraph{b}, ui, logger)
}

// servedLevels are the graph.levels of the first of roots' itos-cc.yaml,
// read once as serve starts: serve does not watch the file.
func servedLevels(roots []string) ([]graph.Level, error) {
	if len(roots) == 0 {
		return nil, nil
	}
	text, err := settings.Read(project.RootOf(roots[0]))
	if err != nil {
		return nil, err
	}
	return graph.ParseLevels(text)
}

// servedComponents are the graph.components of the first of roots'
// itos-cc.yaml, read once as serve starts, as servedLevels reads the levels.
func servedComponents(roots []string) ([]graph.Component, error) {
	if len(roots) == 0 {
		return nil, nil
	}
	text, err := settings.Read(project.RootOf(roots[0]))
	if err != nil {
		return nil, err
	}
	return graph.ParseComponents(text)
}

// servedFrom is what serve reads repositories through: the disk, as
// internal/workdir's tree and surroundings and internal/metricsdir's store
// at each project root, the git top level of a repository's root
// (project.RootOf), and mutation.
func servedFrom(mutation graph.Mutation) graph.Reading {
	return graph.Reading{Tree: workdir.Tree{}, Surroundings: workdir.Surroundings{}, Store: func(top string) snapport.Store {
		return metricsdir.Store{RootDir: top}
	}, Mutation: mutation, Top: project.RootOf}
}

// servedGraph is server's Builder over the graph slice's: each graph built,
// with the files of each repository the source endpoint may serve.
type servedGraph struct{ *graph.Builder }

// Build is the builder's current graph and whether it changed, built under
// ctx.
func (s servedGraph) Build(ctx context.Context) (server.Graph, bool, error) {
	g, changed, err := s.Builder.Build(ctx)
	if err != nil {
		return server.Graph{}, false, err
	}
	return server.Graph{Version: g.Version, Body: g, Files: g.Files()}, changed, nil
}

// shutdownWhenDone shuts srv down once ctx is done, giving what it is
// serving 2 seconds to end: the shutdown's own context is ctx's, without
// its cancellation, which has already come.
func shutdownWhenDone(ctx context.Context, srv *http.Server) {
	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	// The command ends either way: what Shutdown could not end in its 2
	// seconds ends with the process.
	_ = srv.Shutdown(shutdown)
}
