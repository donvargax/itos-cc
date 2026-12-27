package domain_test

import (
	"slices"
	"strconv"
	"testing"

	"pgregory.net/rapid"

	"github.com/donvargax/itos-cc/internal/coverage"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// Every row is counted once, both ways or one way or none, whatever the
// drivers, tags and deferrals.
func TestEveryRowIsPlacedOnce(t *testing.T) {
	tags := rapid.SliceOfDistinct(rapid.SampledFrom([]string{"@binary-only", "@in-process-only", "@T-1"}), rapid.ID[string])
	rapid.Check(t, func(t *rapid.T) {
		facts := domain.Facts{Deferred: map[string]string{"@T-1": "later"}}
		for range rapid.IntRange(0, 8).Draw(t, "rows") {
			facts.Rows = append(facts.Rows, domain.Row{Tags: tags.Draw(t, "tags")})
		}
		for range rapid.IntRange(0, 3).Draw(t, "drivers") {
			facts.Drivers = append(facts.Drivers, domain.Driver{Kind: rapid.SampledFrom([]string{domain.Binary, domain.InProcess}).Draw(t, "kind"), Defers: rapid.Bool().Draw(t, "defers")})
		}
		s := domain.Judge(facts).Scenarios
		if s.Both+s.BinaryOnly+s.InProcessOnly+s.Neither != len(facts.Rows) || len(s.OneWay) != len(facts.Rows)-s.Both {
			t.Fatalf("%d rows placed as %+v", len(facts.Rows), s)
		}
	})
}

// A statement counts once however many profiles name it, the scenarios'
// covered are among every test's, and the total is the packages' sum.
func TestAStatementIsCountedOnce(t *testing.T) {
	entries := rapid.SliceOf(rapid.Custom(func(t *rapid.T) coverage.Entry {
		return coverage.Entry{
			Path: rapid.SampledFrom([]string{"m/a/a.go", "m/b/b.go", "other/c.go"}).Draw(t, "path"),
			Segments: []coverage.Segment{{
				Key: rapid.SampledFrom([]string{"1", "2", "3"}).Draw(t, "block"), Total: 2,
				Covered: rapid.SampledFrom([]float64{0, 2}).Draw(t, "covered"),
			}},
		}
	}))
	rapid.Check(t, func(t *rapid.T) {
		p := domain.Profiles{Statements: entries.Draw(t, "statements"), Scenarios: entries.Draw(t, "scenarios"), Others: entries.Draw(t, "others")}
		once := domain.TallyOf("m", p, nil)
		twice := domain.TallyOf("m", domain.Profiles{
			Statements: append(slices.Clone(p.Statements), p.Statements...),
			Scenarios:  append(slices.Clone(p.Scenarios), p.Scenarios...),
			Others:     append(slices.Clone(p.Others), p.Others...),
		}, nil)
		var statements, scenario, combined int
		for i, f := range once.Packages {
			statements, scenario, combined = statements+f.Statements, scenario+*f.ScenarioCovered, combined+*f.CombinedCovered
			if *f.ScenarioCovered > *f.CombinedCovered || *f.CombinedCovered > f.Statements {
				t.Fatalf("%+v", f)
			}
			if g := twice.Packages[i]; g.Statements != f.Statements || *g.ScenarioCovered != *f.ScenarioCovered || *g.CombinedCovered != *f.CombinedCovered {
				t.Fatalf("counted twice: %+v then %+v", f, g)
			}
		}
		if total := once.Total; total.Statements != statements || *total.ScenarioCovered != scenario || *total.CombinedCovered != combined {
			t.Fatalf("total %+v", total)
		}
	})
}

// A line only examples cover is one they cover and no other profile does, and
// a gap never leaves a comparison complete.
func TestOnlyExamplesLinesAreCoveredByNoOther(t *testing.T) {
	entries := rapid.SliceOfN(rapid.Custom(func(t *rapid.T) coverage.Entry {
		line := rapid.IntRange(1, 5).Draw(t, "line")
		return coverage.Entry{Path: "m/a/a.go", Segments: []coverage.Segment{{
			Start: line, End: line + rapid.IntRange(0, 2).Draw(t, "more"), Key: strconv.Itoa(line), Total: 1,
			Covered: rapid.SampledFrom([]float64{0, 1}).Draw(t, "covered"),
		}}}
	}), 1, 5)
	lines := func(entries []coverage.Entry) map[int]bool {
		out := map[int]bool{}
		for _, e := range entries {
			for _, s := range e.Segments {
				for l := s.Start; s.Covered > 0 && l <= s.End; l++ {
					out[l] = true
				}
			}
		}
		return out
	}
	rapid.Check(t, func(t *rapid.T) {
		p := domain.Profiles{Statements: entries.Draw(t, "statements"), Examples: entries.Draw(t, "examples"), Others: entries.Draw(t, "others"), Scenarios: entries.Draw(t, "scenarios")}
		gap := rapid.Bool().Draw(t, "gap")
		var gaps domain.Gaps
		if gap {
			gaps.Skipped = []string{"a"}
		}
		got := domain.CompareOf("m", p, gaps)
		examples, others, scenarios := lines(p.Examples), lines(p.Others), lines(p.Scenarios)
		var want []int
		for l := 1; l <= 7; l++ {
			if examples[l] && !others[l] && !scenarios[l] {
				want = append(want, l)
			}
		}
		var only []int
		for _, f := range got.Packages[0].Files {
			only = append(only, f.Lines...)
		}
		if !slices.Equal(only, want) || (got.Status == domain.Complete) == gap {
			t.Fatalf("%v %s, want %v", only, got.Status, want)
		}
	})
}
