package coverage

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/slices/coverage/domain"
)

// Floors is coverage floors' command line.
type Floors struct {
	ScenarioCommand string   `name:"scenario-command" placeholder:"CMD" help:"the command, a shell line, that runs the scenarios against the project's binaries built with coverage; overrides coverage.scenario_command"`
	Count           []string `name:"count" sep:"," enum:"scenarios,units" default:"scenarios" placeholder:"LIST" help:"what counts toward the figures: scenarios (the default), units, or scenarios,units; without units no unit test runs"`
	Floor           *float64 `name:"floor" placeholder:"PERCENT" help:"the floor of every package no coverage.floors entry matches; overrides coverage.default_floor"`
	ReportOnly      bool     `name:"report-only" help:"print each package's figures and hold no floor, exiting 0"`
	JSON            bool     `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
}

// Contract is what coverage floors' help says beyond its flags.
func (Floors) Contract() cli.Contract {
	return cli.Contract{
		About: `
Builds the module's binaries (their main packages, the go package patterns of
coverage.binaries, ./... by default) with go build -cover into a folder and
runs the scenario command with that folder first on PATH, and named in
ITOS_CC_COVERAGE_BIN, and GOCOVERDIR set to the folder the binaries write to.
A scenario command may be a go test (godog included) that starts a binary by
name: GOFLAGS gains go test's -exec for itos-cc, which hands the test binary
the GOCOVERDIR go test would replace, so what the binaries run reaches the
measurement either way.

Only what the scenarios' binaries ran counts: the module's unit tests are not
run, and a package only they reach is at 0%, as one with statements and no
scenario is. With no scenario command, from coverage.scenario_command or
--scenario-command, the command is refused. Each package is held to its floor,
never pooled with another: its figure is rounded to one decimal before it is
compared, so 79.96% meets 80. A package with no statement is left out; a
package under no floor is shown, and never fails.

The floors are in itos-cc.yaml:

  coverage:
    scenario_command: go test -tags scenarios ./features
    binaries: ["./cmd/..."]
    default_floor: 50
    floors:
      - paths: ["internal/**/domain", "price"]
        floor: 80

paths are doublestar globs of a package's folder from the module root ("."
for the root package); the first entry that matches gives the floor, and
default_floor is the floor of every other package: with none, those packages
have no floor. Each package prints a line with its figure, its statements and
its floor. Each package below its floor is a problem naming it, its figure
and its floor. When none is, the command says every package under a floor
meets it, or that none is under one. --report-only holds no floor and
exits 0, so a project can adopt the measurement before it declares floors. A
failing build or scenario command fails the command, with what it said; so does one that
passes and leaves no coverage data, even with --report-only: only a binary built with go
build -cover while GOCOVERDIR is set, or one itos-cc built (first on PATH, named in
ITOS_CC_COVERAGE_BIN), writes it, and code a go test runs in its own process is not counted.

A pinned mise task needs no script:

  [tools]
  "github:donvargax/itos-cc" = "<version>"
  [tasks.coverage]
  run = "itos-cc coverage floors"`,
		JSON: `"packages": [{"name", "statements", "covered", "percent", "floor", "status"}], "summary": {"packages", "under_floor", "below"}, "report_only"
   status is "ok", "below" or "no-floor"; floor is null without one`,
		Rules: []string{
			"coverage.below-floor      a package is below its floor: argument (the package), measured, required",
			"coverage.build-failed     the binaries could not be built with coverage",
			"coverage.scenario-failed  the scenario command failed: command",
			"coverage.no-scenario-counters  the scenario command passed and no binary wrote coverage data: command",
			"coverage.no-module        no Go module in the working directory",
			"config.invalid            itos-cc.yaml's coverage key cannot be used: file, key",
			"coverage.tests-failed     the unit tests failed (--count units): their output on stderr",
			"coverage.no-scenario-command  no scenario command: coverage.scenario_command or --scenario-command is needed",
		},
		Exits: []cli.Exit{
			{Code: 0, Meaning: "every package under a floor meets it, or --report-only"},
			{Code: cli.CodeNo, Meaning: "a package is below its floor, or a unit test (--count units), the build or the scenario command failed or wrote no coverage data"},
			{Code: cli.CodeUsage, Meaning: "a usage or config error, or no scenario command"},
			{Code: cli.CodeEnvironment, Meaning: "no go tool, or no Go module here"},
		},
		Examples: []string{
			"itos-cc coverage floors --report-only",
			"itos-cc coverage floors --scenario-command 'go test -tags scenarios ./features' --floor 70",
			"itos-cc coverage floors --json",
		},
	}
}

type summary struct {
	Packages   int `json:"packages"`
	UnderFloor int `json:"under_floor"`
	Below      int `json:"below"`
}

type result struct {
	Packages   []domain.Package `json:"packages"`
	Summary    summary          `json:"summary"`
	ReportOnly bool             `json:"report_only"`
}

// Run measures the module through h under ctx and prints the figures, then
// each package below its floor as a problem.
func (c Floors) Run(ctx context.Context, ui *cli.UI, h Handler) int {
	out := result{Packages: []domain.Package{}, ReportOnly: c.ReportOnly}
	text, err := h.Config(ctx)
	if err != nil {
		return ui.Emit(c.JSON, out, ui.Problems(err))
	}
	settings, err := ParseSettings(text)
	if err != nil {
		return ui.Emit(c.JSON, out, ui.Problems(err))
	}
	if p := applyCount(&settings, c.ScenarioCommand, c.Count); p != nil {
		return ui.Emit(c.JSON, out, []*cli.Problem{p})
	}
	packages, err := domain.Run(ctx, h.Measurer, settings, ui.Stderr)
	if err != nil {
		return ui.Emit(c.JSON, out, []*cli.Problem{failure(err)})
	}
	var below []domain.Package
	if c.ReportOnly {
		for i := range packages {
			packages[i].Status = domain.NoFloor
		}
	} else {
		packages, below = domain.Hold(packages, settings, c.Floor)
	}
	out.Packages = append(out.Packages, packages...)
	out.Summary.Packages, out.Summary.Below = len(packages), len(below)
	for _, p := range packages {
		if p.Floor != nil {
			out.Summary.UnderFloor++
		}
		if !c.JSON {
			_, _ = fmt.Fprintln(ui.Stdout, line(p))
		}
	}
	var problems []*cli.Problem
	for _, p := range below {
		problems = append(problems, belowFloor(p))
	}
	if !c.JSON {
		_, _ = fmt.Fprintln(ui.Stdout, verdict(c.ReportOnly, len(packages), out.Summary.UnderFloor, len(below)))
	}
	return ui.Emit(c.JSON, out, problems)
}

func line(p domain.Package) string {
	floor := "no floor"
	if p.Floor != nil {
		floor = fmt.Sprintf("floor %.1f%%", *p.Floor)
	}
	return fmt.Sprintf("%s: %.1f%%, %d of %d statements, %s", p.Name, p.Percent, p.Covered, p.Statements, floor)
}

func verdict(reportOnly bool, packages, under, below int) string {
	switch {
	case reportOnly:
		return fmt.Sprintf("report only: no floor is held; %d %s measured", packages, plural(packages))
	case packages == 0:
		return "no package has a statement: nothing is under a floor"
	case under == 0:
		return "no package is under a floor"
	case below == 0:
		return fmt.Sprintf("all %d %s under a floor meet it", under, plural(under))
	}
	return fmt.Sprintf("%d of %d %s under a floor are below it", below, under, plural(under))
}

func plural(n int) string {
	if n == 1 {
		return "package"
	}
	return "packages"
}

func belowFloor(p domain.Package) *cli.Problem {
	return cli.NewProblem(cli.CodeNo, "coverage.below-floor",
		fmt.Sprintf("%s is at %.1f%%, below its floor of %.1f%% (%d of %d statements)", p.Name, p.Percent, *p.Floor, p.Covered, p.Statements),
		"Add a scenario that runs it: only what the scenarios' binaries run counts.").
		With("argument", p.Name).With("measured", p.Percent).With("required", *p.Floor)
}

// failure words an error of a run as a problem: what the tests, the build or
// the scenario command did, or why the go tool could not run.
func failure(err error) *cli.Problem {
	var tests domain.TestsFailed
	var build domain.BuildFailed
	var scenario domain.ScenarioFailed
	var empty domain.NoScenarioCounters
	switch {
	case errors.As(err, &empty):
		return cli.NewProblem(cli.CodeNo, "coverage.no-scenario-counters", fmt.Sprintf("the scenario command %q ran and no binary wrote coverage data", empty.Command),
			"Only a binary built with go build -cover while GOCOVERDIR is set, or a binary itos-cc built (first on PATH, named in ITOS_CC_COVERAGE_BIN), is counted; code a go test runs in its own process is not.").With("command", empty.Command)
	case errors.As(err, &scenario):
		return cli.NewProblem(cli.CodeNo, "coverage.scenario-failed", fmt.Sprintf("the scenario command %q %s", scenario.Command, ended(scenario.Err)),
			"Fix the scenarios; their output is above.").With("command", scenario.Command)
	case errors.As(err, &tests):
		return cli.NewProblem(cli.CodeNo, "coverage.tests-failed", "the unit tests failed ("+ended(tests.Err)+")", "Fix them; the go test output is above.")
	case errors.As(err, &build):
		return cli.NewProblem(cli.CodeNo, "coverage.build-failed", "the binaries could not be built with coverage ("+ended(build.Err)+")", "Fix the build; its output is above.")
	case errors.Is(err, domain.ErrNoModule):
		return cli.NewProblem(cli.CodeEnvironment, "coverage.no-module", strings.TrimSpace(err.Error()), "Run it in a Go module's folder.")
	case errors.Is(err, exec.ErrNotFound):
		return cli.NewProblem(cli.CodeEnvironment, "coverage.no-go", err.Error(), "Install Go.")
	}
	return cli.Internal(err)
}

// ended is how a command ended: "exited 3", or the error.
func ended(err error) string {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return fmt.Sprintf("exited %d", exit.ExitCode())
	}
	return err.Error()
}

// applyCount settles what counts: scenarios, units or both, the list of
// --count. Without units no unit test runs; with scenarios and no scenario
// command, from flag or settings, the run is refused naming the setting;
// with units alone the scenario command is dropped.
func applyCount(settings *domain.Settings, flag string, count []string) *cli.Problem {
	scenarios := false
	for _, what := range count {
		switch what {
		case "scenarios":
			scenarios = true
		case "units":
			settings.Units = true
		}
	}
	if !scenarios {
		settings.ScenarioCommand = ""
		return nil
	}
	if flag != "" {
		settings.ScenarioCommand = flag
	}
	if settings.ScenarioCommand == "" {
		return noScenarioCommand()
	}
	return nil
}

// noScenarioCommand is the refusal of a run with no scenario command: only
// what the scenarios' binaries run counts, so there is nothing to measure.
func noScenarioCommand() *cli.Problem {
	return cli.NewProblem(cli.CodeUsage, "coverage.no-scenario-command",
		"no scenario command: coverage.scenario_command in itos-cc.yaml and --scenario-command name none",
		"Set coverage.scenario_command, or pass --scenario-command, to the shell line that runs the scenarios.")
}
