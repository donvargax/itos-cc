// Package fuzz is the fuzz command group, a slice named for it: its one
// command so far, run, explores every Go fuzz target of a module for a
// bounded time. Run assembles the settings from the command line, hands them
// to the domain, and words what came back; the Toolchain port runs the go
// tool.
//
// Command declares the group to cmd, which assembles it into its one model
// (ADR-0051), and Ports are the ports its handler is built over, which
// cmd's adapters satisfy.
package fuzz

import (
	"context"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/slices/fuzz/domain"
)

// Command is the fuzz group as cmd assembles it: its name, the line the
// top-level help lists it by, and a fresh command line for each parser.
var Command = cli.Declaration{
	Name: "fuzz",
	Help: "explore every Go fuzz target of a module for a bounded time, as a nightly job does",
	New:  func() any { return &CLI{} },
}

// CLI is one invocation's fuzz group and its subcommands.
type CLI struct {
	Run Run `cmd:"" help:"run every Go fuzz target alone for a bounded time, and name each failing input"`
}

// Contract is the group's description and examples.
func (CLI) Contract() cli.Contract {
	return cli.Contract{About: `
Explores a Go module's fuzz targets, with no loop of the project's own:
go test replays a target's seeds on every run, and go test -fuzz takes one
target of one package at a time, so fuzz run runs each one in turn.`, Examples: []string{
		"itos-cc fuzz run --fuzztime 60s",
	}}
}

// Handler is the group's application: the go tool and the findings file's
// port, each given by cmd. No value of a command line is read here.
type Handler struct {
	Toolchain domain.Toolchain
	Findings  domain.Findings
	// FuzzHeld is checks.fuzz.
	FuzzHeld func(ctx context.Context) (bool, error)
}

// Ports are what the fuzz group reaches the world through, which cmd's
// adapters give it.
type Ports interface {
	FuzzToolchain() domain.Toolchain
	FuzzFindings() domain.Findings
	FuzzHeld(ctx context.Context) (bool, error)
}

// NewHandler is the handler over p's ports.
func NewHandler(_ context.Context, p Ports) (Handler, error) {
	return Handler{Toolchain: p.FuzzToolchain(), Findings: p.FuzzFindings(), FuzzHeld: p.FuzzHeld}, nil
}
