package fuzz

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/slices/fuzz/domain"
)

// Run is fuzz run's command line.
type Run struct {
	Fuzztime time.Duration `name:"fuzztime" default:"60s" placeholder:"DURATION" help:"how long each target is fuzzed, as go test -fuzztime takes it"`
	// ReportOnly reports failed targets without failing on them.
	ReportOnly bool     `name:"report-only" help:"report failed targets without failing on them"`
	Findings   string   `name:"findings" placeholder:"FILE" help:"append a 'fuzz input: PATH' line for each failing input to FILE"`
	JSON       bool     `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
	Packages   []string `arg:"" optional:"" name:"PACKAGES" help:"the packages to fuzz, as go list names them; the module's own, ./..., by default"`
}

// Contract is what fuzz run's help says beyond its flags.
func (Run) Contract() cli.Contract {
	return cli.Contract{
		About: `
Lists the Fuzz targets of each package with go test -list '^Fuzz', then runs
each alone with go test PKG -run '^$' -fuzz '^TARGET$' -fuzztime, so a
failing target never stops the next. The packages are the module's own,
./... as go list reads it, which leaves out vendor and testdata, or the ones
named; a package with no target is fine.

A failing target prints its failing input, the file go test -fuzz wrote
under the package's testdata/fuzz: its path from the working directory, what
it holds, and the line to commit it as a regression seed (git add its path).
--findings appends a "fuzz input: PATH" line for each to a file, which a
nightly's report can read. After every target has run the exit code is 1 if
any failed and itos-cc.yaml declares checks: {fuzz: true}; --report-only
reports them and exits 0, as a run with nothing declared does. Fuzzing is bounded by --fuzztime alone, and is for a nightly job,
not every push.`,
		JSON: `"fuzztime", "targets": [{"package", "target", "outcome", "duration_ms", "inputs": [{"path", "contents"}]}], "summary": {"packages", "targets", "failed"}
   outcome is "ok" or "failed"`,
		Rules: []string{
			"fuzz.failed   a target failed: argument (the target), package",
			"fuzz.no-go    no go tool on the PATH",
			"config.invalid itos-cc.yaml cannot be read: file, and key where one is at fault",
		},
		Exits: []cli.Exit{
			{Code: 0, Meaning: "every target ran and none failed, or there is none, or failures are only reported: --report-only, or no checks.fuzz"},
			{Code: cli.CodeNo, Meaning: "a target failed, with checks.fuzz declared"},
			{Code: cli.CodeUsage, Meaning: "a usage error, or itos-cc.yaml cannot be read"},
			{Code: cli.CodeEnvironment, Meaning: "no go tool"},
		},
		Examples: []string{
			"itos-cc fuzz run --fuzztime 30s ./internal/...",
			"itos-cc fuzz run --findings fuzz-findings.txt --json",
		},
	}
}

type summary struct {
	Packages int `json:"packages"`
	Targets  int `json:"targets"`
	Failed   int `json:"failed"`
}

type output struct {
	Fuzztime string          `json:"fuzztime"`
	Targets  []domain.Result `json:"targets"`
	Summary  summary         `json:"summary"`
}

// Run fuzzes the module through h under ctx, printing each target's result as
// it ends, then names every failing target as a problem.
func (c Run) Run(ctx context.Context, ui *cli.UI, h Handler) int {
	out := output{Fuzztime: c.Fuzztime.String(), Targets: []domain.Result{}}
	each := func(r domain.Result) {
		if !c.JSON {
			printResult(ui, r)
		}
	}
	held, err := h.FuzzHeld(ctx)
	if err != nil {
		return ui.Emit(c.JSON, out, ui.Problems(err))
	}
	results, err := domain.Run(ctx, h.Toolchain, c.Packages, c.Fuzztime, each)
	out.Targets = results
	if err != nil {
		return ui.Emit(c.JSON, out, []*cli.Problem{failure(err)})
	}
	var problems []*cli.Problem
	var lines strings.Builder
	packages := map[string]bool{}
	for _, r := range results {
		packages[r.Package] = true
		if r.Outcome != domain.Failed {
			continue
		}
		out.Summary.Failed++
		failed := cli.NewProblem(cli.CodeNo, "fuzz.failed", fmt.Sprintf("%s of %s failed", r.Target, r.Package),
			"Fix what its input shows, and commit the input as a regression seed.").With("argument", r.Target).With("package", r.Package)
		failed.Advisory = c.ReportOnly || !held
		problems = append(problems, failed)
		for _, in := range r.Inputs {
			lines.WriteString("fuzz input: " + in.Path + "\n")
		}
	}
	out.Summary.Packages, out.Summary.Targets = len(packages), len(results)
	if lines.Len() > 0 && c.Findings != "" {
		if err := h.Findings.Append(c.Findings, lines.String()); err != nil {
			return ui.Emit(c.JSON, out, append(problems, cli.Internal(err)))
		}
	}
	if !c.JSON {
		_, _ = fmt.Fprintln(ui.Stdout, verdict(out.Summary))
	}
	return ui.Emit(c.JSON, out, problems)
}

// printResult is a target's line, and for a failed one each failing input:
// its path, its contents and how to commit it.
func printResult(ui *cli.UI, r domain.Result) {
	status := "ok  "
	if r.Outcome == domain.Failed {
		status = "FAIL"
	}
	took := (time.Duration(r.DurationMS) * time.Millisecond).String()
	_, _ = fmt.Fprintf(ui.Stdout, "%s %s %s (%s)\n", status, r.Package, r.Target, took)
	for _, in := range r.Inputs {
		_, _ = fmt.Fprintf(ui.Stdout, "fuzz input: %s\n%s\ncommit it as a regression seed: git add %s\n", in.Path, strings.TrimRight(in.Contents, "\n"), in.Path)
	}
}

func verdict(s summary) string {
	if s.Targets == 0 {
		return "no fuzz targets"
	}
	return fmt.Sprintf("%d %s in %d %s: %d ok, %d failed", s.Targets, plural(s.Targets, "target"), s.Packages, plural(s.Packages, "package"), s.Targets-s.Failed, s.Failed)
}

func plural(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// failure words an error of a run as a problem: no go tool, or the tool
// failing, or the run's interrupt.
func failure(err error) *cli.Problem {
	if errors.Is(err, exec.ErrNotFound) {
		return cli.NewProblem(cli.CodeEnvironment, "fuzz.no-go", err.Error(), "Install Go.")
	}
	if errors.Is(err, cli.ErrInterrupted) {
		return cli.Interrupted()
	}
	return cli.Internal(err)
}
