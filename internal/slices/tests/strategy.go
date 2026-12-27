package tests

import (
	"context"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// Strategy is tests strategy's command line.
type Strategy struct {
	ScenarioCommand string `name:"scenario-command" placeholder:"CMD" help:"the command, a shell line, that runs the scenarios against the program built with coverage; overrides coverage.scenario_command and the binary driver"`
	Scenarios       string `name:"scenarios" placeholder:"REGEXP" help:"run only these scenarios through the binary driver, as its -scenarios flag takes them; the report is then a sample"`
	UnitRun         string `name:"unit-run" placeholder:"REGEXP" help:"run only these other tests, as go test -run takes them; the report is then a sample"`
	ReportOnly      bool   `name:"report-only" help:"warn only, as this command always does so far: accepted so a gate can name it"`
	JSON            bool   `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
}

// Contract is what tests strategy's help says beyond its flags.
func (Strategy) Contract() cli.Contract {
	return cli.Contract{
		About: `
Reports how a Go project follows the test strategy, and only warns: nothing
it finds changes the exit code. Run it at the module's root.

Scenarios: each live example row of the feature files (itos.yaml's
tests.scenario.root, else features/), with every tag it inherits, is run by
both drivers, the binary one alone, the in-process one alone, or neither. A
driver is a test holding a godog.TestSuite (those itos.yaml's scenario run
names, when it names one), binary when it, or what it calls in its folder,
runs go build. @binary-only and @in-process-only rows are not the other
driver's, @wip rows are none, and a tag a package-level Deferred lists is not
run by a driver naming Deferred. That is what the harness supports; what was
seen to run is given apart, from the go test -json of the run this command
makes.

Domain packages: those a depguard rule named domain... in .golangci.yml lists,
and folders named domain, with stateful properties (rapid's state machines),
plain ones, or none. Ports: exported interfaces of domain and port packages,
each with its contract (an exported ...Contract function reaching it) run
against the fake (in porttest, or named Memory or Fake), the adapter, both or
neither. Examples: tests that are no property, fixed regression, contract,
architecture check or driver, and have no doc comment.

Coverage: each package's statements and those covered by the scenarios alone,
which is all a floor judges, and by the scenarios or any other test, each
statement once. The scenarios run by coverage.scenario_command, else by
--scenario-command, else by go test of the binary driver with its
..._BINARY_DRIVER variable set, against one covered build (the harness's own
when GOCOVERDIR is set, or coverage.binaries built first on PATH). The other
tests run without the binary driver, the in-process drivers apart, the example
tests apart from the rest. A run that failed or wrote nothing is failed or
missing, never zero.

Lines only example tests cover: per package, each source line an example test
covers, documented or not, and no scenario, property, contract, regression or
other test does. An empty list whose comparison is complete is the proof that
the package's unit tests can go; a sample, a failed or missing run, or a
skipped example test makes it partial, and one that could not be run
unavailable. It compares this system's build.

What the report cannot read is in its limits.`,
		JSON: `"scenarios": {"both", "binary_only", "in_process_only", "neither", "drivers": [{"name", "package", "kind", "supported", "observed": {"passed", "failed", "skipped"} or null}], "one_way": [{"id", "name", "file", "line", "runs"}]},
   "domain": [{"package", "properties": "stateful"|"plain"|"none"}], "ports": [{"port", "contract": "both"|"fake"|"real"|"none"}],
   "examples": [{"test", "file", "line"}], "tests": {kind: count},
   "coverage": {"command", "sample", "selectors": {"scenarios", "unit_run"}, "scenario_status": "ok"|"failed"|"missing", "combined_status": "ok"|"partial"|"failed", "packages": [{"name", "statements", "scenario_covered", "scenario_percent", "combined_covered", "combined_percent", "domain"}], "total", "notes"},
   "example_only": {"status": "complete"|"partial"|"unavailable", "notes", "packages": [{"name", "status", "files": [{"file", "lines"}]}]},
   "limits", "report_only"
   a figure not measured is null`,
		Rules: []string{
			"strategy.args             --scenarios with a scenario command, which its own flags narrow",
		},
		Exits: []cli.Exit{
			{Code: 0, Meaning: "the report was made, whatever it found, a failed test run included"},
			{Code: cli.CodeUsage, Meaning: "a usage error"},
		},
		Examples: []string{
			"itos-cc tests strategy",
			"itos-cc tests strategy --json",
			"itos-cc tests strategy --scenarios '^@ID-CART-' --unit-run '^TestCart'",
		},
	}
}

type coverageReport struct {
	Command        string            `json:"command"`
	Sample         bool              `json:"sample"`
	Selectors      map[string]string `json:"selectors"`
	ScenarioStatus string            `json:"scenario_status"`
	CombinedStatus string            `json:"combined_status"`
	Packages       []domain.Figure   `json:"packages"`
	Total          domain.Figure     `json:"total"`
	Notes          []string          `json:"notes"`
}

type strategyResult struct {
	domain.Strategy
	Coverage    coverageReport    `json:"coverage"`
	ExampleOnly domain.Comparison `json:"example_only"`
	ReportOnly  bool              `json:"report_only"`
}

// Run reports the strategy of the project h reads.
func (c Strategy) Run(ctx context.Context, ui *cli.UI, h Handler) int {
	out := strategyResult{Strategy: domain.Judge(domain.Facts{}), ReportOnly: c.ReportOnly, Coverage: coverageReport{
		Selectors: map[string]string{}, Packages: []domain.Figure{}, Notes: []string{},
	}, ExampleOnly: domain.CompareOf("", domain.Profiles{}, domain.Gaps{})}
	fail := func(p *cli.Problem) int { return ui.Emit(c.JSON, out, []*cli.Problem{p}) }
	facts, err := h.Inspector.Inspect(ctx, h.Files)
	if err != nil {
		return fail(cli.Internal(err))
	}
	plan := coveragePlan(facts, c)
	if plan.Command != "" && c.Scenarios != "" {
		return fail(cli.NewProblem(cli.CodeUsage, "strategy.args", "--scenarios narrows the binary driver's run, and "+plan.Command+" is a scenario command",
			"Narrow the scenario command itself, or take it away."))
	}
	var log io.Writer = ui.Stderr
	m, err := h.Coverage.Measure(ctx, plan, log)
	if err != nil {
		return fail(cli.Internal(err))
	}
	out.Strategy = domain.Judge(facts)
	for i := range out.Scenarios.Drivers {
		d := &out.Scenarios.Drivers[i]
		if seen, ok := m.Observed[domain.Driver{Name: d.Name, Package: d.Package}.Key()]; ok {
			d.Observed = &seen
		}
	}
	out.Coverage = coverageReport{
		Command: m.Command, Sample: plan.Sample(), Selectors: map[string]string{}, ScenarioStatus: m.ScenarioStatus,
		CombinedStatus: m.CombinedStatus, Packages: m.Tally.Packages, Total: m.Tally.Total, Notes: append([]string{}, m.Notes...),
	}
	out.ExampleOnly = m.ExampleOnly
	for name, value := range map[string]string{"scenarios": c.Scenarios, "unit_run": c.UnitRun} {
		if value != "" {
			out.Coverage.Selectors[name] = value
		}
	}
	for i := range out.Coverage.Packages {
		out.Coverage.Packages[i].Domain = slices.Contains(facts.Domain, out.Coverage.Packages[i].Name)
	}
	if !c.JSON {
		writeStrategy(ui.Stdout, out)
	}
	return ui.Emit(c.JSON, out, nil)
}

// coveragePlan is what c measures of the project facts describes: its
// scenario command, else its first binary driver; its in-process drivers; and
// its tests.
func coveragePlan(facts domain.Facts, c Strategy) domain.CoveragePlan {
	plan := domain.CoveragePlan{
		Command: c.ScenarioCommand, Scenarios: c.Scenarios, UnitRun: c.UnitRun,
		Tests: facts.Tests, Binaries: facts.Binaries, Module: facts.Module,
	}
	if plan.Command == "" {
		plan.Command = facts.ScenarioCommand
	}
	for _, d := range facts.Drivers {
		switch {
		case d.Kind == domain.InProcess:
			plan.InProcess = append(plan.InProcess, d)
		case plan.Driver == nil:
			driver := d
			plan.Driver = &driver
		}
	}
	return plan
}

func writeStrategy(w io.Writer, r strategyResult) {
	say := func(format string, args ...any) { _, _ = fmt.Fprintf(w, format+"\n", args...) }
	s := r.Scenarios
	say("scenarios: %d run both ways, %d binary only, %d in process only, %d neither", s.Both, s.BinaryOnly, s.InProcessOnly, s.Neither)
	for _, d := range s.Drivers {
		seen := "not run by this command"
		if d.Observed != nil {
			seen = fmt.Sprintf("seen to pass %d, fail %d, skip %d", d.Observed.Passed, d.Observed.Failed, d.Observed.Skipped)
		}
		say("driver %s %s (%s): supports %d rows; %s", d.Package, d.Name, d.Kind, d.Supported, seen)
	}
	for _, line := range oneWayLines(s.OneWay) {
		say("warning: %s", line)
	}
	say("domain packages:")
	for _, d := range r.Domain {
		say("  %s: %s", d.Package, d.Properties)
		if d.Properties == domain.NoProperties {
			say("warning: %s has no property test", d.Package)
		}
	}
	say("ports, their contract run against:")
	for _, p := range r.Ports {
		say("  %s: %s", p.Port, p.Contract)
		switch p.Contract {
		case domain.ContractNone:
			say("warning: %s has no contract run", p.Port)
		case domain.ContractFake:
			say("warning: %s has its contract run against the fake alone", p.Port)
		case domain.ContractReal:
			say("warning: %s has its contract run against the adapter alone", p.Port)
		}
	}
	for _, e := range r.Examples {
		say("warning: %s has no written reason (%s:%d)", e.Test, e.File, e.Line)
	}
	c := r.Coverage
	label := ""
	if c.Sample {
		var selectors []string
		for _, name := range []string{"scenarios", "unit_run"} {
			if v := c.Selectors[name]; v != "" {
				selectors = append(selectors, name+" "+v)
			}
		}
		label = ", a SAMPLE (" + strings.Join(selectors, ", ") + ")"
	}
	say("coverage%s: scenarios %s, every test %s; only the scenarios' count toward a floor", label, c.ScenarioStatus, c.CombinedStatus)
	for _, p := range append(append([]domain.Figure{}, c.Packages...), c.Total) {
		if len(c.Packages) == 0 {
			break
		}
		say("  %s: scenarios %s, every test %s", p.Name, figure(p.ScenarioCovered, p.ScenarioPercent, p.Statements), figure(p.CombinedCovered, p.CombinedPercent, p.Statements))
	}
	for _, note := range c.Notes {
		say("warning: %s", note)
	}
	writeComparison(say, r.ExampleOnly)
	for _, limit := range r.Limits {
		say("limit: %s", limit)
	}
}

func writeComparison(say func(string, ...any), c domain.Comparison) {
	say("lines only example tests cover (%s):", c.Status)
	for _, p := range c.Packages {
		var files []string
		for _, f := range p.Files {
			files = append(files, path.Base(f.File)+" "+ranges(f.Lines))
		}
		if len(files) == 0 {
			files = []string{"none"}
		}
		say("  %s: %s (%s)", p.Name, strings.Join(files, "; "), p.Status)
	}
	for _, note := range c.Notes {
		say("warning: the comparison is not proof: %s", note)
	}
}

// ranges writes ascending lines as "4, 7-9".
func ranges(lines []int) string {
	var out []string
	for i := 0; i < len(lines); {
		j := i
		for j+1 < len(lines) && lines[j+1] == lines[j]+1 {
			j++
		}
		if j == i {
			out = append(out, strconv.Itoa(lines[i]))
		} else {
			out = append(out, fmt.Sprintf("%d-%d", lines[i], lines[j]))
		}
		i = j + 1
	}
	return strings.Join(out, ", ")
}

// oneWayLines are the rows not both drivers run, one line a scenario.
func oneWayLines(rows []domain.OneWay) []string {
	var keys []string
	count := map[string]int{}
	for _, row := range rows {
		key := strings.TrimPrefix(row.ID, "@")
		if key == "" {
			key = fmt.Sprintf("%s:%d", row.File, row.Line)
		}
		runs := map[string]string{domain.BinaryRuns: "only against the binary", domain.InProcessRuns: "only in process", domain.Neither: "nowhere"}[row.Runs]
		key += " runs " + runs
		if count[key] == 0 {
			keys = append(keys, key)
		}
		count[key]++
	}
	out := make([]string, len(keys))
	for i, key := range keys {
		rows := "rows"
		if count[key] == 1 {
			rows = "row"
		}
		out[i] = fmt.Sprintf("%s (%d %s)", key, count[key], rows)
	}
	return out
}

func figure(covered *int, percent *float64, total int) string {
	if covered == nil || percent == nil {
		return "not measured"
	}
	return fmt.Sprintf("%.1f%% (%d of %d)", *percent, *covered, total)
}
