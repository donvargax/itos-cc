// Package coverage is the coverage command group, a slice named for it: its
// one command so far, floors, runs a Go module's unit tests and scenario
// command and holds each package to a floor of its own. Run assembles the
// settings from itos-cc.yaml's coverage key and the command line, hands them
// to the domain, and words what came back; the Toolchain port runs the go
// tool.
//
// Command declares the group to cmd, which assembles it into its one model
// (ADR-0051), and Ports are the ports its handler is built over, which
// cmd's adapters satisfy.
package coverage

import (
	"context"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/slices/coverage/domain"
)

// Command is the coverage group as cmd assembles it: its name, the line the
// top-level help lists it by, and a fresh command line for each parser.
var Command = cli.Declaration{
	Name: "coverage",
	Help: "hold each Go package to a coverage floor over unit tests and scenarios together",
	New:  func() any { return &CLI{} },
}

// CLI is one invocation's coverage group and its subcommands.
type CLI struct {
	Floors  Floors  `cmd:"" help:"run the unit tests and a scenario command, merge their coverage by statement, and hold each package to its floor"`
	Changed Changed `cmd:"" help:"report the lines a pull request changes that no test covers, as workflow annotations and a step summary"`
}

// Contract is the group's description and examples.
func (CLI) Contract() cli.Contract {
	return cli.Contract{About: `
Measures a Go module's coverage per package and holds each package to a floor,
with no script of the project's own: coverage floors runs the unit tests,
and the scenario command against the project's binaries built with coverage,
and merges both by statement block.`, Examples: []string{
		"itos-cc coverage floors --report-only",
		"itos-cc coverage floors --scenario-command 'go test -tags scenarios ./features'",
		"itos-cc coverage changed --base origin/main",
	}}
}

// Handler is the group's application: the Measurer that measures the project
// and the text of itos-cc.yaml, each given by cmd. No value of a command
// line is read here.
type Handler struct {
	Measurer domain.Measurer
	// Config is the text of itos-cc.yaml, nil when there is no file.
	Config func(ctx context.Context) ([]byte, error)
	// Diff is what coverage changed's pull request changed, Env the
	// environment variable lookup it reads GITHUB_ACTIONS and
	// GITHUB_STEP_SUMMARY with, and Summary the file the latter names.
	Diff    domain.Diff
	Env     func(name string) string
	Summary domain.Appender
}

// Ports are what the coverage group reaches the world through, which cmd's
// adapters give it.
type Ports interface {
	FloorsMeasurer() domain.Measurer
	CoverageConfig(ctx context.Context) ([]byte, error)
	ChangedDiff() domain.Diff
	ChangedEnv() func(name string) string
	ChangedSummary() domain.Appender
}

// NewHandler is the handler over p's ports.
func NewHandler(_ context.Context, p Ports) (Handler, error) {
	return Handler{Measurer: p.FloorsMeasurer(), Config: p.CoverageConfig, Diff: p.ChangedDiff(), Env: p.ChangedEnv(), Summary: p.ChangedSummary()}, nil
}
