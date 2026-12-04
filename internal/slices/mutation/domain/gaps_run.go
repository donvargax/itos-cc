package domain

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	langport "github.com/donvargax/itos-cc/internal/lang/port"
	selected "github.com/donvargax/itos-cc/internal/selection"
	selport "github.com/donvargax/itos-cc/internal/selection/port"
)

// GapSite is a mutation site with the lines of the function it is in.
type GapSite struct {
	ListedSite
	First, Last int
}

// GapSource is one Go file and its sites in line order, File slash-separated
// from the project root.
type GapSource struct {
	File   string
	Source []byte
	Sites  []GapSite
}

// GapSources reads the sites of files, which are Go sources, as List does,
// each file named slash-separated from root.
func GapSources(ctx context.Context, files []string, tree selport.Tree, surroundings langport.Surroundings, root string) ([]GapSource, error) {
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	if tree == nil || surroundings == nil {
		return nil, errors.New("mutation source tree binding is missing")
	}
	var out []GapSource
	for _, path := range files {
		f, err := selected.Parse(ctx, tree, surroundings, path)
		if err != nil {
			return out, err
		}
		source := GapSource{File: slashRelative(root, path), Source: slices.Clone(f.Src)}
		for _, site := range slices.SortedStableFunc(slices.Values(Sites(f)), LineOrder) {
			unit := f.Units[site.Unit]
			source.Sites = append(source.Sites, GapSite{
				ListedSite: ListedSite{Site: site, File: source.File, Function: UnitID(unit.Namespace, unit.Name)},
				First:      unit.StartLine, Last: unit.EndLine,
			})
		}
		f.Close()
		out = append(out, source)
	}
	return out, stopped(ctx, nil)
}

// gapper is one gap run.
type gapper struct {
	runner    GapRunner
	in        GapInputs
	own       GapOwnership
	baselines map[string]gapBaseline
	say       func(string)
}

// gapBaseline is what the owners of a function do with no mutant, run twice.
type gapBaseline struct {
	work     int
	blocked  []string // the owners that fail, or what stops them from running
	flaky    []string // the owners whose result differs between the two runs
	clock    bool     // a limit of the test tool's own cut a run
	backstop bool
}

// Gaps judges each site of sources by the tests that own its function, and
// reports it. A site no test owns is uncovered and runs nothing; the owners
// of the rest run twice with no mutant, to find a test that fails or that
// changes its result, and a mutant of owners that do neither runs against
// them, and once more where it was not cut, to see its result hold. say, if
// not nil, is told each site as it is judged. A stopped run returns the
// records it has with the cause.
func Gaps(ctx context.Context, runner GapRunner, in GapInputs, sources []GapSource, say func(string)) ([]GapRecord, error) {
	own, err := runner.Owners(ctx, in)
	if err != nil {
		return nil, err
	}
	g := &gapper{runner: runner, in: in, own: own, baselines: map[string]gapBaseline{}, say: say}
	var records []GapRecord
	for _, source := range sources {
		for _, site := range source.Sites {
			if ctx.Err() != nil {
				return records, context.Cause(ctx)
			}
			record, err := g.judge(ctx, source, site)
			if err != nil {
				return records, err
			}
			records = append(records, record)
		}
	}
	return records, nil
}

// owners are the tests of the ownership whose baseline coverage counts a
// block of the function of site, sorted.
func (g *gapper) owners(source GapSource, site GapSite) []GapTest {
	var tests []GapTest
	for key, profile := range g.own.Profiles {
		if profile.Counts(source.File, site.First, site.Last) {
			tests = append(tests, g.own.Tests[key])
		}
	}
	sort.Slice(tests, func(i, j int) bool {
		if tests[i].Scenario != tests[j].Scenario {
			return tests[i].Scenario
		}
		return tests[i].Key() < tests[j].Key()
	})
	return tests
}

func (g *gapper) judge(ctx context.Context, source GapSource, site GapSite) (GapRecord, error) {
	record := GapRecord{File: source.File, Line: site.Line, Column: site.Column, Original: site.Original, Replacement: site.Replacement, Function: site.Function}
	owners := g.owners(source, site)
	for _, t := range owners {
		record.Owners = append(record.Owners, t.Name)
	}
	if g.say != nil {
		g.say(record.File + ":" + strconv.Itoa(record.Line) + ":" + strconv.Itoa(record.Column))
	}
	if len(owners) == 0 {
		record.Verdict = GapUncovered
		record.NextStep = gapNextStep(record, owners, "")
		return record, nil
	}
	base, err := g.baseline(ctx, owners)
	if err != nil {
		return record, err
	}
	record.WorkBaseline = base.work
	finish := func(v GapVerdict, detail string) (GapRecord, error) {
		record.Verdict = v
		record.NextStep = gapNextStep(record, owners, detail)
		return record, nil
	}
	switch {
	case base.backstop:
		return finish(GapTimeout, "")
	case base.clock:
		return finish(GapIndeterminate, "the owners were cut by a time limit with no mutant")
	case len(base.blocked) > 0:
		return finish(GapBlocked, strings.Join(base.blocked, "\x00"))
	case len(base.flaky) > 0:
		return finish(GapIndeterminate, "flaky:"+strings.Join(base.flaky, "\x00"))
	}
	trial := GapTrial{Tests: owners, Overlay: map[string][]byte{source.File: site.Apply(source.Source)}}
	first, err := g.runner.Run(ctx, g.in, trial)
	if err != nil {
		return record, err
	}
	record.WorkMutant = first.Work
	verdict, detail := gapClass(first, base)
	if verdict == GapKilled || verdict == GapSurvived || verdict == GapExtraWork || verdict == GapCrashed {
		again, err := g.runner.Run(ctx, g.in, trial)
		if err != nil {
			return record, err
		}
		if v, _ := gapClass(again, base); v != verdict {
			return finish(GapIndeterminate, "the result differs when the mutant runs again: "+string(verdict)+", then "+string(v))
		}
	}
	return finish(verdict, detail)
}

// gapClass is the verdict of one run of the owners against their baseline,
// and the detail a next step names.
func gapClass(o GapOutcome, base gapBaseline) (GapVerdict, string) {
	switch {
	case o.Backstop:
		return GapTimeout, ""
	case o.CutByClock:
		return GapIndeterminate, "a time limit of the test tool cut the run"
	case o.BuildFailed:
		return GapIndeterminate, "the mutant does not build"
	case o.Passed && o.Work > base.work*GapWorkFactor:
		return GapExtraWork, ""
	case o.Passed:
		return GapSurvived, ""
	case o.Panicked:
		return GapCrashed, o.PanicText
	}
	return GapKilled, ""
}

// baseline runs the owners twice with no mutant, once for each set.
func (g *gapper) baseline(ctx context.Context, owners []GapTest) (gapBaseline, error) {
	var keys []string
	for _, t := range owners {
		keys = append(keys, t.Key())
	}
	key := strings.Join(keys, "\x00")
	if b, ok := g.baselines[key]; ok {
		return b, nil
	}
	a, err := g.runner.Run(ctx, g.in, GapTrial{Tests: owners})
	if err != nil {
		return gapBaseline{}, err
	}
	b, err := g.runner.Run(ctx, g.in, GapTrial{Tests: owners})
	if err != nil {
		return gapBaseline{}, err
	}
	base := gapBaseline{work: max(a.Work, b.Work), backstop: a.Backstop || b.Backstop, clock: a.CutByClock || b.CutByClock}
	names := func(o GapOutcome) []string {
		if len(o.FailedTests) > 0 {
			return o.FailedTests
		}
		var all []string
		for _, t := range owners {
			all = append(all, t.Name)
		}
		return all
	}
	switch {
	case a.BuildFailed || b.BuildFailed:
		base.blocked = []string{"the owners do not build"}
	case !a.Passed && !b.Passed:
		base.blocked = sortedUnion(names(a), names(b))
	case a.Passed != b.Passed:
		differing := symmetricDifference(a.FailedTests, b.FailedTests)
		if len(differing) == 0 {
			for _, t := range owners {
				differing = append(differing, t.Name)
			}
		}
		base.flaky = differing
	}
	g.baselines[key] = base
	return base, nil
}

func sortedUnion(a, b []string) []string {
	set := map[string]bool{}
	for _, s := range append(slices.Clone(a), b...) {
		set[s] = true
	}
	return sortedSet(set)
}

func symmetricDifference(a, b []string) []string {
	set := map[string]bool{}
	for _, s := range a {
		set[s] = !slices.Contains(b, s)
	}
	for _, s := range b {
		if !slices.Contains(a, s) {
			set[s] = true
		}
	}
	for s, in := range set {
		if !in {
			delete(set, s)
		}
	}
	return sortedSet(set)
}

// slashRelative is path from root, slash-separated; path itself if it is
// not beneath root.
func slashRelative(root, path string) string {
	return filepath.ToSlash(relativeName(root, path))
}
