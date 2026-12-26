package domain_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/donvargax/itos-cc/internal/slices/hot/domain"
	"github.com/donvargax/itos-cc/internal/slices/hot/domain/porttest"
)

var now = time.Date(2026, 6, 30, 12, 0, 0, 0, time.UTC)

func commit(sha string, days int, merge bool) domain.Commit {
	return domain.Commit{SHA: sha, Committed: now.AddDate(0, 0, -days), Merge: merge}
}

// A line that holds a merge is sampled by its merges, even when none of them
// is in the window, never by the commits beside them.
func TestALineWithMergesSamplesItsMergesAlone(t *testing.T) {
	history := porttest.History{
		Given:   domain.Line{Revision: "main", Head: "c", Commits: []domain.Commit{commit("c", 1, false), commit("m", 20, true)}},
		Changed: map[string][]string{"c": {"a"}, "m": {"b"}},
	}
	got, err := domain.Measured(context.Background(), history, domain.Query{Days: 14, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if got.Sample != domain.SampleMerges || got.Changes != 0 || len(got.Files) != 0 {
		t.Errorf("14 days: %+v", got)
	}
	got, err = domain.Measured(context.Background(), history, domain.Query{Days: 20, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if got.Changes != 1 || len(got.Files) != 1 || got.Files[0].Path != "b" {
		t.Errorf("20 days, its edge: %+v", got)
	}
}

// A pair of changes counts once however many paths it shares, and only the
// paths named are left out.
func TestOverlapCountsEachPairOfChangesOnce(t *testing.T) {
	history := porttest.History{
		Given:   domain.Line{Commits: []domain.Commit{commit("1", 1, false), commit("2", 1, false)}},
		Changed: map[string][]string{"1": {"a", "b", "c"}, "2": {"c", "b", "a", "a"}},
	}
	got, err := domain.Measured(context.Background(), history, domain.Query{Days: 14, Now: now, Without: []string{"b", "a", "b"}})
	if err != nil {
		t.Fatal(err)
	}
	want := domain.Overlap{All: domain.Measure{Overlapping: 1, Of: 1, Share: 1}, Adjacent: domain.Measure{Overlapping: 1, Of: 1, Share: 1}}
	if got.Overlap != want || got.OverlapWithout != want || !reflect.DeepEqual(got.Without, []string{"a", "b"}) {
		t.Errorf("%+v", got)
	}
	if got.Files[0].Changes != 2 || got.Pairs[0] != (domain.Pair{Files: [2]string{"a", "b"}, Changes: 2}) {
		t.Errorf("a path a change names twice counts once: %+v %+v", got.Files, got.Pairs)
	}
}

func TestAHistoryThatFailsIsTheReportsFailure(t *testing.T) {
	if _, err := domain.Measured(context.Background(), porttest.History{Err: domain.ErrNoRepository}, domain.Query{Days: 1, Now: now}); !errors.Is(err, domain.ErrNoRepository) {
		t.Errorf("%v", err)
	}
}

func TestFlagsAreThePathsAlone(t *testing.T) {
	for path, want := range map[string]domain.Flags{
		"a/b_test.go":           {Test: true},
		"test.go":               {},
		"testdata/a.json":       {Test: true},
		"api/generated/a.go":    {Generated: true},
		"web/app.min.js":        {Generated: true},
		"node_modules/a/go.sum": {Generated: true, Vendored: true},
		"vendor":                {},
	} {
		if got := domain.FlagsOf(path); got != want {
			t.Errorf("FlagsOf(%q) = %+v, want %+v", path, got, want)
		}
	}
}
