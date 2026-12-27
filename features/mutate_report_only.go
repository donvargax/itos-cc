package features

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/cucumber/godog"
)

func (q *strictMutation) reportOnlySteps(sc *godog.ScenarioContext) {
	w := q.m.w
	sc.Step(`^a project with two distinct mutants that survive their tests$`, func() error {
		return q.reportOnlyProject(true)
	})
	sc.Step(`^a committed project with one selectable mutant that survives its tests$`, func() error {
		return q.reportOnlyCounted(false)
	})
	sc.Step(`^a committed change adding an executable line the tests do not reach$`, func() error {
		return q.reportOnlyChanged()
	})
	sc.Step(`^a committed change with one selectable mutant that survives on a covered line$`, q.reportOnlyCoveredChange)
	sc.Step(`^a commit adds itos-cc\.yaml holding '([^']*)'$`, func(text string) error {
		if err := w.write("itos-cc.yaml", text+"\n"); err != nil {
			return err
		}
		return q.s.commit("declare checks")
	})
	sc.Step(`^the failed JSON report names the uncovered file and line$`, q.reportOnlyUncoveredFailed)
	sc.Step(`^the warning JSON report names the uncovered file and line$`, q.reportOnlyUncoveredWarned)
	sc.Step(`^a project whose original tests fail before mutation$`, q.reportOnlyBaseline)
	sc.Step(`^a committed project whose configured test list command fails$`, func() error {
		return q.reportOnlyCounted(true)
	})
	sc.Step(`^I run mutation run with (--.*) on that (?:project|change)$`, func(flags string) error {
		return q.run("mutation run --workers 1 " + flags + " " + q.file)
	})
	sc.Step(`^the report names each surviving site on a separate line$`, func() error {
		return reportSurvivorLines(w.stdout, "main.go line 3 column", "main.go line 4 column")
	})
	sc.Step(`^stdout is the usual mutation JSON report identifying the survivor$`, func() error {
		a, err := w.json()
		if err != nil {
			return err
		}
		selected := objectList(a, "selected")
		if len(selected) != 1 || selected[0]["outcome"] != "survived" || selected[0]["file"] != q.file || selected[0]["function"] != "example.com/strict#Compare" || selected[0]["original"] != ">" || selected[0]["replacement"] != ">=" {
			return fmt.Errorf("missing counted survivor: %s", w.report())
		}
		findings := q.findings(a, "mutation.survived", "")
		if len(findings) != 1 || findings[0]["identity"] != selected[0]["identity"] || selected[0]["identity"] == "" || selected[0]["identity"] == nil {
			return fmt.Errorf("missing counted survivor identity: %s", w.report())
		}
		proof, _ := a["itos_proof"].(map[string]any)
		if a["ok"] != true || proof["survived"] != float64(1) || proof["judged"] != float64(1) {
			return fmt.Errorf("missing successful proof with its survivor count: %s", w.report())
		}
		return nil
	})
	sc.Step(`^a separate survivor line identifies that site without mixing text into stdout$`, func() error {
		a, err := w.json()
		if err != nil {
			return err
		}
		identity := fmt.Sprint(objectList(a, "selected")[0]["identity"])
		if err := reportSurvivorLines(w.stderr, identity); err != nil {
			return err
		}
		code, out, log, err := w.capture(w.dir, w.env(), "mutation", "run", "--report-only", "--count", "1", "--workers", "1", q.file)
		if err != nil {
			return err
		}
		if code != 0 || strings.Contains(log, identity) {
			return fmt.Errorf("plain counted run exit %d, stdout %q, stderr %q", code, out, log)
		}
		return reportSurvivorLines(out, identity)
	})
	sc.Step(`^the JSON report identifies the uncovered line$`, q.reportOnlyUncoveredVisible)
	sc.Step(`^the JSON report identifies the baseline failure and the command exits non-zero$`, func() error {
		if err := q.reportOnlyFailure("mutation.baseline-failed"); err != nil {
			return err
		}
		if err := q.reportOnlyPassingPackage(); err != nil {
			return err
		}
		a, log, code, err := q.capture("mutation run --report-only --workers 1 --json " + q.file + " passing/compare.go")
		if err != nil {
			return err
		}
		if code != 1 || a["ok"] != false || a["itos_proof"] != nil || len(q.findings(a, "mutation.survived", "")) != 1 || len(q.findings(a, "mutation.baseline-failed", "")) != 1 {
			return fmt.Errorf("want both a survivor and a baseline failure, exit %d: %v\n%s", code, a, log)
		}
		return reportSurvivorLines(log, "passing/compare.go line 3 column")
	})
	sc.Step(`^the JSON report identifies the failed preparation and the command exits non-zero$`, func() error {
		return q.reportOnlyFailure("count.preparation-failed")
	})
}

func reportSurvivorLines(output string, sites ...string) error {
	var lines []string
	for line := range strings.SplitSeq(output, "\n") {
		if strings.Contains(strings.ToLower(line), "survived") && strings.Contains(line, ">=") {
			lines = append(lines, line)
		}
	}
	if len(lines) != len(sites) {
		return fmt.Errorf("want %d separate survivor lines, got %v in %q", len(sites), lines, output)
	}
	for _, site := range sites {
		matches := 0
		for _, line := range lines {
			if strings.Contains(line, site) {
				matches++
			}
		}
		if matches != 1 {
			return fmt.Errorf("want one survivor line for %s, got %v", site, lines)
		}
	}
	return nil
}

func (q *strictMutation) reportOnlyFailure(rule string) error {
	w := q.m.w
	a, err := w.json()
	if err != nil {
		return err
	}
	for _, problem := range checkProblems(a) {
		if problem["rule"] == rule && w.exit != 0 && a["ok"] == false {
			return nil
		}
	}
	return fmt.Errorf("want a failed run with %s: %s", rule, w.report())
}

func (q *strictMutation) reportOnlyProject(two bool) error {
	source := countedListedSubject
	test := "package main\nimport \"testing\"\nfunc TestValues(t *testing.T) { if !Compare(6) { t.Fatal(\"Compare\") } }\n"
	profile := strings.ReplaceAll(countedOneProfile, "example.com/ownership", "example.com/strict")
	tests := Tests{Language: "go", Command: "go test -count=1 -failfast ./.", Surviving: []Site{{File: q.file, Line: 3, Original: ">", Replacement: ">="}}}
	if two {
		source += "func Other(n int) bool { return n > 9 }\n"
		test = strings.Replace(test, "!Compare(6)", "!Compare(6) || !Other(10)", 1)
		profile += "example.com/strict/main.go:4.26,4.40 1 1\n"
		tests.Surviving = append(tests.Surviving, Site{File: q.file, Line: 4, Original: ">", Replacement: ">="})
	}
	if err := q.goProject(source, test, profile); err != nil {
		return err
	}
	return q.m.w.d.Tests(q.m.w.dir, tests)
}

func (q *strictMutation) reportOnlyBaseline() error {
	if err := q.changedProject("go"); err != nil {
		return err
	}
	// Coverage still measures Value, but an ordinary test run fails.
	if err := q.s.replace(q.testFile, "Value(false) != 1", "Value(false) != 1 || testing.CoverMode() == \"\""); err != nil {
		return err
	}
	w := q.m.w
	return w.d.Tests(w.dir, Tests{Language: "go", Command: "go test -count=1 -failfast ./.", Baseline: "Value baseline fails"})
}

func (q *strictMutation) reportOnlyPassingPackage() error {
	w := q.m.w
	if err := w.write("passing/compare.go", strings.Replace(countedListedSubject, "package main", "package passing", 1)); err != nil {
		return err
	}
	if err := w.write("passing/compare_test.go", "package passing\nimport \"testing\"\nfunc TestCompare(t *testing.T) { if !Compare(6) { t.Fatal(\"Compare\") } }\n"); err != nil {
		return err
	}
	if err := w.d.Coverage(w.dir, Coverage{Language: "go", Report: "mode: set\nexample.com/lines/value.go:5.2,6.10 2 1\nexample.com/lines/value.go:7.3,8.1 1 0\nexample.com/lines/value.go:9.2,9.10 1 1\nexample.com/lines/passing/compare.go:3.28,3.42 1 1\n"}); err != nil {
		return err
	}
	return w.d.Tests(w.dir, Tests{Language: "go", Command: "go test -count=1 -failfast ./passing", Surviving: []Site{{File: "passing/compare.go", Line: 3, Original: ">", Replacement: ">="}}})
}

func (q *strictMutation) reportOnlyCounted(listFails bool) error {
	w := q.m.w
	if err := w.d.Counted(); err != nil {
		return err
	}
	if err := q.reportOnlyProject(false); err != nil {
		return err
	}
	if listFails {
		if err := w.write("itos-cc.yaml", countedListedConfig); err != nil {
			return err
		}
		if err := w.write("testdata/list.go", "package main\nimport \"os\"\nfunc main() { os.Exit(1) }\n"); err != nil {
			return err
		}
		tests := Tests{Language: "go", Command: "go test -count=1 ./e2e -args -tests={pattern}", Listed: &ListedTests{ListFails: true}}
		if err := w.d.Tests(w.dir, tests); err != nil {
			return err
		}
	}
	if err := w.git("init", "-q", "-b", "main"); err != nil {
		return err
	}
	return q.s.commit("report-only fixture")
}

// reportOnlyCoveredChange commits a change, after "base", to the one line of
// Compare, whose test covers it and lets its mutant survive.
func (q *strictMutation) reportOnlyCoveredChange() error {
	if err := q.m.w.d.Counted(); err != nil {
		return err
	}
	if err := q.reportOnlyProject(false); err != nil {
		return err
	}
	w := q.m.w
	if err := q.s.replace(q.file, "n > 5", "n > 100"); err != nil {
		return err
	}
	if err := w.git("init", "-q", "-b", "main"); err != nil {
		return err
	}
	if err := q.s.commit("base"); err != nil {
		return err
	}
	if err := w.git("tag", "base"); err != nil {
		return err
	}
	if err := q.s.replace(q.file, "n > 100", "n > 5"); err != nil {
		return err
	}
	return q.s.commit("change the covered line")
}

// reportOnlyUncoveredVisible is a report with no coverage check asked for: it
// passes and lists the changed line's mutant as uncovered. The strict
// controls ask for the check on the same change.
func (q *strictMutation) reportOnlyUncoveredVisible() error {
	w := q.m.w
	a, err := w.json()
	if err != nil {
		return err
	}
	listed := false
	for _, file := range objectList(a, "files") {
		for _, m := range objectList(file, "mutants") {
			listed = listed || (file["file"] == q.file && m["line"] == float64(q.changed.addedLine) && m["outcome"] == "uncovered")
		}
	}
	if a["ok"] != true || len(strictChangedFacts(a)) != 0 || !listed {
		return fmt.Errorf("want a passing report listing %s:%d as uncovered: %s", q.file, q.changed.addedLine, w.report())
	}
	controls := []string{""}
	if err := w.d.Counted(); err == nil {
		controls = append(controls, "--count 1 --seed 4813e48")
	} else if !errors.Is(err, godog.ErrSkip) {
		return err
	}
	for _, control := range controls {
		a, log, code, err := q.capture("mutation run --workers 1 --since base --fail-uncovered=lines --json " + control + " " + q.file)
		if err != nil {
			return err
		}
		if code != 1 || a["ok"] != false || !q.onAddedLine(a) {
			return fmt.Errorf("changed-line control %q exit %d: %v\n%s", control, code, a, log)
		}
	}
	return nil
}

// reportOnlyUncoveredFailed is a report that fails on the added line no test
// reaches, and on nothing else of coverage.
func (q *strictMutation) reportOnlyUncoveredFailed() error {
	w := q.m.w
	a, err := w.json()
	if err != nil {
		return err
	}
	if a["ok"] != false || !q.onAddedLine(a) {
		return fmt.Errorf("want a failed report naming %s:%d: %s", q.file, q.changed.addedLine, w.report())
	}
	return nil
}

// reportOnlyUncoveredWarned is a report that passes and still names the
// added line no test reaches, and nothing else of coverage.
func (q *strictMutation) reportOnlyUncoveredWarned() error {
	w := q.m.w
	a, err := w.json()
	if err != nil {
		return err
	}
	if a["ok"] != true || !q.onAddedLine(a) {
		return fmt.Errorf("want a passing report naming %s:%d: %s", q.file, q.changed.addedLine, w.report())
	}
	return nil
}

// onAddedLine is whether the coverage findings of a name the added line as an
// uncovered statement, and name no other line. A counted run's draw decides
// whether its uncovered mutant is among them.
func (q *strictMutation) onAddedLine(a map[string]any) bool {
	at := fmt.Sprintf(" %s:%d", q.file, q.changed.addedLine)
	facts := strictChangedFacts(a)
	other := slices.ContainsFunc(facts, func(f string) bool { return !strings.HasSuffix(f, at) })
	return slices.Contains(facts, "mutation.uncovered-statement"+at) && !other
}

func (q *strictMutation) reportOnlyChanged() error {
	if err := q.changedProject("go"); err != nil {
		return err
	}
	if err := q.changedCommit(); err != nil {
		return err
	}
	e := q.changed
	// The added line holds a mutant, so a run with no coverage check names it.
	if err := q.s.replace(q.file, e.added[0], strings.Replace(e.added[1], "n = 5", "n = 1", 1)); err != nil {
		return err
	}
	if err := q.s.commit("add uncovered changed line"); err != nil {
		return err
	}
	return q.changedDeclarations(true)
}
