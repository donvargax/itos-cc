package graph

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/donvargax/itos-cc/internal/cli"
	langport "github.com/donvargax/itos-cc/internal/lang/port"
	selport "github.com/donvargax/itos-cc/internal/selection/port"
	"github.com/donvargax/itos-cc/internal/snapshot"
	snapport "github.com/donvargax/itos-cc/internal/snapshot/port"
)

// Command is the graph command as cmd assembles it (ADR-0051): its name,
// the line the top-level help lists it by, and a fresh command line for
// each parser.
var Command = cli.Declaration{
	Name: "graph",
	Help: "write the architecture graph as .metrics/graph.json, for a viewer",
	New:  func() any { return &CLI{} },
}

// CLI is the graph command's command line: whether it prints the line a
// person reads or the one object a script reads, and whether its findings
// are only reported. It selects nothing, since the graph is the whole
// project's (q-95, D3).
type CLI struct {
	ReportOnly bool `name:"report-only" help:"report findings against graph.levels and succeed, instead of exiting 1"`
	JSON       bool `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
}

// Contract is what graph's help says beyond its flags: what it writes, the
// --json object a script reads, and every exit code it can return.
func (CLI) Contract() cli.Contract {
	return cli.Contract{
		About: `
Writes the architecture of the project as .metrics/graph.json, which a
viewer reads without asking itos-cc: its repository, directories, modules
and functions, the modules' import and HTTP edges, each function's
complexity and the coverage, CRAP, duplicates and mutation results the
other snapshots hold, its mutation results stale exactly when mutation
check calls them stale. The repository is named by its git remote origin's
repository name, or by its folder's without one. Every file of the project
is read, whatever itos-cc.yaml's exclude says. The file is sorted and holds
no time, so an unchanged project writes it byte for byte again.

itos-cc.yaml's graph.levels lists architectural levels from the highest
(policy) to the lowest (details), each with a name and paths, doublestar
globs from the project root: graph.levels: [{name: domain, paths:
["internal/**/domain/**"]}, {name: adapters, paths: ["internal/**/adapters/**"]}].
A file takes the first level whose glob matches it, and a module that of its
first file with one. An edge from a module at a higher level to one at a
lower level, against the Dependency Rule, is marked in graph.json with
"against_levels", and listed in the report. An
edge with an unlevelled end, or within one level, is not marked.

With levels, the report also names the modules no level holds, by id, and the
levels that hold no file, in their order, one that earlier levels shadow
entirely included; graph.json, /api/graph and --json hold them as
"unassigned_modules" and "empty_levels", each left out when empty.

Declared levels are held: an edge against them, a module no level holds and a
level that holds no file are findings, and any finding exits 1 with
graph.violations, after graph.json and the whole report are written.
--report-only reports the same and succeeds. Without levels graph only
measures, and succeeds.

Each module also holds "layer", computed from the dependencies with or
without levels: 0 for a module that depends on no other, else one above its
deepest direct dependency, the modules of a cycle sharing one; and "level",
the name of its declared level, or null. "rankings" lists every module by
"fan_in" (direct dependents), "blast_radius" (all dependents) and
"dependency_cone" (all dependencies), each {"id", "count"}, the largest
first and ties by id.

A group of at least two modules that each reach the others through imports
is an import cycle. The report lists each, its members by id and the
imports to cut, "cut: from -> to" meaning every import of "to" in "from",
and graph.json, /api/graph and --json hold them as "cycles", each
{"modules", "cuts": [{"from", "to"}]}, left out when there is none. Taking
the cuts out leaves no cycle; they are not promised to be the fewest. HTTP
edges and external dependencies make no cycle. A cycle is measured only: it
is no finding, and fails nothing.`,
		JSON: `"repositories", "modules", "functions", "edges"; with graph.levels, "against_levels", "unassigned_modules" and "empty_levels", each left out when empty; "cycles", left out without one`,
		Rules: []string{
			"graph.violations  the graph does not hold to graph.levels",
		},
		Exits: []cli.Exit{
			{Code: 0, Meaning: "no finding, no levels declared, or --report-only"},
			{Code: cli.CodeNo, Meaning: "a finding against graph.levels"},
			{Code: cli.CodeUsage, Meaning: "a usage error: a bad flag or an argument; or config.invalid: a graph.levels level with no name or no paths, or a path that is no pattern"},
		},
		Examples: []string{
			"itos-cc graph",
			"itos-cc graph --json",
			"itos-cc graph --report-only",
		},
	}
}

// Handler is the graph command's application: the tree it finds and reads
// the project's files in, what surrounds them, the store of the project's
// snapshots, whose root is the project's and which the graph is written
// to, mutation's judgment, and Origin, the URL of the git remote origin of
// the repository at a root, "" for none. cmd gives each through Ports
// (NewHandler).
type Handler struct {
	Tree         selport.Tree
	Surroundings langport.Surroundings
	Store        snapport.Store
	Mutation     Mutation
	Origin       func(ctx context.Context, root string) string
	// Config is the text of itos-cc.yaml at a root, nil for no file; nil
	// for no levels to read.
	Config func(ctx context.Context, root string) ([]byte, error)
}

// Ports are what the graph command reaches the world through, which cmd's
// adapters give it: the tree, the surroundings and the snapshot store every
// command reads through, the Mutation port bound to mutation's judgment, or
// why it cannot be, and the URL of a repository's git remote origin.
type Ports interface {
	SelectionTree() selport.Tree
	LangSurroundings() langport.Surroundings
	SnapshotStore() snapport.Store
	GraphMutation() (Mutation, error)
	RepositoryOrigin(ctx context.Context, root string) string
	GraphConfig(ctx context.Context, root string) ([]byte, error)
}

// NewHandler is the handler over p's ports; the Mutation port's failure is
// returned as p gave it.
func NewHandler(_ context.Context, p Ports) (Handler, error) {
	mutation, err := p.GraphMutation()
	if err != nil {
		return Handler{}, err
	}
	return Handler{Tree: p.SelectionTree(), Surroundings: p.LangSurroundings(), Store: p.SnapshotStore(), Mutation: mutation, Origin: p.RepositoryOrigin, Config: p.GraphConfig}, nil
}

// Written is what Handle wrote: the counts of the graph's repositories,
// modules, functions and edges.
type Written struct {
	Repositories int `json:"repositories"`
	Modules      int `json:"modules"`
	Functions    int `json:"functions"`
	Edges        int `json:"edges"`
	// Against lists the edges that point from a higher level of
	// graph.levels to a lower one, none, and not written, without levels.
	Against []AgainstEdge `json:"against_levels,omitempty"`
	// Cycles lists the groups of modules that import each other, none, and
	// not written, without any. A cycle alone is no finding.
	Cycles []Cycle `json:"cycles,omitempty"`
	Gaps
}

// AgainstEdge is one edge that points from a higher level to a lower one:
// its two modules and the levels they are at.
type AgainstEdge struct {
	From      string `json:"from"`
	FromLevel string `json:"from_level"`
	To        string `json:"to"`
	ToLevel   string `json:"to_level"`
}

// Handle builds the graph of the project whose root is the store's, under
// ctx, its repository named by its git remote origin (RepositoryName), and
// writes it to the store as graph.json, its version the snapshot format's.
// A failure to read the project stops it with nothing written; a failure
// to write returns the counts beside it.
func (h Handler) Handle(ctx context.Context) (Written, error) {
	root, failure := h.Store.Root(ctx)
	if failure != nil {
		return Written{}, failure
	}
	name := RepositoryName(h.Origin(ctx, root), filepath.Base(root))
	var levels []Level
	if h.Config != nil {
		text, err := h.Config(ctx, root)
		if err != nil {
			return Written{}, err
		}
		if levels, err = ParseLevels(text); err != nil {
			return Written{}, err
		}
	}
	b, err := NewBuilder([]string{root}, Reading{Tree: h.Tree, Surroundings: h.Surroundings, Store: func(string) snapport.Store { return h.Store },
		Mutation: h.Mutation, Top: func(string) string { return root }, Name: func(string) string { return name }, Levels: levels})
	if err != nil {
		return Written{}, err
	}
	g, _, err := b.Build(ctx)
	if err != nil {
		return Written{}, err
	}
	g.Version = snapshot.Version
	written := Written{Edges: len(g.Edges), Cycles: g.Cycles, Gaps: g.Gaps}
	for _, e := range g.Edges {
		if e.AgainstLevels != nil {
			written.Against = append(written.Against, AgainstEdge{From: e.From, FromLevel: e.AgainstLevels.From, To: e.To, ToLevel: e.AgainstLevels.To})
		}
	}
	for _, n := range g.Nodes {
		switch n.Kind {
		case "repo":
			written.Repositories++
		case "module":
			written.Modules++
		}
		written.Functions += len(n.Units)
	}
	if failure := h.Store.Write(ctx, "graph.json", g); failure != nil {
		return written, failure
	}
	return written, nil
}

// RepositoryName is the name of the repository whose git remote origin is
// url, as a forge names it: the last segment of its path, without .git;
// folder, its folder's name, when it has no remote or url names nothing.
func RepositoryName(url, folder string) string {
	name := strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(url), "/"), ".git")
	if i := strings.LastIndexAny(name, "/:\\"); i >= 0 {
		name = name[i+1:]
	}
	if name == "" {
		return folder
	}
	return name
}

// violations is the problem a run ends with when w holds a finding, none
// otherwise. Without levels w holds none.
func (w Written) violations() []*cli.Problem {
	if len(w.Against)+len(w.UnassignedModules)+len(w.EmptyLevels) == 0 {
		return nil
	}
	return []*cli.Problem{cli.NewProblem(cli.CodeNo, "graph.violations", "the graph does not hold to graph.levels",
		"Fix the dependencies or graph.levels in itos-cc.yaml, or run with --report-only.")}
}

// Run writes the graph through h with the context cmd made, and prints the
// line a person reads, or the object, or reports the failure it met, with
// the counts written before it in the object, and returns the exit code
// the UI gives it.
func (c CLI) Run(ctx context.Context, ui *cli.UI, h Handler) int {
	written, err := h.Handle(ctx)
	if err != nil {
		return ui.Emit(c.JSON, written, ui.Problems(err))
	}
	if !c.JSON {
		_, _ = fmt.Fprintf(ui.Stdout, "%d modules, %d functions and %d edges in .metrics/graph.json\n", written.Modules, written.Functions, written.Edges)
		if len(written.Against) > 0 {
			_, _ = fmt.Fprintf(ui.Stdout, "\ndependencies against the levels: %d, each from a higher level to a lower one\n", len(written.Against))
			for _, e := range written.Against {
				_, _ = fmt.Fprintf(ui.Stdout, "  %s (%s) -> %s (%s)\n", e.From, e.FromLevel, e.To, e.ToLevel)
			}
		}
		list(ui.Stdout, "modules no level holds", written.UnassignedModules)
		list(ui.Stdout, "levels that hold no file", written.EmptyLevels)
		listCycles(ui.Stdout, written.Cycles)
	}
	var problems []*cli.Problem
	if !c.ReportOnly {
		problems = written.violations()
	}
	return ui.Emit(c.JSON, written, problems)
}

// list writes names under heading and their count, nothing for none.
func list(w io.Writer, heading string, names []string) {
	if len(names) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "\n%s: %d\n", heading, len(names))
	for _, name := range names {
		_, _ = fmt.Fprintf(w, "  %s\n", name)
	}
}
