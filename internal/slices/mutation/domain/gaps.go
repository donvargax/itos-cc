package domain

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Mutation gaps: the verdicts of mutation gaps, which judges a mutant only
// by the tests that own its function, never by the clock, and says what to
// do next about each gap. The design and the wording of the next steps are
// borrowed from oracle-gaps in TanStack Oracles
// (github.com/TanStack/oracles, MIT).

// GapVerdict is what mutation gaps found of one mutant. Only GapKilled is a
// kill.
type GapVerdict string

const (
	// GapKilled: an owning test fails.
	GapKilled GapVerdict = "killed"
	// GapSurvived: every owning test passes, with work within the budget.
	GapSurvived GapVerdict = "survived"
	// GapExtraWork: every owning test passes, but their work is above the
	// budget: nothing they observe changed, and they did more.
	GapExtraWork GapVerdict = "extra-work"
	// GapBlocked: an owning test already fails with no mutant, so it
	// judges nothing.
	GapBlocked GapVerdict = "blocked"
	// GapCrashed: the code panicked where no owning test judged it.
	GapCrashed GapVerdict = "crashed"
	// GapIndeterminate: a clock cut the run, or an owner is flaky, or the
	// mutant's result differs on its one rerun, or it does not build.
	GapIndeterminate GapVerdict = "indeterminate"
	// GapTimeout: the large wall-clock backstop cut a run that never ended.
	GapTimeout GapVerdict = "timeout"
	// GapUncovered: no test owns the function, so no test ran.
	GapUncovered GapVerdict = "uncovered"
)

// GapVerdicts are the verdicts in the order the summary counts them.
var GapVerdicts = []GapVerdict{GapKilled, GapSurvived, GapExtraWork, GapBlocked, GapCrashed, GapIndeterminate, GapTimeout, GapUncovered}

// GapWorkFactor is the work budget of owners, as a factor of their baseline
// work: 1, so work above the baseline is extra-work. Work is a count of
// executed blocks, which repeats exactly for a test that is deterministic,
// so the budget needs no allowance.
const GapWorkFactor = 1

// GapTest is one test that may own a function: a Gherkin scenario by its ID,
// or a Go unit test of a package, found by running it alone.
type GapTest struct {
	Scenario bool
	// Name is the scenario's ID, or the unit test's function.
	Name string
	// Dir is the unit test's package folder, slash-separated from the
	// project root; "" for a scenario.
	Dir string
}

// Key tells tests apart.
func (t GapTest) Key() string {
	if t.Scenario {
		return "scenario " + t.Name
	}
	return "test " + t.Dir + " " + t.Name
}

// GapInputs are what a gap run judges: Root is the project's folder, Files
// the Go sources judged, slash-separated from it, Tests mutation.tests as
// itos-cc.yaml sets it (nil for none), and Scenarios the IDs it lists.
type GapInputs struct {
	Root      string
	Files     []string
	Tests     *Tests
	Scenarios []string
}

// GapOwnership is each test's coverage at baseline, counted: what the tests
// run alone with no mutant, which says what each owns.
type GapOwnership struct {
	Profiles map[string]CoverProfile
	Tests    map[string]GapTest
}

// GapTrial is one run of tests: with Overlay, the source of each file it
// holds in place of the file's own, slash-separated from the project root;
// without, the baseline.
type GapTrial struct {
	Tests   []GapTest
	Overlay map[string][]byte
}

// GapOutcome is what one run of tests did.
type GapOutcome struct {
	// Passed says every test passed.
	Passed bool
	// FailedTests names the tests that failed, where the run says which.
	FailedTests []string
	// Panicked says the code panicked, PanicText its first line.
	Panicked  bool
	PanicText string
	// BuildFailed says the code did not build; CutByClock that a limit of
	// the test tool's own ended it; Backstop that the large backstop did.
	BuildFailed bool
	CutByClock  bool
	Backstop    bool
	// Work is the sum of the counters of its count-mode profile.
	Work int
}

// GapRunner is where gaps meet the real tests: the adapter that runs go test.
type GapRunner interface {
	// Owners runs each test alone at baseline, counting what it runs.
	Owners(ctx context.Context, in GapInputs) (GapOwnership, error)
	// Run runs the trial's tests, with its overlay.
	Run(ctx context.Context, in GapInputs, trial GapTrial) (GapOutcome, error)
}

// GapRecord is one mutant's report.
type GapRecord struct {
	Verdict     GapVerdict
	File        string
	Line        int
	Column      int
	Original    string
	Replacement string
	Function    string
	Owners      []string
	// WorkBaseline and WorkMutant are the work of the owners with no mutant
	// and with it; zero where nothing ran.
	WorkBaseline int
	WorkMutant   int
	NextStep     string
}

// CoverBlock is one block of a Go cover profile.
type CoverBlock struct {
	File       string
	StartLine  int
	EndLine    int
	Statements int
	Count      int
}

// CoverProfile is a Go cover profile, in count mode where its counts are
// work.
type CoverProfile []CoverBlock

// ParseCoverProfile reads a profile as go tool covdata textfmt and go test
// -coverprofile write it: a mode line, then name.go:l.c,l.c statements count.
func ParseCoverProfile(text string) (CoverProfile, error) {
	var p CoverProfile
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		colon := strings.LastIndex(line, ":")
		fields := strings.Fields(line[colon+1:])
		if colon < 0 || len(fields) != 3 {
			return nil, fmt.Errorf("%q is no cover profile line", line)
		}
		span := strings.SplitN(fields[0], ",", 2)
		if len(span) != 2 {
			return nil, fmt.Errorf("%q is no cover profile line", line)
		}
		start, startErr := profileLine(span[0])
		end, endErr := profileLine(span[1])
		statements, statementsErr := strconv.Atoi(fields[1])
		count, countErr := strconv.Atoi(fields[2])
		if err := firstError(startErr, endErr, statementsErr, countErr); err != nil {
			return nil, fmt.Errorf("%q is no cover profile line: %w", line, err)
		}
		p = append(p, CoverBlock{File: line[:colon], StartLine: start, EndLine: end, Statements: statements, Count: count})
	}
	return p, nil
}

// profileLine is the line of a "line.column" position.
func profileLine(position string) (int, error) {
	line, _, _ := strings.Cut(position, ".")
	return strconv.Atoi(line)
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// Work is the sum of the counters of p: the work of the run that wrote it.
func (p CoverProfile) Work() int {
	work := 0
	for _, b := range p {
		work += b.Count
	}
	return work
}

// Counts says p counts a block that starts on a line from first to last of
// file: a run of the function that spans them.
func (p CoverProfile) Counts(file string, first, last int) bool {
	return slices.ContainsFunc(p, func(b CoverBlock) bool {
		return b.File == file && b.Count > 0 && b.StartLine >= first && b.StartLine <= last
	})
}

// Renamed is p with each file named as name says; a block whose file name
// does not name is left out.
func (p CoverProfile) Renamed(name func(string) (string, bool)) CoverProfile {
	var out CoverProfile
	for _, b := range p {
		if file, ok := name(b.File); ok {
			b.File = file
			out = append(out, b)
		}
	}
	return out
}

// GapCounts says how many records each verdict has.
func GapCounts(records []GapRecord) map[GapVerdict]int {
	counts := map[GapVerdict]int{}
	for _, r := range records {
		counts[r.Verdict]++
	}
	return counts
}
