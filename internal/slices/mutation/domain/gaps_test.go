package domain

import (
	"context"
	"slices"
	"strings"
	"testing"
)

const gapProfile = `mode: count
example.com/m/a.go:3.10,5.2 2 4
example.com/m/a.go:6.2,7.3 1 0
`

func TestCoverProfile(t *testing.T) {
	p, err := ParseCoverProfile(gapProfile)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Work(); got != 4 {
		t.Errorf("work = %d, want the sum of the counters, 4", got)
	}
	if !p.Counts("example.com/m/a.go", 1, 4) {
		t.Error("a block run on line 3 is counted in lines 1 to 4")
	}
	if p.Counts("example.com/m/a.go", 5, 9) {
		t.Error("the block on line 6 ran 0 times, and counts for nothing")
	}
	if p.Counts("example.com/m/b.go", 1, 9) {
		t.Error("another file is no owner")
	}
	kept := p.Renamed(func(name string) (string, bool) { return "a.go", name == "example.com/m/a.go" })
	if len(kept) != 2 || kept[0].File != "a.go" {
		t.Errorf("renamed = %v", kept)
	}
	if _, err := ParseCoverProfile("a.go:1.1,2.2 x 1"); err == nil {
		t.Error("a line with a statement count that is no number is an error")
	}
	if _, err := ParseCoverProfile("not a profile line"); err == nil {
		t.Error("a line with no span is an error")
	}
}

// gapFake is a GapRunner whose tests answer from a table: nothing runs.
type gapFake struct {
	own    GapOwnership
	answer func(trial GapTrial, nth int) GapOutcome
	runs   map[string]int
	trials []GapTrial
}

func (f *gapFake) Owners(context.Context, GapInputs) (GapOwnership, error) { return f.own, nil }

func (f *gapFake) Run(_ context.Context, _ GapInputs, trial GapTrial) (GapOutcome, error) {
	if f.runs == nil {
		f.runs = map[string]int{}
	}
	key := ""
	for file, source := range trial.Overlay {
		key = file + string(source)
	}
	f.runs[key]++
	f.trials = append(f.trials, trial)
	return f.answer(trial, f.runs[key]), nil
}

// gapSource is one file of one function on lines 3 to 9 with a site each.
func gapSource(names ...string) GapSource {
	source := GapSource{File: "a.go", Source: []byte("0123456789")}
	for i, name := range names {
		source.Sites = append(source.Sites, GapSite{
			ListedSite: ListedSite{Site: Site{Start: uint(i), End: uint(i + 1), Line: 4, Column: i + 1, Original: ">", Replacement: ">="}, File: "a.go", Function: name},
			First:      3, Last: 9,
		})
	}
	return source
}

func gapOwnedBy(file string, tests ...GapTest) GapOwnership {
	own := GapOwnership{Profiles: map[string]CoverProfile{}, Tests: map[string]GapTest{}}
	for _, t := range tests {
		own.Tests[t.Key()] = t
		own.Profiles[t.Key()] = CoverProfile{{File: file, StartLine: 4, EndLine: 5, Count: 1}}
	}
	return own
}

var (
	gapScenario = GapTest{Scenario: true, Name: "ID-A-01"}
	gapUnit     = GapTest{Name: "TestA", Dir: "."}
)

func TestGapVerdicts(t *testing.T) {
	passing := GapOutcome{Passed: true, Work: 10}
	cases := []struct {
		name   string
		answer func(trial GapTrial, nth int) GapOutcome
		want   GapVerdict
		next   string
	}{
		{"an owner fails: killed", func(trial GapTrial, _ int) GapOutcome {
			if trial.Overlay != nil {
				return GapOutcome{FailedTests: []string{"TestA"}}
			}
			return passing
		}, GapKilled, ""},
		{"all pass within the work: survived", func(GapTrial, int) GapOutcome { return passing }, GapSurvived, "add an assertion in scenario ID-A-01 or `TestA` that tells `>` from `>=`"},
		{"all pass and the work rose: extra-work", func(trial GapTrial, _ int) GapOutcome {
			if trial.Overlay != nil {
				return GapOutcome{Passed: true, Work: 11}
			}
			return passing
		}, GapExtraWork, "its work rose from 10 to 11 blocks run"},
		{"work equal to the baseline is within the budget", func(GapTrial, int) GapOutcome { return GapOutcome{Passed: true, Work: 10} }, GapSurvived, ""},
		{"a panic no test judged: crashed", func(trial GapTrial, _ int) GapOutcome {
			if trial.Overlay != nil {
				return GapOutcome{Panicked: true, PanicText: "panic: index out of range", FailedTests: []string{"TestA"}}
			}
			return passing
		}, GapCrashed, "the code panicked (panic: index out of range)"},
		{"an owner fails with no mutant: blocked", func(GapTrial, int) GapOutcome { return GapOutcome{FailedTests: []string{"TestA"}} }, GapBlocked, "make `TestA` pass with no mutant"},
		{"an owner whose two baseline runs differ: indeterminate", func(trial GapTrial, nth int) GapOutcome {
			if nth == 1 {
				return GapOutcome{FailedTests: []string{"TestA"}}
			}
			return passing
		}, GapIndeterminate, "make `TestA` deterministic"},
		{"a time limit of go's own cut it: indeterminate", func(trial GapTrial, _ int) GapOutcome {
			if trial.Overlay != nil {
				return GapOutcome{CutByClock: true}
			}
			return passing
		}, GapIndeterminate, "time limit"},
		{"the mutant does not build: indeterminate, never a kill", func(trial GapTrial, _ int) GapOutcome {
			if trial.Overlay != nil {
				return GapOutcome{BuildFailed: true}
			}
			return passing
		}, GapIndeterminate, "does not build"},
		{"a result that differs on the rerun: indeterminate", func(trial GapTrial, nth int) GapOutcome {
			if trial.Overlay != nil && nth == 1 {
				return GapOutcome{FailedTests: []string{"TestA"}}
			}
			return passing
		}, GapIndeterminate, "differs when the mutant runs again: killed, then survived"},
		{"the backstop: timeout, never a kill", func(trial GapTrial, _ int) GapOutcome {
			if trial.Overlay != nil {
				return GapOutcome{Backstop: true}
			}
			return passing
		}, GapTimeout, "bound the run"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &gapFake{own: gapOwnedBy("a.go", gapScenario, gapUnit), answer: c.answer}
			records, err := Gaps(context.Background(), f, GapInputs{}, []GapSource{gapSource("m#F")}, nil)
			if err != nil || len(records) != 1 {
				t.Fatalf("records = %v, err = %v", records, err)
			}
			r := records[0]
			if r.Verdict != c.want {
				t.Fatalf("verdict = %s, want %s: %+v", r.Verdict, c.want, r)
			}
			if !strings.Contains(r.NextStep, c.next) || (c.want == GapKilled) != (r.NextStep == "") {
				t.Errorf("next step = %q, want it to hold %q", r.NextStep, c.next)
			}
			if !slices.Equal(r.Owners, []string{"ID-A-01", "TestA"}) || r.File != "a.go" || r.Function != "m#F" {
				t.Errorf("record = %+v", r)
			}
		})
	}
}

func TestGapUncoveredRunsNothing(t *testing.T) {
	f := &gapFake{own: gapOwnedBy("other.go", gapUnit), answer: func(GapTrial, int) GapOutcome { t.Fatal("a test ran"); return GapOutcome{} }}
	records, err := Gaps(context.Background(), f, GapInputs{}, []GapSource{gapSource("m#F")}, nil)
	if err != nil || records[0].Verdict != GapUncovered || len(f.trials) != 0 {
		t.Fatalf("records = %+v, trials = %d, err = %v", records, len(f.trials), err)
	}
	if !strings.Contains(records[0].NextStep, "add a test that runs m#F") {
		t.Errorf("next step = %q", records[0].NextStep)
	}
}

func TestGapBaselineIsRunOncePerOwnerSet(t *testing.T) {
	f := &gapFake{own: gapOwnedBy("a.go", gapUnit), answer: func(GapTrial, int) GapOutcome { return GapOutcome{Passed: true, Work: 3} }}
	if _, err := Gaps(context.Background(), f, GapInputs{}, []GapSource{gapSource("m#F", "m#G")}, nil); err != nil {
		t.Fatal(err)
	}
	baselines := 0
	for _, trial := range f.trials {
		if trial.Overlay == nil {
			baselines++
		}
	}
	// Two sites with the same owners: the baseline's two runs once, and each
	// mutant's run and rerun.
	if baselines != 2 || len(f.trials) != 6 {
		t.Errorf("%d baseline runs of %d runs, want 2 of 6", baselines, len(f.trials))
	}
	if got := string(f.trials[2].Overlay["a.go"]); got != ">=123456789" {
		t.Errorf("the overlay holds %q, the source with the first site changed", got)
	}
}

func TestGapStoppedKeepsTheRecordsItHas(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	f := &gapFake{own: gapOwnedBy("a.go", gapUnit), answer: func(trial GapTrial, _ int) GapOutcome {
		if trial.Overlay != nil {
			cancel(context.Canceled)
		}
		return GapOutcome{Passed: true}
	}}
	records, err := Gaps(ctx, f, GapInputs{}, []GapSource{gapSource("m#F", "m#G")}, nil)
	if err == nil || len(records) != 1 {
		t.Errorf("records = %d, err = %v, want the first and the cause", len(records), err)
	}
}

func TestGapCountsAndWords(t *testing.T) {
	counts := GapCounts([]GapRecord{{Verdict: GapKilled}, {Verdict: GapKilled}, {Verdict: GapSurvived}})
	if counts[GapKilled] != 2 || counts[GapSurvived] != 1 || counts[GapTimeout] != 0 {
		t.Errorf("counts = %v", counts)
	}
	if got := gapChange(""); got != "(deleted)" {
		t.Errorf("a deleted change is %q", got)
	}
	if got := gapPanic("a `b`\nsecond line"); got != "a 'b'" {
		t.Errorf("panic = %q", got)
	}
	if got := gapPanic(""); got != "no message" {
		t.Errorf("panic = %q", got)
	}
	if got := gapPanic(strings.Repeat("x", 200)); len(got) != 120 {
		t.Errorf("a long panic is %d bytes", len(got))
	}
	r := GapRecord{Verdict: GapBlocked, Function: "m#F"}
	if got := gapNextStep(r, nil, "TestA\x00TestB"); !strings.Contains(got, "`TestA`, `TestB` pass") || !strings.Contains(got, "waits for them") {
		t.Errorf("blocked by two: %q", got)
	}
	if got := gapNextStep(GapRecord{Verdict: GapIndeterminate}, []GapTest{gapUnit}, "other"); !strings.Contains(got, "bound the work of `TestA`") {
		t.Errorf("a cut: %q", got)
	}
}
