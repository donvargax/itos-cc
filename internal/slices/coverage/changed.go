package coverage

import (
	"context"
	"errors"

	"github.com/donvargax/itos-cc/internal/cli"
)

// Changed is coverage changed's command line.
type Changed struct {
	Base            string `name:"base" required:"" placeholder:"REF" help:"the branch, tag or commit the pull request is against, such as origin/main; its merge base with HEAD is what the changed lines are counted from"`
	ScenarioCommand string `name:"scenario-command" placeholder:"CMD" help:"the command, a shell line, that runs the scenarios against the project's binaries built with coverage; overrides coverage.scenario_command"`
	UnitOnly        bool   `name:"unit-only" help:"run the unit tests alone, whatever coverage.scenario_command says"`
	JSON            bool   `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
}

// Contract is what coverage changed's help says beyond its flags.
func (Changed) Contract() cli.Contract {
	return cli.Contract{
		About: `
Measures the Go module's coverage as coverage floors does (the unit tests,
and the scenario command when one is named, merged by statement block), then
intersects it with the lines the working tree adds or changes against --base's
merge base with HEAD, read from git diff -U0, and reports each changed line
that holds a statement no test ran, as ranges of consecutive lines per file,
worst first: the range with the most lines first, then by file and line. A
blank line, a comment, a deleted line and a file the coverage has no figures
for are never reported.

It is report-only: it holds no floor and exits 0 whenever it could measure,
however many ranges it reports. A --base that is no commit, or a folder in no
git repository, stops it before any test runs.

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
			"coverage.tests-failed     the unit tests failed: their output on stderr",
			"coverage.build-failed     the binaries could not be built with coverage",
			"coverage.scenario-failed  the scenario command failed: command",
			"coverage.no-module        no Go module in the working directory",
			"config.invalid            itos-cc.yaml's coverage key cannot be used: file, key",
			"flags.conflict            --unit-only with --scenario-command: flag",
		},
		Exits: []cli.Exit{
			{Code: 0, Meaning: "the changed lines were measured, whatever they report"},
			{Code: cli.CodeNo, Meaning: "a unit test, the build or the scenario command failed"},
			{Code: cli.CodeUsage, Meaning: "a usage or config error, or a --base that is no commit"},
			{Code: cli.CodeEnvironment, Meaning: "no go tool, no Go module here, or no git repository"},
		},
		Examples: []string{
			"itos-cc coverage changed --base origin/main",
			"itos-cc coverage changed --base origin/main --scenario-command 'go test -tags scenarios ./features'",
			"itos-cc coverage changed --base origin/main --json",
		},
	}
}

// Run is not written yet.
func (c Changed) Run(_ context.Context, ui *cli.UI, _ Handler) int {
	return ui.Emit(c.JSON, struct{}{}, []*cli.Problem{cli.Internal(errors.New("coverage changed is not implemented"))})
}
