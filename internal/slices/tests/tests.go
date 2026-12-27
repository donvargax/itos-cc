// Package tests is the tests command group, a slice named for it: which
// tests a project's CI runs, whatever the language. Scenarios are Gherkin
// feature files and their @ID-... tags; the @smoke tag, a commit's trailers
// and the diff of a range all name those IDs. The group's own domain,
// its domain subpackage, is language-neutral and reads the project only
// through its Files port; what differs by language, how its unit tests are
// found, sits behind its Language port, Go's the one adapter so far.
//
// Each subcommand's Run assembles its Query from the command line, the one
// copy of a command line's values, and hands it to the handler with the
// context cmd made. A failure of the ports is internal; what a check finds
// wrong is a problem the command reports through the UI.
//
// Command declares the group to cmd, which assembles it into its one model
// (ADR-0051), and Ports are the ports its handler is built over, which
// cmd's adapters satisfy.
package tests

import (
	"context"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// Command is the tests group as cmd assembles it: its name, the line the
// top-level help lists it by, and a fresh command line for each parser.
var Command = cli.Declaration{
	Name: "tests",
	Help: "which tests CI runs, whatever the language: the smoke set, a plan, a report, the strategy",
	New:  func() any { return &CLI{} },
}

// CLI is one invocation's tests group and its subcommands.
type CLI struct {
	Strategy Strategy `cmd:"" help:"report how a Go project follows the test strategy, warning only"`
	Smoke    Smoke    `cmd:"" help:"the smoke set: a @smoke scenario of each feature file, and unit tests"`
	Plan     Plan     `cmd:"" help:"plan the tests a change runs: the smoke set and what its commits and diff select, in sharded jobs"`
	Report   Report   `cmd:"" help:"read a test run's report: its log, skipped tests, timings, step summary and nightly issue body"`
}

// Contract is the group's description and examples.
func (CLI) Contract() cli.Contract {
	return cli.Contract{About: `
Decides which tests a project's CI runs, with no planner script of the
project's own. Scenarios are Gherkin .feature files and their @ID-... tags
whatever the language; the @smoke tag, a commit's trailers and the diff of a
range all name those IDs. What differs by language, how its unit
tests are named and found, is one adapter each; Go's is the first.
tests smoke check holds the smoke set, the @smoke scenarios and the
//itoscc:smoke tests, complete and live. tests report reads a run's go test -json
or Cucumber JSON report: its log, the skipped tests, timings, a step summary.
tests strategy reports how a Go project follows the test strategy.`, Examples: []string{
		"itos-cc tests smoke check",
		"itos-cc tests strategy",
		"itos-cc tests report unit.json --timings timings.json",
	}}
}

// Smoke is the smoke group: the smoke set's commands.
type Smoke struct {
	Check Check `cmd:"" help:"hold the smoke set, the @smoke scenarios and //itoscc:smoke tests, complete and live"`
}

// Contract is the smoke group's description and examples.
func (Smoke) Contract() cli.Contract {
	return cli.Contract{About: `
The smoke set: one live @smoke scenario of each feature file, which a push's
CI can run in place of every one, and the //itoscc:smoke unit tests of the
language's packages.`,
		Examples: []string{"itos-cc tests smoke check --json"}}
}

// Handler is the group's application: the project's files and the languages
// whose unit tests it reads, each given by cmd, which chooses the adapters
// behind them. No value of a command line is read here.
type Handler struct {
	Files     domain.Files
	Languages []domain.Language
	// History is the project's commits, the range a plan reads.
	History domain.History
	// Env is an environment variable's value, "" when it is not set.
	Env func(name string) string
	// SmokeHeld is checks.smoke, which the smoke check alone reads.
	SmokeHeld func(ctx context.Context) (bool, error)
	// Inspector and Coverage are what tests strategy reads and measures.
	Inspector domain.Inspector
	Coverage  domain.Coverage
}

// Ports are what the tests group reaches the world through, which cmd's
// adapters give it: the project's files and the languages' adapters.
type Ports interface {
	TestsFiles() domain.Files
	TestsLanguages() []domain.Language
	TestsHistory() domain.History
	TestsEnv() func(name string) string
	TestsInspector() domain.Inspector
	TestsCoverage() domain.Coverage
	SmokeHeld(ctx context.Context) (bool, error)
}

// NewHandler is the handler over p's files and languages.
func NewHandler(_ context.Context, p Ports) (Handler, error) {
	return Handler{Files: p.TestsFiles(), Languages: p.TestsLanguages(), History: p.TestsHistory(), Env: p.TestsEnv(), SmokeHeld: p.SmokeHeld, Inspector: p.TestsInspector(), Coverage: p.TestsCoverage()}, nil
}
