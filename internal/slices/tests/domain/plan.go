package domain

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// TestRef is a unit test a plan names: Name "" is the whole package.
type TestRef struct {
	Package string
	Name    string
}

// UnitTest is a test a unit job runs: a TestRef, and for a package whole the
// tests it leaves to other units (the catch-all of a split package).
type UnitTest struct {
	TestRef
	Except []string
}

// Trailer is a commit's trailer, as git's trailer block holds it.
type Trailer struct {
	Key   string
	Value string
}

// Commit is a commit of the range a plan reads, with its trailers.
type Commit struct {
	SHA      string
	Trailers []Trailer
}

// ErrFrom is a FROM no commit git can read, and ErrTo a TO none; ErrNoRepository
// is a project that is in no git repository.
var (
	ErrFrom         = errors.New("FROM is no commit git can read")
	ErrTo           = errors.New("TO is no commit git can read")
	ErrNoRepository = errors.New("the project is in no git repository")
)

// History is the project's commits, as the plan reads them.
type History interface {
	// Commits are the commits of FROM..TO, the oldest first, with their
	// trailers: ErrFrom or ErrTo when a rev names no commit, ErrNoRepository
	// when there is no repository to ask.
	Commits(ctx context.Context, from, to string) ([]Commit, error)
	// Diff is the files FROM..TO changed, as git diff -U0 FROM TO gives
	// them, by their paths from the project's root, with TO's text of
	// each file of the language and each feature file.
	Diff(ctx context.Context, from, to string) ([]Change, error)
}

// PlanInput is what a plan is made from.
type PlanInput struct {
	// Full plans the whole suite.
	Full bool
	// FromReason, when not empty, says why FROM could not be read: the plan
	// is the full suite.
	FromReason string
	Language   Language
	// Template is the scenario command's template, the language's default
	// when it is empty.
	Template string
	// Suite is the package the language's scenarios run from, which a full
	// plan leaves out of its unit jobs when there are scenarios.
	Suite string
	// SmokeTag is the tag that puts a live scenario in the smoke set.
	SmokeTag string
	Features []Feature
	Packages []Package
	Commits  []Commit
	// Changes are the files the range changed, and FeaturesDir the feature
	// folder from the project's root, "" for the root itself.
	Changes     []Change
	FeaturesDir string
	// Importers are the packages that import each package; it is called
	// once, when a changed source file needs it.
	Importers func() (map[string][]string, error)
	// NoImporters leaves out the expansion of a changed source file to the
	// tests of its package and of the packages that import it; Full ignores it.
	NoImporters bool
	Timings     Timings
	Shards      int
	// Prior are the checks that already passed on this tree: whatever the
	// plan selects of them is left out before the jobs are balanced.
	Prior CheckSet
}

// ScenarioItem is a scenario a plan runs, where it is and what named it.
type ScenarioItem struct {
	ID      string   `json:"id"`
	File    string   `json:"file"`
	Sources []string `json:"sources"`
}

// TestItem is a unit test a plan runs: Name "" is the whole package.
type TestItem struct {
	Package string `json:"package"`
	Name    string `json:"name"`
	// Except are the tests a catch-all (Name "") leaves to other units.
	Except  []string `json:"except,omitempty"`
	Sources []string `json:"sources"`
	// Weight is the estimated seconds the test takes.
	Weight float64 `json:"weight"`
}

// Shard is a job's place among the jobs of its kind.
type Shard struct {
	Index int `json:"index"`
	Of    int `json:"of"`
}

// Job is a command the workflow runs, with what it runs.
type Job struct {
	Name      string         `json:"name"`
	Language  string         `json:"language"`
	Kind      string         `json:"kind"`
	Shard     Shard          `json:"shard"`
	Scenarios []ScenarioItem `json:"scenarios,omitempty"`
	Tests     []TestItem     `json:"tests,omitempty"`
	Command   string         `json:"command"`
	Report    string         `json:"report,omitempty"`
	// Weight is the estimated seconds the job takes, the sum of its tests.
	Weight float64 `json:"weight"`
}

// Plan is the tests a change runs.
type Plan struct {
	Full    bool     `json:"full"`
	Reasons []string `json:"reasons"`
	// Importers is whether a changed source file selects the tests of the
	// packages that import it: false only when --no-importers was on.
	Importers bool  `json:"importers"`
	Jobs      []Job `json:"jobs"`
}

var idPattern = regexp.MustCompile(`\bID-[A-Za-z0-9]+-[0-9]+\b`)

// IDsIn are the scenario IDs a text names, each with its @, in order, once.
func IDsIn(text string) []string {
	var ids []string
	for _, id := range idPattern.FindAllString(text, -1) {
		if id = Tag(id); !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// collector gathers what a plan runs, with the sources that named each.
type collector struct {
	live      map[string]string
	scenarios map[string][]string
	smoked    map[string]bool
	whole     map[string][]string
	tests     map[TestRef][]string
	// except are, for a package selected whole, its tests that already
	// passed, which its job leaves out.
	except  map[string][]string
	reasons []string
	imports map[string][]string
}

func (c *collector) reason(format string, args ...any) {
	if text := fmt.Sprintf(format, args...); !slices.Contains(c.reasons, text) {
		c.reasons = append(c.reasons, text)
	}
}

func add(sources []string, source string) []string {
	if slices.Contains(sources, source) {
		return sources
	}
	return append(sources, source)
}

func (c *collector) scenario(id, source string) {
	c.scenarios[id] = add(c.scenarios[id], source)
}

func (c *collector) test(t TestRef, source string) {
	if t.Name == "" {
		c.whole[t.Package] = add(c.whole[t.Package], source)
		return
	}
	c.tests[t] = add(c.tests[t], source)
}

// named adds the IDs a source names, each a reason for the full suite when
// it is no live scenario.
func (c *collector) named(ids []string, source, where string) {
	for _, id := range ids {
		if _, ok := c.live[id]; !ok {
			c.reason("%s: %s is no live scenario", where, id)
			continue
		}
		c.scenario(id, source)
	}
}

// MakePlan is the tests the input's change runs: the smoke set and what the
// commits' trailers name and what the diff of the range reaches, the whole
// suite when the input says so or when something they name cannot be read.
func MakePlan(in PlanInput) Plan {
	c := &collector{live: map[string]string{}, scenarios: map[string][]string{}, smoked: map[string]bool{}, whole: map[string][]string{}, tests: map[TestRef][]string{}, except: map[string][]string{}}
	for _, f := range in.Features {
		for _, s := range f.Scenarios {
			if s.Live && s.ID != "" {
				c.live[s.ID] = f.File
			}
		}
	}
	full := in.Full
	if in.FromReason != "" {
		full = true
		c.reason("%s", in.FromReason)
	}
	if !full {
		c.smoke(in)
		c.trailers(in)
		c.diff(in)
		full = len(c.reasons) > 0
	}
	if full {
		c.everything(in)
	}
	c.subtract(in)
	plan := Plan{Full: full, Reasons: []string{}, Importers: in.Full || !in.NoImporters, Jobs: []Job{}}
	if full && !in.Full {
		plan.Reasons = c.reasons
	}
	if jobs := c.jobs(in, full); jobs != nil {
		plan.Jobs = jobs
	}
	return plan
}

// smoke adds the smoke set: every live scenario carrying the smoke tag and
// every unit test the language marks.
func (c *collector) smoke(in PlanInput) {
	for _, f := range in.Features {
		for _, s := range f.Scenarios {
			if s.Live && s.ID != "" && s.Has(in.SmokeTag) {
				c.scenario(s.ID, "smoke")
				c.smoked[s.ID] = true
			}
		}
	}
	for _, p := range in.Packages {
		for _, name := range p.Smoke {
			c.test(TestRef{Package: p.Name, Name: name}, "smoke")
		}
	}
}

func (c *collector) trailers(in PlanInput) {
	for _, commit := range in.Commits {
		source := "trailer " + commit.SHA[:min(8, len(commit.SHA))]
		where := "commit " + source[len("trailer "):]
		for _, t := range commit.Trailers {
			switch strings.ToLower(t.Key) {
			case "scenarios":
				for _, token := range strings.FieldsFunc(t.Value, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
					if ids := IDsIn(token); len(ids) == 1 && Tag(token) == ids[0] {
						c.named(ids, source, where)
						continue
					}
					c.reason("%s: Scenarios names %q, which is no scenario ID", where, token)
				}
			case "test":
				if ref, ok := in.Language.Test(t.Value); ok {
					c.test(ref, source)
				} else {
					c.reason("%s: Test trailer %q is not a package and a test name", where, t.Value)
				}
			}
		}
	}
}

// subtract leaves out what in.Prior says already passed: a scenario, a named
// test, and for a package selected whole the tests of it that passed, the
// package itself when all of its tests did. Passed smoke scenarios take the
// smoke tag from the rest, which the job then names by their IDs.
func (c *collector) subtract(in PlanInput) {
	units, ids := in.Prior.Units(), in.Prior.Scenarios()
	smokeLeft := false
	for id := range c.scenarios {
		if ids[id] {
			smokeLeft = smokeLeft || c.smoked[id]
			delete(c.scenarios, id)
			delete(c.smoked, id)
		}
	}
	if smokeLeft {
		clear(c.smoked)
	}
	for ref := range c.tests {
		if units[ref] {
			delete(c.tests, ref)
		}
	}
	for _, p := range in.Packages {
		if _, whole := c.whole[p.Name]; !whole {
			continue
		}
		var passed []string
		all := append(slices.Clone(p.Tests), p.Others...)
		for _, name := range all {
			if units[TestRef{Package: p.Name, Name: name}] {
				passed = append(passed, name)
			}
		}
		slices.Sort(passed)
		switch {
		case len(passed) == 0:
		case len(passed) == len(all):
			delete(c.whole, p.Name)
		default:
			c.except[p.Name] = passed
		}
	}
}

// everything is every live scenario and every package, whole.
func (c *collector) everything(in PlanInput) {
	c.scenarios, c.smoked, c.whole, c.tests = map[string][]string{}, map[string]bool{}, map[string][]string{}, map[TestRef][]string{}
	for id := range c.live {
		c.scenarios[id] = []string{}
	}
	for _, p := range in.Packages {
		if len(p.Tests) == 0 || (in.Suite != "" && p.Name == in.Suite && len(c.live) > 0) {
			continue
		}
		c.whole[p.Name] = []string{}
	}
}

func (c *collector) jobs(in PlanInput, full bool) []Job {
	n := max(in.Shards, 1)
	var jobs []Job
	scenarios := slices.Sorted(maps2keys(c.scenarios))
	template := in.Template
	if template == "" {
		template = in.Language.ScenarioTemplate()
	}
	// The smoke scenarios run by their tag, so they all belong to the first
	// job; the others are sharded by what they name.
	var named, smoked []string
	for _, id := range scenarios {
		if c.smoked[id] {
			smoked = append(smoked, id)
		} else {
			named = append(named, id)
		}
	}
	groups := balance(named, scenarioWeights(named, in.Timings), n, preload(smoked, in.Timings))
	if len(groups) > 0 {
		groups[0] = append(groups[0], smoked...)
	}
	for i, group := range groups {
		if len(group) == 0 {
			continue
		}
		job := Job{Name: fmt.Sprintf("%s-scenarios-%d", in.Language.Key(), i+1), Language: in.Language.Key(), Kind: "scenarios", Shard: Shard{Index: i + 1, Of: n}}
		slices.Sort(group)
		var tags []string
		for _, id := range group {
			job.Scenarios = append(job.Scenarios, ScenarioItem{ID: id, File: c.live[id], Sources: c.scenarios[id]})
			if !c.smoked[id] {
				tags = append(tags, id)
			}
		}
		if len(smoked) > 0 && i == 0 {
			tags = append([]string{Tag(in.SmokeTag)}, tags...)
		}
		for _, w := range scenarioWeights(group, in.Timings) {
			job.Weight += w
		}
		job.Report = job.Name + ".cucumber.json"
		job.Command = in.Language.Scenarios(template, tags, group, job.Report)
		jobs = append(jobs, job)
	}
	units := c.units(in, full)
	keys := make([]string, 0, len(units))
	for k := range units {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	weights := map[string]float64{}
	for k, u := range units {
		weights[k] = u.weight
	}
	for i, group := range balance(keys, weights, n, 0) {
		if len(group) == 0 {
			continue
		}
		job := Job{Name: fmt.Sprintf("%s-unit-%d", in.Language.Key(), i+1), Language: in.Language.Key(), Kind: "unit", Shard: Shard{Index: i + 1, Of: n}}
		slices.Sort(group)
		var refs []UnitTest
		for _, k := range group {
			job.Tests = append(job.Tests, units[k].items...)
			refs = append(refs, units[k].refs...)
			job.Weight += units[k].weight
		}
		job.Command = in.Language.Unit(refs)
		jobs = append(jobs, job)
	}
	return jobs
}

// unit is what a unit job runs as one piece: a package whole, some of its
// named tests, one timed test of a split package or its catch-all.
type unit struct {
	items  []TestItem
	refs   []UnitTest
	weight float64
}

// units are the pieces unit tests are balanced by, each under a key that
// sorts a package's pieces together. A full plan splits a package into one
// unit per timed top-level test, and a catch-all for the rest, when the
// timings hold per-test times for it.
func (c *collector) units(in PlanInput, full bool) map[string]unit {
	raw := map[string]weight{}
	out := map[string]unit{}
	packages := map[string]bool{}
	for p := range c.whole {
		packages[p] = true
	}
	for t := range c.tests {
		packages[t.Package] = true
	}
	names := slices.Sorted(maps2keys(packages))
	catchAll := map[string]bool{}
	for _, p := range names {
		if _, whole := c.whole[p]; !whole || !full {
			continue
		}
		timed := in.timedTests(p)
		if len(timed) == 0 {
			continue
		}
		credited := c.except[p]
		for _, name := range timed {
			if slices.Contains(credited, name) {
				continue
			}
			key := p + " " + name
			raw[key] = weight{in.Timings.Go.Unit[key], true}
			out[key] = unit{
				items: []TestItem{{Package: p, Name: name, Sources: c.whole[p]}},
				refs:  []UnitTest{{TestRef: TestRef{Package: p, Name: name}}},
			}
		}
		except := slices.Compact(slices.Sorted(slices.Values(append(slices.Clone(timed), credited...))))
		if len(credited) == 0 || in.untimedLeft(p, except) {
			raw[p+" "] = weight{}
			catchAll[p+" "] = true
			out[p+" "] = unit{
				items: []TestItem{{Package: p, Except: except, Sources: c.whole[p]}},
				refs:  []UnitTest{{TestRef: TestRef{Package: p}, Except: except}},
			}
		}
		packages[p] = false
	}
	var rest []string
	for _, p := range names {
		if packages[p] {
			rest = append(rest, p)
		}
	}
	known := raw
	for _, p := range rest {
		known[p] = packageWeight(p, c, in.Timings)
	}
	resolved := resolve(known)
	for k, u := range out {
		u.weight = resolved[k]
		for i := range u.items {
			u.items[i].Weight = u.weight
		}
		out[k] = u
	}
	for _, p := range rest {
		var u unit
		u.weight = resolved[p]
		if sources, whole := c.whole[p]; whole {
			u.items = []TestItem{{Package: p, Except: c.except[p], Sources: unionSources(sources, c.testSources(p)), Weight: u.weight}}
			u.refs = []UnitTest{{TestRef: TestRef{Package: p}, Except: c.except[p]}}
		} else {
			tests := c.testsOf(p)
			for _, t := range tests {
				w := in.Timings.Go.Unit[t.Package+" "+t.Name]
				if _, ok := in.Timings.Go.Unit[t.Package+" "+t.Name]; !ok {
					w = u.weight / float64(len(tests))
				}
				u.items = append(u.items, TestItem{Package: p, Name: t.Name, Sources: c.tests[t], Weight: w})
				u.refs = append(u.refs, UnitTest{TestRef: t})
			}
		}
		out[p] = u
	}
	return out
}

// timedTests are the package's top-level tests that the timings hold a time
// for, sorted.
func (in PlanInput) timedTests(pkg string) (timed []string) {
	for _, p := range in.Packages {
		if p.Name != pkg {
			continue
		}
		for _, name := range p.Tests {
			if _, ok := in.Timings.Go.Unit[pkg+" "+name]; ok {
				timed = append(timed, name)
			}
		}
	}
	slices.Sort(timed)
	return timed
}

// untimedLeft is whether the package has a test, example or fuzz function
// that is none of except.
func (in PlanInput) untimedLeft(pkg string, except []string) bool {
	for _, p := range in.Packages {
		if p.Name == pkg {
			for _, name := range append(slices.Clone(p.Tests), p.Others...) {
				if !slices.Contains(except, name) {
					return true
				}
			}
		}
	}
	return false
}

func (c *collector) testsOf(pkg string) []TestRef {
	var refs []TestRef
	for t := range c.tests {
		if t.Package == pkg {
			refs = append(refs, t)
		}
	}
	slices.SortFunc(refs, func(a, b TestRef) int { return strings.Compare(a.Name, b.Name) })
	return refs
}

func (c *collector) testSources(pkg string) []string {
	var sources []string
	for _, t := range c.testsOf(pkg) {
		sources = unionSources(sources, c.tests[t])
	}
	return sources
}

func unionSources(a, b []string) []string {
	out := append([]string{}, a...)
	for _, s := range b {
		out = add(out, s)
	}
	return out
}

func maps2keys[V any](m map[string]V) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// weight is a test's time, known or not.
type weight struct {
	seconds float64
	known   bool
}

func scenarioWeights(ids []string, t Timings) map[string]float64 {
	raw := map[string]weight{}
	for _, id := range ids {
		s, ok := t.Go.Scenarios[id]
		raw[id] = weight{s, ok}
	}
	return resolve(raw)
}

// packageWeight is the time of a package whole, or of the tests the plan
// names in it, known when the timings hold every one.
func packageWeight(p string, c *collector, t Timings) weight {
	if _, whole := c.whole[p]; whole {
		s, ok := t.Go.Packages[p]
		return weight{s, ok}
	}
	var sum float64
	known := true
	for _, ref := range c.testsOf(p) {
		s, ok := t.Go.Unit[ref.Package+" "+ref.Name]
		sum += s
		known = known && ok
	}
	return weight{sum, known}
}

// preload is the time of the scenarios that run first, in the first job.
func preload(ids []string, t Timings) float64 {
	var sum float64
	for _, w := range scenarioWeights(ids, t) {
		sum += w
	}
	return sum
}

// resolve gives each unknown weight the median of the known ones, and every
// test 1 when none is known, so the shards balance by count.
func resolve(raw map[string]weight) map[string]float64 {
	var known []float64
	for _, w := range raw {
		if w.known {
			known = append(known, w.seconds)
		}
	}
	median := 1.0
	if len(known) > 0 {
		sort.Float64s(known)
		median = known[len(known)/2]
		if len(known)%2 == 0 {
			median = (known[len(known)/2-1] + known[len(known)/2]) / 2
		}
	}
	out := map[string]float64{}
	for k, w := range raw {
		out[k] = median
		if w.known {
			out[k] = w.seconds
		}
	}
	return out
}

// balance splits items into n groups, longest first onto the lightest group,
// the lowest numbered when they tie.
func balance(items []string, weights map[string]float64, n int, first float64) [][]string {
	order := slices.Clone(items)
	slices.SortStableFunc(order, func(a, b string) int {
		switch {
		case weights[a] > weights[b]:
			return -1
		case weights[a] < weights[b]:
			return 1
		}
		return strings.Compare(a, b)
	})
	groups := make([][]string, n)
	loads := make([]float64, n)
	loads[0] = first
	for _, item := range order {
		lightest := 0
		for i := range loads {
			if loads[i] < loads[lightest] {
				lightest = i
			}
		}
		groups[lightest] = append(groups[lightest], item)
		loads[lightest] += weights[item]
	}
	return groups
}
