package tests

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// Plan is tests plan's command line: the range, or all, the shards and the
// timings.
type Plan struct {
	Range       []string `arg:"" optional:"" name:"FROM TO" help:"the commits of the change: FROM..TO, whose trailers and diff select tests; a FROM git cannot read plans the full suite"`
	Full        bool     `name:"full" help:"plan the whole suite, every live scenario and every package"`
	NoImporters bool     `name:"no-importers" help:"a changed non-test Go file selects no tests by itself, so a pull request plans the smoke set and what the change names; --full ignores it"`
	Shards      int      `placeholder:"N" default:"1" help:"split each kind of job into N jobs, balanced by the timings"`
	Timings     string   `placeholder:"FILE" help:"the timings file tests report writes, to balance the shards; one that is not there balances by count"`
	PriorChecks string   `name:"prior-checks" placeholder:"FILE" help:"the checks file tests report --passed writes: the unit tests and scenarios in it that the plan selects are left out, before the shards are balanced"`
	Features    string   `placeholder:"DIR" default:"features" help:"the folder of the feature files, from the project root"`
	SmokeTag    string   `name:"smoke-tag" placeholder:"TAG" default:"@smoke" help:"the tag of the scenarios that are the smoke set"`
	JSON        bool     `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
}

// Contract is what the plan's help says beyond its flags.
func (Plan) Contract() cli.Contract {
	return cli.Contract{
		About: `
Plans the tests a change runs, so a project's CI keeps no planner script: the
smoke set, and the tests the range FROM..TO selects, from git alone.

  - the commits' trailers: Scenarios: ID-CART-01, @ID-CART-02 (IDs with or
    without @, separated by commas or spaces, the trailer repeating) and, in
    Go, Test: ./internal/billing TestInvoiceTotal;
  - the diff of FROM..TO (git diff -U0), read on TO's version of each file: a
    scenario added or changed in a .feature file, any of its lines, its tags
    included; every live scenario of a file whose Feature line or Background
    changed; every live scenario when a Go file of the feature folder's
    package changed (its steps), a package that is never a unit job; a Test
    function added or changed in a _test.go file; a package's tests when a
    _test.go change falls outside any test function; and, for a changed
    non-test Go file of package P, the tests of P and of every package that
    imports it, directly or not, test imports included (go list -test -deps),
    unless --no-importers is given: then such a file selects nothing by itself;
  - the smoke set: every live scenario tagged @smoke (--smoke-tag) and every Go
    test whose doc comment holds the line //itoscc:smoke. No file lists it.

The plan is the full suite, with a reason for each cause, when FROM is no
commit git can read (a new branch's all-zero SHA, a rev outside the clone), a
trailer names a test the plan cannot read, an ID is no live scenario, or
go.mod, go.sum or a file under .github/workflows/ changed. A TO git cannot
read is an error. --full plans the whole suite at once and ignores
--no-importers, which suits a pull request's quick set: the smoke set and what
the change names, main's full run catching a break in an importer.

--shards N splits each kind of job into N jobs, balanced by --timings, longest
first, unknown tests at the median, or by count without it; scenarios are
sharded by scenario, unit tests by package. With --full, a package whose timings
hold per-test times is split by top-level test (a subtest stays with its test):
each timed test is its own unit, and the package's untimed tests are one
catch-all, go test ./pkg -skip '^(TestA|TestB)$', weighted at the median. Each
job's command is one shell
line, run with bash -c. Chained unit commands take go test's flags in the
job's shell, never through GOFLAGS for -json: GOFLAGS reaches every go a test
starts, and go env and go build take -json too. Put -json in a shell function
that wraps go test: go() { if [ "$1" = test ]; then shift; command go test
-json "$@"; else command go "$@"; fi; }. A flag no other go command takes,
such as -count=1, may go in GOFLAGS. A scenario job writes its Cucumber report to the job's report file;
the command comes from a template, which itos-cc.yaml can set:

  tests:
    go:
      scenarios: go test ./features -godog.tags={tags} -godog.format=cucumber:{report}

--prior-checks FILE leaves out what already passed: it reads the checks file
tests report --passed writes (schema 1: {"schema":1,"checks":[{"kind":"unit",
"package":"./pkg","name":"TestA"},{"kind":"scenario","id":"@ID-X-01"}]}) and
removes those unit tests and scenarios from the plan, whatever selected them,
before the jobs are balanced and their commands written. A package selected
whole keeps its other tests (go test -skip for the ones that passed, listed as
the test's "except") and is no job when all of its tests passed; the smoke
scenarios run by their IDs, not their tag, once one of them is left out. A check
the plan does not select changes nothing, and a plan with nothing left has no
jobs. The caller decides which checks apply: this command does not know the
tree or the environment they passed in, so give it only checks that passed on
the same tree in an equivalent environment, and run the checks of any other kind
yourself.

{tags} is the shell-quoted, comma-joined godog tags, the smoke tag and the named
@IDs ('@smoke,@ID-CART-07'; with --full the shard's own @IDs), {ids} the IDs
without @ and separated by spaces, {report} the job's report file. Without --json, each job
is a line, its name and its command, then the reasons.`,
		JSON: `"full": whether the plan is the whole suite; "reasons": why it is, when it fell back; "importers": false when --no-importers was on, else true;
   "jobs": each with "name" (<language>-<kind>-<n>), "language", "kind" (scenarios or unit),
   "shard" ({"index", "of"}), "scenarios" (id, file, sources) or "tests" (package, name, "" for
   the whole package or a catch-all, "except" the tests a catch-all leaves out, sources,
   "weight" in seconds), "weight" (the sum, in seconds), "command", and for scenarios "report"`,
		Rules: []string{
			"plan.args          the range and --full are given together or neither, or a flag is out of range",
			"plan.bad-rev       TO is no commit git can read: rev",
			"plan.no-git        the project is in no git repository, and the range needs one",
			"plan.no-language   the project is of no language a plan reads (Go: a go.mod at the root)",
			"timings.invalid    the timings file is not timings: file",
			"checks.invalid     the --prior-checks file is not there, or is not a schema 1 checks file: file",
			"config.invalid     the tests key of itos-cc.yaml cannot be read: file",
		},
		Exits: []cli.Exit{
			{Code: 0, Meaning: "the plan was made, the full suite included"},
			{Code: cli.CodeUsage, Meaning: "a bad flag, a TO git cannot resolve, or an unreadable timings or itos-cc.yaml file"},
			{Code: cli.CodeEnvironment, Meaning: "the project is in no git repository"},
		},
		Examples: []string{
			"itos-cc tests plan --full --shards 4 --timings .ci/timings.json --json",
			"itos-cc tests plan origin/main HEAD --json",
			"itos-cc tests plan origin/main HEAD --no-importers --prior-checks matched.json --json",
		},
	}
}

// PlanQuery is what the plan asks.
type PlanQuery struct {
	From, To string
	Full     bool
	// NoImporters turns off the importer expansion of a changed source file.
	NoImporters bool
	Shards      int
	Timings     string
	PriorChecks string
	Features    string
	SmokeTag    string
}

// ErrBadQuery is a query no plan answers: its words are the problem's.
var ErrBadQuery = errors.New("plan.args")

// ErrNoLanguage is a project of no language the plan reads.
var ErrNoLanguage = errors.New("no language")

// Plan makes the plan q asks, through the handler's ports.
func (h Handler) Plan(ctx context.Context, q PlanQuery) (domain.Plan, error) {
	project, err := domain.ReadProject(ctx, h.Files, h.Languages, q.Features)
	if err != nil {
		return domain.Plan{}, err
	}
	var language domain.Language
	for _, l := range h.Languages {
		if l.Name() == project.Language {
			language = l
		}
	}
	if language == nil {
		return domain.Plan{}, ErrNoLanguage
	}
	in := domain.PlanInput{Full: q.Full, Language: language, Suite: language.Suite(), SmokeTag: q.SmokeTag, Features: project.Features, Packages: project.Packages, Shards: q.Shards, NoImporters: q.NoImporters}
	text, _, err := h.Files.Read(ctx, domain.ConfigFile)
	if err != nil {
		return domain.Plan{}, err
	}
	config, err := domain.ParseConfig(text)
	if err != nil {
		return domain.Plan{}, err
	}
	in.Template = config.Scenarios[language.Key()]
	if q.Timings != "" {
		text, _, err := h.Files.Read(ctx, q.Timings)
		if err != nil {
			return domain.Plan{}, err
		}
		if in.Timings, err = domain.ParseTimings(text); err != nil {
			return domain.Plan{}, err
		}
	} else {
		in.Timings, _ = domain.ParseTimings(nil)
	}
	if q.PriorChecks != "" {
		text, found, err := h.Files.Read(ctx, q.PriorChecks)
		if err != nil {
			return domain.Plan{}, err
		}
		if !found {
			return domain.Plan{}, fmt.Errorf("%w: it is not there", domain.ErrChecks)
		}
		if in.Prior, err = domain.ParseCheckSet(text); err != nil {
			return domain.Plan{}, err
		}
	}
	if !q.Full {
		commits, err := h.History.Commits(ctx, q.From, q.To)
		switch {
		case errors.Is(err, domain.ErrFrom):
			in.FromReason = fmt.Sprintf("%s is no commit git can read", q.From)
		case err != nil:
			return domain.Plan{}, err
		}
		in.Commits = commits
		if in.FromReason == "" {
			if in.Changes, err = h.History.Diff(ctx, q.From, q.To); err != nil {
				return domain.Plan{}, err
			}
		}
		in.FeaturesDir = strings.Trim(path.Clean(q.Features), "/")
		if in.FeaturesDir == "." {
			in.FeaturesDir = ""
		}
		in.Importers = func() (map[string][]string, error) { return language.Importers(ctx) }
	}
	return domain.MakePlan(in), nil
}

// Run makes the plan the command line names, through h and with the context
// cmd made, and returns the exit code the UI gives what it found.
func (c Plan) Run(ctx context.Context, ui *cli.UI, h Handler) int {
	q := PlanQuery{Full: c.Full, NoImporters: c.NoImporters, Shards: c.Shards, Timings: c.Timings, PriorChecks: c.PriorChecks, Features: c.Features, SmokeTag: c.SmokeTag}
	switch {
	case c.Full && len(c.Range) > 0, !c.Full && len(c.Range) != 2, c.Shards < 1:
		return ui.Emit(c.JSON, domain.Plan{}, []*cli.Problem{cli.NewProblem(cli.CodeUsage, "plan.args",
			"tests plan takes FROM and TO, or --full alone, and --shards of at least 1",
			"Run 'itos-cc tests plan FROM TO', or 'itos-cc tests plan --full', with --shards N of 1 or more.")})
	}
	if !c.Full {
		q.From, q.To = c.Range[0], c.Range[1]
	}
	plan, err := h.Plan(ctx, q)
	if err != nil {
		if p := problemOfPlan(err, q); p != nil {
			return ui.Emit(c.JSON, domain.Plan{}, []*cli.Problem{p})
		}
		return ui.Emit(c.JSON, domain.Plan{}, ui.Problems(err))
	}
	if !c.JSON {
		for _, job := range plan.Jobs {
			_, _ = fmt.Fprintf(ui.Stdout, "%s: %s\n", job.Name, job.Command)
		}
		for _, reason := range plan.Reasons {
			_, _ = fmt.Fprintf(ui.Stdout, "full suite: %s\n", reason)
		}
		if len(plan.Jobs) == 0 {
			_, _ = fmt.Fprintln(ui.Stdout, "nothing to run")
		}
		return ui.Emit(false, nil, nil)
	}
	return ui.Emit(true, plan, nil)
}

// problemOfPlan words a failure of making a plan as a problem a person
// reads, nil for what is none of its own, which the UI words.
func problemOfPlan(err error, q PlanQuery) *cli.Problem {
	switch {
	case errors.Is(err, domain.ErrTimings):
		return cli.NewProblem(cli.CodeUsage, "timings.invalid", fmt.Sprintf("%s is not a timings file: %v", q.Timings, err),
			"Write it with 'itos-cc tests report --timings FILE', or remove it to balance by count.").With("file", q.Timings)
	case errors.Is(err, domain.ErrChecks):
		return cli.NewProblem(cli.CodeUsage, "checks.invalid", fmt.Sprintf("%s is not a checks file: %v", q.PriorChecks, err),
			"Write it with 'itos-cc tests report --passed FILE', or leave out --prior-checks.").With("file", q.PriorChecks)
	case errors.Is(err, domain.ErrConfig):
		return cli.NewProblem(cli.CodeUsage, "config.invalid", fmt.Sprintf("%s: %s", domain.ConfigFile, strings.TrimPrefix(err.Error(), domain.ErrConfig.Error()+": ")),
			"Set tests.<language>.scenarios to a command with the placeholders {tags}, {ids} and {report}.").With("file", domain.ConfigFile)
	case errors.Is(err, domain.ErrTo):
		return cli.NewProblem(cli.CodeUsage, "plan.bad-rev", fmt.Sprintf("%s is no commit git can read", q.To),
			"Name a commit that exists in this clone as TO.").With("rev", q.To)
	case errors.Is(err, domain.ErrNoRepository):
		return cli.NewProblem(cli.CodeEnvironment, "plan.no-git", "the project is in no git repository, and a range needs one",
			"Run it in a clone, or plan the full suite with --full.")
	case errors.Is(err, ErrNoLanguage):
		return cli.NewProblem(cli.CodeUsage, "plan.no-language", "the project is of no language the plan reads",
			"Run it in a Go project, with a go.mod at its root.")
	}
	return nil
}
