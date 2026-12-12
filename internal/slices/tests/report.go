package tests

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// stepSummaryEnv names the variable that gives GitHub Actions' step summary
// file.
const stepSummaryEnv = "GITHUB_STEP_SUMMARY"

// noModuleNote is what tests report says on stderr when it keys Go tests with
// no go.mod in the working directory.
const noModuleNote = "itos-cc: no go.mod in the working directory, so the tests are keyed by import path; " +
	"tests plan's ./pkg names will not match them; run report in the module's checkout.\n"

// Report is tests report's command line: the report to read, how it is
// written, where its times and summary go, and the red-nightly mode.
type Report struct {
	Input      []string `arg:"" optional:"" name:"FILE" help:"the report to read, - or none for standard input; with --nightly-red, JOB=FILE for each job"`
	Format     string   `placeholder:"go|cucumber" help:"how the report is written (default: told from its first character)"`
	Timings    string   `placeholder:"FILE" help:"merge the run's times into this timings file, creating it when it is missing"`
	Passed     string   `placeholder:"FILE" help:"write the checks the run passed to this file: the schema 1 checks file tests plan --prior-checks reads"`
	Features   string   `placeholder:"DIR" default:"features" help:"the folder of the feature files, from the project root, which --passed reads to count the rows of an outline"`
	Summary    string   `placeholder:"FILE" help:"append the Markdown summary to this file, as well as to $GITHUB_STEP_SUMMARY"`
	NightlyRed bool     `name:"nightly-red" help:"print the issue body of a red nightly: each JOB=FILE's failing tests, a section per job"`
	JSON       bool     `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
}

// Contract is what the report's help says beyond its flags.
func (Report) Contract() cli.Contract {
	return cli.Contract{
		About: `
Reads a test run's report: go test -json (JSON lines) or a Cucumber JSON
report, godog's, Cucumber.js's, behave's or Cucumber-JVM's, told apart by
the first character ([ is Cucumber, { is go test -json) unless --format
says. It prints the run's log, a list of the skipped tests with their
reasons, and a table of timings, slowest first.

--timings FILE merges the run's times, in seconds, into FILE and keeps the
times of other tests there; the plan reads the same file. The Markdown step
summary, the counts, each failing and skipped test and the 10 slowest, is
appended to $GITHUB_STEP_SUMMARY when it is set, and to --summary FILE.

--passed FILE writes the checks the run passed, for tests plan --prior-checks:
{"schema":1,"checks":[{"kind":"unit","package":"./pkg","name":"TestA"},
{"kind":"scenario","id":"@ID-X-01"}]}, one file for the one report read. A Go
test is a check when it is a top-level test that ended in pass, named by its
package from the module's go.mod and its name: a subtest, a package, a skip, a
failure and a test the report never saw end are none. A scenario is a check by
its @ID tag when every row of it passed: the one of a scenario, each Examples
row of an outline, counted in the live feature files of the checkout (--features).
A row that is missing, skipped, failed or repeated does not count, and a
partial scenario is none. Run it in the checkout the tests ran in.

--nightly-red prints, with no title, the issue body of a red nightly: a
## section for each JOB=FILE, listing the job's failing tests with their
file and the first lines of the failure.

Run it in the module's checkout: Go tests are keyed by their ./ path from the
module's go.mod, which it reads in the working directory. Without one they are
keyed by import path, the plan's ./pkg names will not match them, and with
--timings it says so on standard error.

It exits 0 when it read the report, whether tests failed or not: the test
step's own exit is the red signal. Paths are from the project root; a Go
test's package is its ./ path from the module.`,
		JSON: `"format", "passed", "failed", "skipped": the report's format and counts;
   "failures", "skips" and "slowest": the failing tests, the skipped tests with their reasons, and the 10 slowest`,
		Rules: []string{
			"report.unreadable      the file is not there, or does not parse as its format: file",
			"report.unknown-format  the input is neither go test -json nor Cucumber JSON: file",
			"report.args            a bad combination of arguments, or a JOB=FILE with no =: file",
			"timings.invalid        the timings file is not timings: file",
		},
		Exits: []cli.Exit{
			{Code: 0, Meaning: "the report was read, even with failing tests"},
			{Code: cli.CodeUsage, Meaning: "the input is unreadable or in an unknown format, or a flag is wrong"},
		},
		Examples: []string{
			"go test -json ./... | itos-cc tests report --timings .ci/timings.json",
			"itos-cc tests report go-scenarios-1.cucumber.json --summary summary.md",
			"itos-cc tests report go-unit-1.json --passed passed.json",
			"itos-cc tests report --nightly-red go-scenarios-1=go-scenarios-1.cucumber.json go-unit-1=go-unit-1.json",
		},
	}
}

// ReportQuery is what the report asks: where the input is and how it is
// written.
type ReportQuery struct {
	// File is the report's file, "" or "-" for Stdin.
	File   string
	Stdin  io.Reader
	Format domain.Format
}

// Report reads the report q names, through the handler's ports.
func (h Handler) Report(ctx context.Context, q ReportQuery) (domain.Run, error) {
	var data []byte
	if q.File == "" || q.File == "-" {
		if q.Stdin == nil {
			return domain.Run{}, fmt.Errorf("%w: no standard input", domain.ErrUnreadable)
		}
		var err error
		if data, err = io.ReadAll(q.Stdin); err != nil {
			return domain.Run{}, fmt.Errorf("%w: %v", domain.ErrUnreadable, err)
		}
	} else {
		text, found, err := h.Files.Read(ctx, q.File)
		if err != nil {
			return domain.Run{}, fmt.Errorf("%w: %v", domain.ErrUnreadable, err)
		}
		if !found {
			return domain.Run{}, fmt.Errorf("%w: it is not there", domain.ErrUnreadable)
		}
		data = text
	}
	gomod, _, err := h.Files.Read(ctx, "go.mod")
	if err != nil {
		return domain.Run{}, err
	}
	return domain.ReadReport(data, q.Format, domain.ModulePath(gomod))
}

// Merge merges run's times into the timings file, creating it.
func (h Handler) Merge(ctx context.Context, file string, run domain.Run) error {
	text, _, err := h.Files.Read(ctx, file)
	if err != nil {
		return err
	}
	timings, err := domain.ParseTimings(text)
	if err != nil {
		return err
	}
	timings.Merge(run)
	return h.Files.Write(ctx, file, timings.Encode())
}

// WritePassed writes the checks run passed to file. A scenario's rows are
// counted in the feature files under features.
func (h Handler) WritePassed(ctx context.Context, file, features string, run domain.Run) error {
	var found []domain.Feature
	if run.Format == domain.FormatCucumber {
		project, err := domain.ReadProject(ctx, h.Files, h.Languages, features)
		if err != nil {
			return err
		}
		found = project.Features
	}
	return h.Files.Write(ctx, file, run.Passed(found).Encode())
}

// Summarize appends run's Markdown summary to each file, once each.
func (h Handler) Summarize(ctx context.Context, run domain.Run, files ...string) error {
	done := map[string]bool{}
	for _, file := range files {
		if file == "" || done[file] {
			continue
		}
		done[file] = true
		if err := h.Files.Append(ctx, file, []byte(run.Summary())); err != nil {
			return err
		}
	}
	return nil
}

type failureJSON struct {
	Test    string   `json:"test"`
	File    string   `json:"file"`
	Failure []string `json:"failure"`
}

type skipJSON struct {
	Test   string `json:"test"`
	Reason string `json:"reason"`
}

type timingJSON struct {
	Test    string  `json:"test"`
	Seconds float64 `json:"seconds"`
}

// reportResult is the object --json prints beside schema and ok.
type reportResult struct {
	Format   string        `json:"format"`
	Passed   int           `json:"passed"`
	Failed   int           `json:"failed"`
	Skipped  int           `json:"skipped"`
	Failures []failureJSON `json:"failures"`
	Skips    []skipJSON    `json:"skips"`
	Slowest  []timingJSON  `json:"slowest"`
}

func resultOf(run domain.Run) reportResult {
	out := reportResult{Format: string(run.Format), Failures: []failureJSON{}, Skips: []skipJSON{}, Slowest: []timingJSON{}}
	out.Passed, out.Failed, out.Skipped = run.Counts()
	for _, t := range run.Failures() {
		file := t.File
		if !t.Scenario {
			file = t.FailureFile
		}
		out.Failures = append(out.Failures, failureJSON{Test: t.Label(), File: file, Failure: t.Failure})
	}
	for _, t := range run.SkippedTests() {
		out.Skips = append(out.Skips, skipJSON{Test: t.Label(), Reason: t.Reason})
	}
	for _, t := range run.Timed()[:min(10, len(run.Timed()))] {
		out.Slowest = append(out.Slowest, timingJSON{Test: t.Label(), Seconds: t.Seconds})
	}
	return out
}

// problemOfReport words a failure of reading a report as a problem a person
// reads, file being the report's name.
func problemOfReport(err error, file string) *cli.Problem {
	if file == "" || file == "-" {
		file = "standard input"
	}
	switch {
	case errors.Is(err, domain.ErrUnknownFormat):
		return cli.NewProblem(cli.CodeUsage, "report.unknown-format", fmt.Sprintf("%s is neither go test -json nor Cucumber JSON", file),
			"Give it go test -json's lines or a Cucumber JSON report, or say which with --format.").With("file", file)
	case errors.Is(err, domain.ErrUnreadable):
		return cli.NewProblem(cli.CodeUsage, "report.unreadable", fmt.Sprintf("%s cannot be read as a report: %s", file, strings.TrimPrefix(err.Error(), domain.ErrUnreadable.Error()+": ")),
			"Write the report to the file first: go test -json, or godog's --godog.format=cucumber:FILE.").With("file", file)
	}
	return nil
}

// Run reads the report the command line names, through h and with the
// context cmd made, and returns the exit code the UI gives what it found.
func (c Report) Run(ctx context.Context, ui *cli.UI, h Handler) int {
	format := domain.Format(c.Format)
	if format != "" && format != domain.FormatGo && format != domain.FormatCucumber {
		return ui.Emit(c.JSON, nil, []*cli.Problem{cli.NewProblem(cli.CodeUsage, "report.args", fmt.Sprintf("--format takes go or cucumber, and was given %q", c.Format),
			"Say --format go or --format cucumber, or leave it out.").With("file", "--format")})
	}
	if c.NightlyRed {
		return c.nightly(ctx, ui, h, format)
	}
	if len(c.Input) > 1 {
		return ui.Emit(c.JSON, nil, []*cli.Problem{cli.NewProblem(cli.CodeUsage, "report.args", "report reads one file",
			"Give one FILE, or - for standard input; --nightly-red takes a JOB=FILE for each job.").With("file", c.Input[1])})
	}
	file := ""
	if len(c.Input) == 1 {
		file = c.Input[0]
	}
	run, err := h.Report(ctx, ReportQuery{File: file, Stdin: ui.In, Format: format})
	if err != nil {
		p := problemOfReport(err, file)
		if p == nil {
			return ui.Emit(c.JSON, nil, ui.Problems(err))
		}
		return ui.Emit(c.JSON, nil, []*cli.Problem{p})
	}
	if !c.JSON {
		_, _ = io.WriteString(ui.Stdout, run.Text())
	}
	if c.Timings != "" && run.Format == domain.FormatGo {
		if _, found, err := h.Files.Read(ctx, "go.mod"); err == nil && !found {
			_, _ = io.WriteString(ui.Stderr, noModuleNote)
		}
	}
	if c.Passed != "" {
		if err := h.WritePassed(ctx, c.Passed, c.Features, run); err != nil {
			return ui.Emit(c.JSON, nil, ui.Problems(err))
		}
	}
	var problems []*cli.Problem
	if c.Timings != "" {
		if err := h.Merge(ctx, c.Timings, run); errors.Is(err, domain.ErrTimings) {
			problems = append(problems, cli.NewProblem(cli.CodeUsage, "timings.invalid", fmt.Sprintf("%s is not a timings file: %v", c.Timings, err),
				"Remove it to start over, or restore it from the cache or artifact that carried it.").With("file", c.Timings))
		} else if err != nil {
			return ui.Emit(c.JSON, nil, ui.Problems(err))
		}
	}
	if err := h.Summarize(ctx, run, c.Summary, h.Env(stepSummaryEnv)); err != nil {
		return ui.Emit(c.JSON, nil, ui.Problems(err))
	}
	return ui.Emit(c.JSON, resultOf(run), problems)
}

// nightly prints the issue body of a red nightly: a section for each
// JOB=FILE the command line gives, in the order it gives them.
func (c Report) nightly(ctx context.Context, ui *cli.UI, h Handler, format domain.Format) int {
	if len(c.Input) == 0 {
		return ui.Emit(false, nil, []*cli.Problem{cli.NewProblem(cli.CodeUsage, "report.args", "--nightly-red needs a JOB=FILE for each job",
			"Name each job and its report: --nightly-red go-unit-1=go-unit-1.json.").With("file", "--nightly-red")})
	}
	var sections []string
	for _, arg := range c.Input {
		job, file, ok := strings.Cut(arg, "=")
		if !ok || job == "" || file == "" {
			return ui.Emit(false, nil, []*cli.Problem{cli.NewProblem(cli.CodeUsage, "report.args", fmt.Sprintf("%s is no JOB=FILE", arg),
				"Name each job and its report: --nightly-red go-unit-1=go-unit-1.json.").With("file", arg)})
		}
		run, err := h.Report(ctx, ReportQuery{File: file, Stdin: ui.In, Format: format})
		if err != nil {
			p := problemOfReport(err, file)
			if p == nil {
				return ui.Emit(false, nil, ui.Problems(err))
			}
			return ui.Emit(false, nil, []*cli.Problem{p})
		}
		sections = append(sections, domain.NightlyJob(job, run))
	}
	_, _ = io.WriteString(ui.Stdout, strings.Join(sections, "\n"))
	return 0
}
