package tests

import (
	"context"
	"fmt"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// Check is tests smoke check's command line: the feature folder and the
// smoke tag, and whether it prints lines or the one object a script reads.
type Check struct {
	Features string `placeholder:"DIR" default:"features" help:"the folder of the feature files, from the project root"`
	SmokeTag string `name:"smoke-tag" placeholder:"TAG" default:"@smoke" help:"the tag that puts a scenario in the smoke set"`
	// ReportOnly reports findings without failing on them.
	ReportOnly bool `name:"report-only" help:"report the smoke set's problems without failing on them"`
	JSON       bool `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
}

// Contract is what the check's help says beyond its flags.
func (Check) Contract() cli.Contract {
	return cli.Contract{
		About: `
Holds the project to its smoke set, which is marked where the test lives, in
no list. A scenario tagged @smoke (or the tag --smoke-tag names) is in it; so
is a Go test function whose doc comment holds the line //itoscc:smoke, a
directive with no space after the slashes. It names each problem at once:

  - a feature file with a live scenario (not @wip) and no live @smoke one;
  - a @smoke tag on a @wip scenario.

A project with no feature file needs a //itoscc:smoke test in every package
with a unit test. The language is the project's: Go when go.mod is at its
root, its tests found by parsing the _test.go files, never by running go.

A problem fails the check when itos-cc.yaml declares checks: {smoke: true};
--report-only reports it and exits 0. With nothing declared the check only
reports.`,
		JSON: `"features", "scenarios", "unit_tests": how many feature files hold a @smoke scenario,
   how many @smoke scenarios there are, and how many smoke unit tests`,
		Rules: []string{
			"smoke.missing  a feature file with a live scenario has no live @smoke one, or, with no feature file, a package with a test has no //itoscc:smoke test: file",
			"smoke.wip      @smoke is on a @wip scenario: file, id (line when it has no ID)",
			"config.invalid itos-cc.yaml cannot be read: file, and key where one is at fault",
		},
		Exits: []cli.Exit{
			{Code: 0, Meaning: "the smoke set is complete and live, or its problems are only reported: --report-only, or no checks.smoke"},
			{Code: cli.CodeNo, Meaning: "the smoke set has a problem, with checks.smoke declared"},
			{Code: cli.CodeUsage, Meaning: "a flag is wrong, or itos-cc.yaml cannot be read"},
		},
		Examples: []string{
			"itos-cc tests smoke check",
			"itos-cc tests smoke check --features specs --smoke-tag @core --json",
		},
	}
}

// CheckQuery is what the check asks: the feature folder and the smoke tag.
type CheckQuery struct {
	Features string
	SmokeTag string
}

// Check holds the project to its smoke set, through the handler's ports.
func (h Handler) Check(ctx context.Context, q CheckQuery) (domain.Report, error) {
	project, err := domain.Gather(ctx, h.Files, h.Languages, q.Features)
	if err != nil {
		return domain.Report{}, err
	}
	return domain.Check(project, q.SmokeTag), nil
}

// result is the object --json prints beside schema and ok.
type result struct {
	Features  int `json:"features"`
	Scenarios int `json:"scenarios"`
	UnitTests int `json:"unit_tests"`
}

// Run holds the project to the smoke set the command line names, through h
// and with the context cmd made, and returns the exit code the UI gives what
// it found.
func (c Check) Run(ctx context.Context, ui *cli.UI, h Handler) int {
	tag := domain.Tag(c.SmokeTag)
	held, err := h.SmokeHeld(ctx)
	if err != nil {
		return ui.Emit(c.JSON, result{}, ui.Problems(err))
	}
	report, err := h.Check(ctx, CheckQuery{Features: c.Features, SmokeTag: tag})
	if err != nil {
		return ui.Emit(c.JSON, result{}, ui.Problems(err))
	}
	out := result{Features: report.Files, Scenarios: report.Scenarios, UnitTests: report.UnitTests}
	var problems []*cli.Problem
	for _, f := range report.Findings {
		p := problemOf(f, tag)
		p.Advisory = c.ReportOnly || !held
		problems = append(problems, p)
	}
	if len(problems) == 0 && !c.JSON {
		_, _ = fmt.Fprintf(ui.Stdout, "smoke set complete: %s, %s, %s\n",
			count(out.Features, "feature file", "feature files"), count(out.Scenarios, "scenario", "scenarios"), count(out.UnitTests, "unit test", "unit tests"))
	}
	return ui.Emit(c.JSON, out, problems)
}

func count(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// problemOf words a finding as a problem a person reads, tag being the smoke
// tag.
func problemOf(f domain.Finding, tag string) *cli.Problem {
	var message, fix string
	switch {
	case f.Rule == domain.Missing && f.Package:
		message = fmt.Sprintf("%s has a Test function and no %s test", f.Subject, domain.SmokeDirective)
		fix = fmt.Sprintf("Put the line %s in the doc comment of one test of the package that is central to it.", domain.SmokeDirective)
	case f.Rule == domain.Missing:
		message = fmt.Sprintf("%s has live scenarios and no live %s scenario", f.Subject, tag)
		fix = fmt.Sprintf("Tag one live scenario of the file %s, the one central to it.", tag)
	default:
		name := fmt.Sprintf("line %d", f.Line)
		if f.ID != "" {
			name = f.ID
		}
		message = fmt.Sprintf("%s of %s is tagged %s and @wip", name, f.Subject, tag)
		fix = fmt.Sprintf("Take %s off the scenario while it is @wip, or take @wip off once it is live.", tag)
	}
	p := cli.NewProblem(cli.CodeNo, f.Rule, message, fix).With("file", f.Subject)
	switch {
	case f.ID != "":
		p = p.With("id", f.ID)
	case f.Line > 0:
		p = p.With("line", f.Line)
	}
	return p
}
