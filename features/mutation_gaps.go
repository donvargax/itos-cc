package features

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/cucumber/godog"
)

// mutationGapsFeature declares mutation_gaps.feature's steps, which
// tools/bin/assemble lists in steps_gen.go.
var mutationGapsFeature = featureFile{Name: "mutation_gaps.feature", Steps: mutationGapsSteps}

// gapsState is one scenario's: the module the Given wrote, as the checkout
// held it before the run, to say it was left alone.
type gapsState struct {
	w      *world
	files  map[string]string
	before []string
}

// gapsVerdicts are the verdicts the summary line counts, in its order.
var gapsVerdicts = []string{"killed", "survived", "extra-work", "blocked", "crashed", "indeterminate", "timeout", "uncovered"}

// gapLine is a gap line of the text report: its site, its verdict, the
// change, the function, the owners and, but for a kill, the next step.
var gapLine = regexp.MustCompile("^(\\S+:\\d+:\\d+) (\\S+) `[^`]*` → `[^`]*` in \\S+; owners: ([^;]*)(?:; next: (.+))?$")

func mutationGapsSteps(sc *godog.ScenarioContext, w *world) {
	g := &gapsState{w: w}
	sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
		*g = gapsState{w: w}
		return ctx, nil
	})
	sc.Step(`^the Go module "gapfix", committed, whose generic functions are owned by a godog scenario and by unit tests, one of them flaky$`, func() error {
		return g.module(false)
	})
	sc.Step(`^the Go module "gapfix", committed, whose TestMax fails with no mutant$`, func() error {
		return g.module(true)
	})
	sc.Step(`^the gaps are:$`, g.gapsAre)
	sc.Step(`^each gap but killed says what to do next$`, g.sayNext)
	sc.Step(`^the summary counts each verdict$`, g.summaryCounts)
	sc.Step(`^the checkout is untouched$`, g.untouched)
	sc.Step(`^each mutant has its verdict, file, line, column, original, replacement, function, owning_tests, work_baseline, work_mutant and next_step$`, g.jsonRecords)
	sc.Step(`^every mutant of max\.go is blocked by TestMax$`, g.maxBlocked)
}

// module writes gapfix and commits it. Its go.mod and go.sum are itos-cc's
// own, whose godog and everything under it the module cache holds. With
// brokenMax TestMax fails whatever Max does.
func (g *gapsState) module(brokenMax bool) error {
	root, err := gapsRepository()
	if err != nil {
		return err
	}
	mod, err := os.ReadFile(filepath.Join(root, "go.mod")) //nolint:gosec // itos-cc's own go.mod, above the working directory
	if err != nil {
		return err
	}
	sum, err := os.ReadFile(filepath.Join(root, "go.sum")) //nolint:gosec // itos-cc's own go.sum
	if err != nil {
		return err
	}
	var kept []string
	for _, line := range strings.Split(string(mod), "\n") {
		if strings.HasPrefix(line, "module ") {
			line = "module example.com/gapfix"
		}
		if !strings.HasPrefix(line, "tool ") {
			kept = append(kept, line)
		}
	}
	maxTest := gapsMaxTest
	if brokenMax {
		maxTest = strings.Replace(maxTest, "\tif got := Max([]int{3, 1, 2}); got != 3 {", "\tif got := Max([]int{3, 1, 2}); got != 4 {", 1)
	}
	g.files = map[string]string{
		"go.mod": strings.Join(kept, "\n"), "go.sum": string(sum),
		"adult.go": gapsAdult, "max.go": gapsMax, "even.go": gapsEven, "unused.go": gapsUnused,
		"max_test.go": maxTest, "even_test.go": gapsEvenTest, ".gitignore": gapsIgnore,
		"features/features_test.go": gapsHarness, "features/gapfix.feature": gapsFeature,
		"tools/list/main.go": gapsLister, "itos-cc.yaml": gapsConfig,
	}
	for name, text := range g.files {
		if err := g.w.write(name, text); err != nil {
			return err
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"commit", "-qm", "gapfix"}} {
		if err := g.w.git(args...); err != nil {
			return err
		}
	}
	g.before, err = g.inventory()
	return err
}

// gapsRepository is the folder above the working directory that holds
// itos-cc's go.mod.
func gapsRepository() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no go.mod above the working directory")
		}
		dir = parent
	}
}

// inventory is the checkout's files but git's own and .metrics/, where TestEven
// keeps its counter and where itos-cc may keep what it measures.
func (g *gapsState) inventory() ([]string, error) {
	all, err := g.w.d.Files(context.Background(), g.w.dir)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(name string) bool {
		return strings.HasPrefix(name, ".git/") || strings.HasPrefix(name, ".metrics/")
	}), nil
}

// gaps are the gap lines of the last run's text report, by site.
func (g *gapsState) gaps() (map[string][]string, error) {
	out := map[string][]string{}
	for _, line := range strings.Split(g.w.stdout, "\n") {
		if line == "" || strings.HasPrefix(line, "gaps: ") {
			continue
		}
		m := gapLine.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("%q is no gap line\n%s", line, g.w.report())
		}
		out[m[1]] = m[2:]
	}
	return out, nil
}

// gapsAre checks each row's site has the verdict, and owners the row names,
// and that the report names no other site.
func (g *gapsState) gapsAre(table *godog.Table) error {
	found, err := g.gaps()
	if err != nil {
		return err
	}
	if len(found) != len(table.Rows)-1 {
		return fmt.Errorf("the report has %d gap lines, the table %d\n%s", len(found), len(table.Rows)-1, g.w.report())
	}
	for _, row := range table.Rows[1:] {
		site, verdict, owners := row.Cells[0].Value, row.Cells[1].Value, row.Cells[2].Value
		got, ok := found[site]
		if !ok {
			return fmt.Errorf("the report has no line for %s\n%s", site, g.w.report())
		}
		if got[0] != verdict {
			return fmt.Errorf("%s is %s, not %s\n%s", site, got[0], verdict, g.w.report())
		}
		if strings.TrimSpace(got[1]) != owners {
			return fmt.Errorf("%s is owned by %q, not %q\n%s", site, strings.TrimSpace(got[1]), owners, g.w.report())
		}
	}
	return nil
}

// sayNext checks every gap line but a kill ends with a next step, and a kill
// with none.
func (g *gapsState) sayNext() error {
	found, err := g.gaps()
	if err != nil {
		return err
	}
	for site, got := range found {
		next := strings.TrimSpace(got[2])
		if got[0] == "killed" && next != "" || got[0] != "killed" && len(strings.Fields(next)) < 4 {
			return fmt.Errorf("%s is %s with next step %q\n%s", site, got[0], next, g.w.report())
		}
	}
	return nil
}

// summaryCounts checks the last line counts each verdict as the lines have it.
func (g *gapsState) summaryCounts() error {
	found, err := g.gaps()
	if err != nil {
		return err
	}
	var parts []string
	for _, verdict := range gapsVerdicts {
		n := 0
		for _, got := range found {
			if got[0] == verdict {
				n++
			}
		}
		parts = append(parts, fmt.Sprintf("%d %s", n, verdict))
	}
	want := "gaps: " + strings.Join(parts, ", ")
	lines := strings.Split(strings.TrimRight(g.w.stdout, "\n"), "\n")
	if got := lines[len(lines)-1]; got != want {
		return fmt.Errorf("the last line is %q, not %q\n%s", got, want, g.w.report())
	}
	return nil
}

// untouched checks git sees no change, no file came or went, and each file
// is as the Given wrote it.
func (g *gapsState) untouched() error {
	if err := g.w.git("diff", "--quiet", "HEAD"); err != nil {
		return fmt.Errorf("git sees a change in the checkout: %v", err)
	}
	after, err := g.inventory()
	if err != nil {
		return err
	}
	if !slices.Equal(g.before, after) {
		return fmt.Errorf("the checkout held %v, and holds %v", g.before, after)
	}
	for name, text := range g.files {
		now, err := g.w.readIn(g.w.dir, name)
		if err != nil {
			return err
		}
		if !bytes.Equal(now, []byte(text)) {
			return fmt.Errorf("%s changed", name)
		}
	}
	return nil
}

// jsonRecords checks each mutant of the object has every key, and the
// owners as a list.
func (g *gapsState) jsonRecords() error {
	var object struct {
		Mutants []map[string]any `json:"mutants"`
	}
	if err := json.Unmarshal([]byte(g.w.stdout), &object); err != nil {
		return fmt.Errorf("standard output is no JSON object: %v\n%s", err, g.w.report())
	}
	if len(object.Mutants) == 0 {
		return fmt.Errorf("the object lists no mutants\n%s", g.w.report())
	}
	for _, m := range object.Mutants {
		for _, key := range []string{"verdict", "file", "line", "column", "original", "replacement", "function", "owning_tests", "work_baseline", "work_mutant", "next_step"} {
			if _, ok := m[key]; !ok {
				return fmt.Errorf("a mutant lacks %q: %v\n%s", key, m, g.w.report())
			}
		}
		if _, ok := m["owning_tests"].([]any); !ok {
			return fmt.Errorf("owning_tests is no list: %v", m)
		}
	}
	return nil
}

// maxBlocked checks the report has a blocked line for each of max.go's four
// sites, owned by TestMax, whose next step names it.
func (g *gapsState) maxBlocked() error {
	found, err := g.gaps()
	if err != nil {
		return err
	}
	sites := []string{"max.go:5:13", "max.go:6:11", "max.go:6:16", "max.go:7:12"}
	if len(found) != len(sites) {
		return fmt.Errorf("the report has %d gap lines, not %d\n%s", len(found), len(sites), g.w.report())
	}
	for _, site := range sites {
		got, ok := found[site]
		if !ok || got[0] != "blocked" || strings.TrimSpace(got[1]) != "TestMax" || !strings.Contains(got[2], "TestMax") {
			return fmt.Errorf("%s is %v, not blocked by TestMax\n%s", site, got, g.w.report())
		}
	}
	return nil
}
