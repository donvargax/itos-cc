package domain_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/donvargax/itos-cc/internal/coverage"
	"github.com/donvargax/itos-cc/internal/slices/coverage/domain"
	"github.com/donvargax/itos-cc/internal/slices/coverage/domain/porttest"
)

// root is the project's folder in these tests.
var root = filepath.FromSlash("/proj")

// measured is a Measured whose files, named by slash path from root, hold the
// lines of their map: true is a statement line a test ran, false one none
// ran; a line a map leaves out is not measured.
func measured(files map[string]map[int]bool) domain.Measured {
	byFile := map[string][]coverage.Line{}
	for name, lines := range files {
		var entries []coverage.Line
		for line, covered := range lines {
			entries = append(entries, coverage.Line{Line: line, Covered: covered})
		}
		byFile[filepath.Join(root, filepath.FromSlash(name))] = entries
	}
	return domain.Measured{Root: root, Report: coverage.FromLines("go", byFile)}
}

func TestChangedLinesAreTheLinesTheHunksAddOrChange(t *testing.T) {
	for _, c := range []struct {
		name   string
		change domain.Change
		want   []int
	}{
		{"a hunk of three lines from five", domain.Change{Hunks: []domain.Hunk{{Start: 5, Count: 3}}}, []int{5, 6, 7}},
		{"a hunk of one line", domain.Change{Hunks: []domain.Hunk{{Start: 9, Count: 1}}}, []int{9}},
		{"a hunk of no line only deleted lines and leaves none", domain.Change{Hunks: []domain.Hunk{{Start: 4, Count: 0}}}, nil},
		{"no hunk", domain.Change{}, nil},
		{"hunks in any order come out ascending", domain.Change{Hunks: []domain.Hunk{{Start: 20, Count: 2}, {Start: 3, Count: 1}}}, []int{3, 20, 21}},
		{"overlapping hunks give each line once", domain.Change{Hunks: []domain.Hunk{{Start: 6, Count: 2}, {Start: 7, Count: 3}}}, []int{6, 7, 8, 9}},
		{"a deleted file has no line, whatever its hunks say", domain.Change{Deleted: true, Hunks: []domain.Hunk{{Start: 1, Count: 4}}}, nil},
		{"a deletion among additions adds none", domain.Change{Hunks: []domain.Hunk{{Start: 2, Count: 1}, {Start: 5, Count: 0}, {Start: 8, Count: 2}}}, []int{2, 8, 9}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := c.change.ChangedLines(); !slices.Equal(got, c.want) {
				t.Errorf("ChangedLines = %v, want %v", got, c.want)
			}
		})
	}
}

func TestUncoveredLinesAreTheChangedLinesMeasuredAndRunByNoTest(t *testing.T) {
	// calc.go: 1 and 2 covered, 3 and 4 not, 5 not measured (a comment).
	calc := map[int]bool{1: true, 2: true, 3: false, 4: false}
	for _, c := range []struct {
		name    string
		files   map[string]map[int]bool
		changes []domain.Change
		want    []domain.Line
	}{
		{"an uncovered changed line is reported, a covered one and an unmeasured one are not",
			map[string]map[int]bool{"calc.go": calc},
			[]domain.Change{{Path: "calc.go", Hunks: []domain.Hunk{{Start: 1, Count: 5}}}},
			[]domain.Line{{File: "calc.go", Line: 3}, {File: "calc.go", Line: 4}}},
		{"an uncovered line nobody changed is not reported",
			map[string]map[int]bool{"calc.go": calc},
			[]domain.Change{{Path: "calc.go", Hunks: []domain.Hunk{{Start: 4, Count: 1}}}},
			[]domain.Line{{File: "calc.go", Line: 4}}},
		{"the path is read from the project's root and Line.File keeps the change's slash path",
			map[string]map[int]bool{"internal/calc/calc.go": {7: false}},
			[]domain.Change{{Path: "internal/calc/calc.go", Hunks: []domain.Hunk{{Start: 7, Count: 1}}}},
			[]domain.Line{{File: "internal/calc/calc.go", Line: 7}}},
		{"a file the report has no figures for gives no line",
			map[string]map[int]bool{"calc.go": calc},
			[]domain.Change{{Path: "README.md", Hunks: []domain.Hunk{{Start: 1, Count: 9}}}},
			nil},
		{"a deleted file gives no line, even one the report holds",
			map[string]map[int]bool{"calc.go": calc},
			[]domain.Change{{Path: "calc.go", Deleted: true, Hunks: []domain.Hunk{{Start: 1, Count: 5}}}},
			nil},
		{"a deletion leaves no changed line",
			map[string]map[int]bool{"calc.go": calc},
			[]domain.Change{{Path: "calc.go", Hunks: []domain.Hunk{{Start: 3, Count: 0}}}},
			nil},
		{"lines come sorted by file and then line, whatever order the changes and hunks came in",
			map[string]map[int]bool{"b.go": {1: false, 2: false}, "a.go": {1: false, 12: false, 3: false}},
			[]domain.Change{
				{Path: "b.go", Hunks: []domain.Hunk{{Start: 2, Count: 1}, {Start: 1, Count: 1}}},
				{Path: "a.go", Hunks: []domain.Hunk{{Start: 12, Count: 1}, {Start: 1, Count: 3}}}},
			[]domain.Line{{File: "a.go", Line: 1}, {File: "a.go", Line: 3}, {File: "a.go", Line: 12}, {File: "b.go", Line: 1}, {File: "b.go", Line: 2}}},
		{"a line two hunks both name is reported once",
			map[string]map[int]bool{"calc.go": calc},
			[]domain.Change{{Path: "calc.go", Hunks: []domain.Hunk{{Start: 3, Count: 2}, {Start: 4, Count: 1}}}},
			[]domain.Line{{File: "calc.go", Line: 3}, {File: "calc.go", Line: 4}}},
		{"nothing changed", map[string]map[int]bool{"calc.go": calc}, nil, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := domain.UncoveredLines(measured(c.files), c.changes)
			if !slices.Equal(got, c.want) {
				t.Errorf("UncoveredLines = %v, want %v", got, c.want)
			}
		})
	}
}

func TestRangesMergeConsecutiveLinesOfOneFile(t *testing.T) {
	for _, c := range []struct {
		name  string
		lines []domain.Line
		want  []domain.Range
	}{
		{"no line", nil, nil},
		{"one line is a range of one", []domain.Line{{File: "a.go", Line: 9}}, []domain.Range{{File: "a.go", Start: 9, End: 9, Lines: 1}}},
		{"consecutive lines are one range", []domain.Line{{File: "a.go", Line: 3}, {File: "a.go", Line: 4}, {File: "a.go", Line: 5}},
			[]domain.Range{{File: "a.go", Start: 3, End: 5, Lines: 3}}},
		{"a gap of one line splits a range", []domain.Line{{File: "a.go", Line: 3}, {File: "a.go", Line: 4}, {File: "a.go", Line: 6}},
			[]domain.Range{{File: "a.go", Start: 3, End: 4, Lines: 2}, {File: "a.go", Start: 6, End: 6, Lines: 1}}},
		{"unordered and repeated lines merge as if sorted and unique", []domain.Line{{File: "a.go", Line: 7}, {File: "a.go", Line: 5}, {File: "a.go", Line: 6}, {File: "a.go", Line: 5}},
			[]domain.Range{{File: "a.go", Start: 5, End: 7, Lines: 3}}},
		{"adjacent numbers in different files never merge", []domain.Line{{File: "a.go", Line: 5}, {File: "b.go", Line: 6}},
			[]domain.Range{{File: "a.go", Start: 5, End: 5, Lines: 1}, {File: "b.go", Start: 6, End: 6, Lines: 1}}},
		{"ranges come sorted by file and then start", []domain.Line{{File: "b.go", Line: 1}, {File: "a.go", Line: 20}, {File: "a.go", Line: 2}},
			[]domain.Range{{File: "a.go", Start: 2, End: 2, Lines: 1}, {File: "a.go", Start: 20, End: 20, Lines: 1}, {File: "b.go", Start: 1, End: 1, Lines: 1}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := domain.Ranges(c.lines); !slices.Equal(got, c.want) {
				t.Errorf("Ranges = %v, want %v", got, c.want)
			}
		})
	}
}

func TestWorstOrdersTheLargestRangeFirstAndLeavesItsInputAlone(t *testing.T) {
	small := domain.Range{File: "b.go", Start: 1, End: 1, Lines: 1}
	smallA := domain.Range{File: "a.go", Start: 9, End: 9, Lines: 1}
	smallA2 := domain.Range{File: "a.go", Start: 30, End: 30, Lines: 1}
	big := domain.Range{File: "z.go", Start: 4, End: 8, Lines: 5}
	mid := domain.Range{File: "a.go", Start: 12, End: 14, Lines: 3}
	for _, c := range []struct {
		name string
		in   []domain.Range
		want []domain.Range
	}{
		{"none", nil, nil},
		{"most lines first", []domain.Range{small, mid, big}, []domain.Range{big, mid, small}},
		{"equal sizes by file and then start", []domain.Range{smallA2, small, smallA}, []domain.Range{smallA, smallA2, small}},
		{"size outranks file and start", []domain.Range{smallA, big, mid}, []domain.Range{big, mid, smallA}},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := slices.Clone(c.in)
			got := domain.Worst(c.in)
			if !slices.Equal(got, c.want) {
				t.Errorf("Worst = %v, want %v", got, c.want)
			}
			if !slices.Equal(c.in, before) {
				t.Errorf("Worst reordered its input: %v, was %v", c.in, before)
			}
		})
	}
}

func TestFitKeepsTheFirstRangesUnderTheLimit(t *testing.T) {
	r := func(line int) domain.Range { return domain.Range{File: "a.go", Start: line, End: line, Lines: 1} }
	three := []domain.Range{r(1), r(2), r(3)}
	for _, c := range []struct {
		name      string
		in        []domain.Range
		limit     int
		wantShown []domain.Range
		wantLeft  int
	}{
		{"fewer than the limit", three, 5, three, 0},
		{"as many as the limit", three, 3, three, 0},
		{"more than the limit keeps the first and counts the rest", three, 2, three[:2], 1},
		{"a limit of one", three, 1, three[:1], 2},
		{"a limit of zero shows none", three, 0, nil, 3},
		{"a negative limit shows none", three, -4, nil, 3},
		{"no range", nil, 10, nil, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			shown, left := domain.Fit(c.in, c.limit)
			if !slices.Equal(shown, c.wantShown) || left != c.wantLeft {
				t.Errorf("Fit = %v, %d; want %v, %d", shown, left, c.wantShown, c.wantLeft)
			}
		})
	}
}

func TestAnnotationCapIsGitHubsTenPerStep(t *testing.T) {
	if domain.AnnotationCap != 10 {
		t.Errorf("AnnotationCap = %d, want 10", domain.AnnotationCap)
	}
}

func TestChangedIsTheUncoveredRangesWorstFirst(t *testing.T) {
	// calc.go: Double (7-9) is covered, Triple (12-14) is not; extra.go has
	// one uncovered line 3 and one covered line 4; untouched.go has an
	// uncovered line no change reaches.
	files := map[string]map[int]bool{
		"calc/calc.go":      {4: true, 7: true, 8: true, 9: true, 12: false, 13: false, 14: false},
		"extra/extra.go":    {3: false, 4: true},
		"untouched/last.go": {2: false},
	}
	changes := []domain.Change{
		{Path: "extra/extra.go", Hunks: []domain.Hunk{{Start: 1, Count: 4}}},
		{Path: "calc/calc.go", Hunks: []domain.Hunk{{Start: 5, Count: 10}}},
		{Path: "docs/notes.md", Hunks: []domain.Hunk{{Start: 1, Count: 3}}},
	}
	settings := domain.Settings{ScenarioCommand: "go test ./features", Binaries: []string{"./cmd/..."}}
	measurer := &porttest.Measurer{Result: measured(files)}
	diff := &porttest.Diff{Result: changes}
	var log strings.Builder
	got, err := domain.Changed(context.Background(), measurer, diff, settings, "origin/main", &log)
	if err != nil {
		t.Fatalf("Changed: %v", err)
	}
	want := []domain.Range{
		{File: "calc/calc.go", Start: 12, End: 14, Lines: 3},
		{File: "extra/extra.go", Start: 3, End: 3, Lines: 1},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Changed = %v, want %v", got, want)
	}
	if !slices.Equal(diff.Asked, []string{"origin/main"}) {
		t.Errorf("the diff was asked for %q, want origin/main once", diff.Asked)
	}
	wantRequest := domain.Request{ScenarioCommand: "go test ./features", Binaries: []string{"./cmd/..."}}
	if len(measurer.Requests) != 1 || measurer.Requests[0].ScenarioCommand != wantRequest.ScenarioCommand || !slices.Equal(measurer.Requests[0].Binaries, wantRequest.Binaries) {
		t.Errorf("the measurement was asked for %+v, want %+v once", measurer.Requests, wantRequest)
	}
}

func TestChangedReturnsEveryRangeWithoutACap(t *testing.T) {
	lines := map[int]bool{}
	for i := 0; i < 15; i++ {
		lines[1+i*2] = false // every other line, so each is a range of its own
	}
	got, err := domain.Changed(context.Background(), &porttest.Measurer{Result: measured(map[string]map[int]bool{"w.go": lines})},
		&porttest.Diff{Result: []domain.Change{{Path: "w.go", Hunks: []domain.Hunk{{Start: 1, Count: 40}}}}}, domain.Settings{}, "base", nil)
	if err != nil {
		t.Fatalf("Changed: %v", err)
	}
	if len(got) != 15 {
		t.Errorf("Changed gave %d ranges, want all 15", len(got))
	}
}

func TestChangedWithNothingUncoveredIsEmptyAndNotAnError(t *testing.T) {
	got, err := domain.Changed(context.Background(),
		&porttest.Measurer{Result: measured(map[string]map[int]bool{"a.go": {1: true}})},
		&porttest.Diff{Result: []domain.Change{{Path: "a.go", Hunks: []domain.Hunk{{Start: 1, Count: 1}}}, {Path: "notes.txt", Hunks: []domain.Hunk{{Start: 1, Count: 1}}}}},
		domain.Settings{}, "base", nil)
	if err != nil || len(got) != 0 {
		t.Errorf("Changed = %v, %v; want no range and no error", got, err)
	}
}

func TestChangedStopsAtABadBaseBeforeMeasuring(t *testing.T) {
	for _, bad := range []error{domain.ErrBase, domain.ErrNoRepository} {
		measurer := &porttest.Measurer{}
		got, err := domain.Changed(context.Background(), measurer, &porttest.Diff{Err: bad}, domain.Settings{}, "nope", nil)
		if !errors.Is(err, bad) || got != nil {
			t.Errorf("Changed = %v, %v; want no range and %v", got, err, bad)
		}
		if len(measurer.Requests) != 0 {
			t.Errorf("a failed diff still measured: %+v", measurer.Requests)
		}
	}
}

func TestChangedReturnsAFailedMeasurementAsItWas(t *testing.T) {
	failed := domain.ScenarioFailed{Command: "x", Err: errors.New("exit 1")}
	got, err := domain.Changed(context.Background(), &porttest.Measurer{Err: failed},
		&porttest.Diff{Result: []domain.Change{{Path: "a.go", Hunks: []domain.Hunk{{Start: 1, Count: 1}}}}}, domain.Settings{}, "base", nil)
	var tests domain.ScenarioFailed
	if !errors.As(err, &tests) || got != nil {
		t.Errorf("Changed = %v, %v; want no range and ScenarioFailed", got, err)
	}
}
