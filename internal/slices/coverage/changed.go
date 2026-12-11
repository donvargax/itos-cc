package coverage

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/slices/coverage/domain"
)

// The environment variables coverage changed reads: GITHUB_ACTIONS is
// "true" under GitHub Actions, and GITHUB_STEP_SUMMARY names the file a
// step's Markdown summary is appended to.
const (
	actionsEnv     = "GITHUB_ACTIONS"
	stepSummaryEnv = "GITHUB_STEP_SUMMARY"
)

// Changed is coverage changed's command line.
type Changed struct {
	Base            string   `name:"base" required:"" placeholder:"REF" help:"the branch, tag or commit the pull request is against, such as origin/main; its merge base with HEAD is what the changed lines are counted from"`
	ScenarioCommand string   `name:"scenario-command" placeholder:"CMD" help:"the command, a shell line, that runs the scenarios against the project's binaries built with coverage; overrides coverage.scenario_command"`
	Count           []string `name:"count" sep:"," enum:"scenarios,units" default:"scenarios" placeholder:"LIST" help:"what counts toward the figures: scenarios (the default), units, or scenarios,units; without units no unit test runs"`
	JSON            bool     `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
}

// Contract is what coverage changed's help says beyond its flags.
func (Changed) Contract() cli.Contract {
	return cli.Contract{
		About: `
Measures the Go module's coverage as coverage floors does (what the
scenario command's binaries ran, and no unit test), then
intersects it with the lines the working tree adds or changes against --base's
merge base with HEAD, read from git diff -U0, and reports each changed line
that holds a statement no scenario ran, as ranges of consecutive lines per file,
worst first: the range with the most lines first, then by file and line. A
blank line, a comment, a deleted line and a file the coverage has no figures
for are never reported.

It is report-only: it holds no floor and exits 0 whenever it could measure,
however many ranges it reports. A --base that is no commit, or a folder in no
git repository, stops it before any test runs; so does a run with no scenario
command, from coverage.scenario_command or --scenario-command.

Under GitHub Actions (GITHUB_ACTIONS=true) each range is a ::warning workflow
annotation, which the pull request's Files changed view shows on its lines,
worst first and no more than 10, the most GitHub shows for a step. Wherever
GITHUB_STEP_SUMMARY names a file, a Markdown table of every range, those past
the 10 too, is appended to it. Anywhere else each range is a text line,
file:first-last. With --json no annotation is printed, and the summary file
is still written.

A pinned workflow step needs no script:

  - run: itos-cc coverage changed --base origin/${{ github.base_ref }}`,
		JSON: `"base", "ranges": [{"file", "start", "end", "lines"}] (worst first, every one), "summary": {"ranges", "lines", "files"}`,
		Rules: []string{
			"coverage.bad-base         --base is no commit of this repository's history: flag",
			"coverage.no-repository    the project is in no git repository",
			"coverage.build-failed     the binaries could not be built with coverage",
			"coverage.scenario-failed  the scenario command failed: command",
			"coverage.no-scenario-counters  the scenario command passed and no binary wrote coverage data: command",
			"coverage.no-module        no Go module in the working directory",
			"config.invalid            itos-cc.yaml's coverage key cannot be used: file, key",
			"coverage.tests-failed     the unit tests failed (--count units): their output on stderr",
			"coverage.no-scenario-command  no scenario command: coverage.scenario_command or --scenario-command is needed",
		},
		Exits: []cli.Exit{
			{Code: 0, Meaning: "the changed lines were measured, whatever they report"},
			{Code: cli.CodeNo, Meaning: "the build or the scenario command failed, or the scenario command wrote no coverage data"},
			{Code: cli.CodeUsage, Meaning: "a usage or config error, no scenario command, or a --base that is no commit"},
			{Code: cli.CodeEnvironment, Meaning: "no go tool, no Go module here, or no git repository"},
		},
		Examples: []string{
			"itos-cc coverage changed --base origin/main",
			"itos-cc coverage changed --base origin/main --scenario-command 'go test -tags scenarios ./features'",
			"itos-cc coverage changed --base origin/main --json",
		},
	}
}

type changedSummary struct {
	Ranges int `json:"ranges"`
	Lines  int `json:"lines"`
	Files  int `json:"files"`
}

type changedResult struct {
	Base    string         `json:"base"`
	Ranges  []domain.Range `json:"ranges"`
	Summary changedSummary `json:"summary"`
}

// Run measures the module through h under ctx, and reports the changed lines
// no test covers: annotations under GitHub Actions, text elsewhere, or JSON;
// the step summary's table too where GITHUB_STEP_SUMMARY names a file.
func (c Changed) Run(ctx context.Context, ui *cli.UI, h Handler) int {
	out := changedResult{Base: c.Base, Ranges: []domain.Range{}}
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
	ranges, err := domain.Changed(ctx, h.Measurer, h.Diff, settings, c.Base, ui.Stderr)
	if err != nil {
		return ui.Emit(c.JSON, out, []*cli.Problem{changedFailure(c.Base, err)})
	}
	out.Ranges = append(out.Ranges, ranges...)
	out.Summary = tally(ranges)
	actions := h.Env(actionsEnv) == "true"
	summaryFile := h.Env(stepSummaryEnv)
	left := 0
	switch {
	case c.JSON:
	case actions:
		var shown []domain.Range
		shown, left = domain.Fit(ranges, domain.AnnotationCap)
		for _, r := range shown {
			_, _ = fmt.Fprintln(ui.Stdout, annotation(r))
		}
	default:
		for _, r := range ranges {
			_, _ = fmt.Fprintln(ui.Stdout, textLine(r))
		}
	}
	if !c.JSON {
		_, _ = fmt.Fprintln(ui.Stdout, changedVerdict(out.Summary, left, summaryFile != ""))
	}
	if summaryFile != "" {
		if err := h.Summary.Append(ctx, summaryFile, []byte(summaryTable(ranges, out.Summary))); err != nil {
			return ui.Emit(c.JSON, out, []*cli.Problem{cli.Internal(err)})
		}
	}
	return ui.Emit(c.JSON, out, nil)
}

// tally counts ranges, their lines and the files they are in.
func tally(ranges []domain.Range) changedSummary {
	s := changedSummary{Ranges: len(ranges)}
	files := map[string]bool{}
	for _, r := range ranges {
		s.Lines += r.Lines
		files[r.File] = true
	}
	s.Files = len(files)
	return s
}

// span is r's lines as a person reads them: "12-14", or "12" for one line.
func span(r domain.Range) string {
	if r.Start == r.End {
		return fmt.Sprint(r.Start)
	}
	return fmt.Sprintf("%d-%d", r.Start, r.End)
}

func counted(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// textLine is a range as a line of text: "calc/calc.go:12-14: 3 changed lines
// no test covers".
func textLine(r domain.Range) string {
	return fmt.Sprintf("%s:%s: %s no test covers", r.File, span(r), counted(r.Lines, "changed line", "changed lines"))
}

// changedVerdict is the line that ends the text: what was found and, under
// Actions when ranges were left out of the annotations, how many were
// annotated. summarised says a step summary lists them all.
func changedVerdict(s changedSummary, left int, summarised bool) string {
	if s.Ranges == 0 {
		return "no changed line is uncovered"
	}
	verdict := fmt.Sprintf("%s of uncovered changed lines (%s) in %s",
		counted(s.Ranges, "range", "ranges"), counted(s.Lines, "line", "lines"), counted(s.Files, "file", "files"))
	if left > 0 {
		verdict += fmt.Sprintf("; %d of %d ranges are annotated, the most GitHub shows for a step", s.Ranges-left, s.Ranges)
		if summarised {
			verdict += ", and the step summary lists all of them"
		}
	}
	return verdict
}

// annotation is r as a GitHub Actions ::warning workflow command.
func annotation(r domain.Range) string {
	return fmt.Sprintf("::warning file=%s,line=%d,endLine=%d,title=Uncovered changed lines::%s",
		escapeProperty(r.File), r.Start, r.End, escapeData(fmt.Sprintf("No test covers %s", annotated(r))))
}

// annotated is "this changed line" or "these 3 changed lines".
func annotated(r domain.Range) string {
	if r.Lines == 1 {
		return "this changed line"
	}
	return fmt.Sprintf("these %d changed lines", r.Lines)
}

// escapeData is text as a workflow command's message holds it.
func escapeData(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(s)
}

// escapeProperty is text as a workflow command's property holds it.
func escapeProperty(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C").Replace(s)
}

// summaryTable is the Markdown appended to the step summary: every range, in
// the order given, past the annotation cap too.
func summaryTable(ranges []domain.Range, s changedSummary) string {
	var b strings.Builder
	b.WriteString("### Uncovered changed lines\n\n")
	if len(ranges) == 0 {
		b.WriteString("No changed line is uncovered.\n\n")
		return b.String()
	}
	fmt.Fprintf(&b, "%s of changed lines that no test covers (%s) in %s, worst first.\n\n",
		counted(s.Ranges, "range", "ranges"), counted(s.Lines, "line", "lines"), counted(s.Files, "file", "files"))
	b.WriteString("| File | Lines | Count |\n| --- | --- | --- |\n")
	for _, r := range ranges {
		fmt.Fprintf(&b, "| `%s` | %s | %d |\n", strings.ReplaceAll(r.File, "|", `\|`), span(r), r.Lines)
	}
	b.WriteString("\n")
	return b.String()
}

// changedFailure words an error of coverage changed as a problem: a base or
// folder git cannot use, or what failure says of a run.
func changedFailure(base string, err error) *cli.Problem {
	switch {
	case errors.Is(err, domain.ErrBase):
		return cli.NewProblem(cli.CodeUsage, "coverage.bad-base", fmt.Sprintf("--base %q is no commit of this repository's history", base),
			"Name a branch, tag or commit this checkout has, such as origin/main; in CI, fetch enough history for the merge base.").With("flag", "--base")
	case errors.Is(err, domain.ErrNoRepository):
		return cli.NewProblem(cli.CodeEnvironment, "coverage.no-repository", "this folder is in no git repository", "Run it in the repository whose pull request is measured.")
	}
	return failure(err)
}
