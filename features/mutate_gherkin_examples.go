package features

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/cucumber/godog"
)

// The steps of the Rule "mutation run mutates the values of Gherkin Examples
// tables and runs the scenarios" (slice-94). The fixture is a feature file,
// features/cart.feature, whose outline has one Examples row, and a shell test
// that mutation.tests lists, which passes while the row's quantity, price and
// total are what the file says and never reads its note. The steps read the
// run's --json object, never its code.

const gherkinCartFeature = `Feature: Cart

  @ID-CART-01
  Scenario Outline: Total
    Given <qty> items at <price>
    Then the total is <total>

    Examples:
      | qty | price | total | note  |
      | 2   | 5     | 10    | first |
`

// gherkinCartCheck is the listed test: it passes only while the row's
// quantity, price and total hold, whatever its note says.
const gherkinCartCheck = "grep -q '^ *| 2 *| 5 *| 10 *|' features/cart.feature\n"

const gherkinCartConfig = `mutation:
  tests:
    list: printf "ID-CART-01\n"
    run: sh check.sh {pattern}
    ids_pattern: "{ids}"
    join:
      each: "{id}"
      sep: ","
`

// gherkinRow is the line of the fixture's one body row.
const gherkinRow = 10

func gherkinExamplesSteps(sc *godog.ScenarioContext, m *mutateState) {
	sc.Step(`^a project whose outline "ID-CART-01" has one Examples row, and whose listed test checks its quantity, price and total$`, func() error {
		return gherkinProject(m, true)
	})
	sc.Step(`^a project whose outline "ID-CART-01" has one Examples row, and no mutation\.tests$`, func() error {
		return gherkinProject(m, false)
	})
	sc.Step(`^I run mutation run on features/cart\.feature with "([^"]*)"$`, func(flags string) error {
		return m.w.runWith(m.w.env(), "mutation run "+flags+" features/cart.feature")
	})
	sc.Step(`^the mutants of the quantity, price and total cells are "([^"]*)", each in function "([^"]*)" with its cell's line and column$`, func(outcome, function string) error {
		mutants, err := gherkinMutants(m)
		if err != nil {
			return err
		}
		for _, want := range []struct{ cell, to string }{{"2", "3"}, {"5", "6"}, {"10", "11"}} {
			if err := gherkinWant(m, mutants, want.cell, want.to, outcome, function); err != nil {
				return err
			}
		}
		return nil
	})
	sc.Step(`^the mutant of the note cell "([^"]*)" is "([^"]*)", as "([^"]*)"$`, func(cell, outcome, to string) error {
		mutants, err := gherkinMutants(m)
		if err != nil {
			return err
		}
		return gherkinWant(m, mutants, cell, to, outcome, "ID-CART-01")
	})
	sc.Step(`^the problem is "mutation\.survived", at features/cart\.feature, the note cell's line and column$`, func() error {
		a, err := m.w.json()
		if err != nil {
			return err
		}
		column := strings.Index(gherkinLine(gherkinRow), "first") + 1
		for _, p := range checkProblems(a) {
			if p["rule"] == "mutation.survived" && filepath.ToSlash(fmt.Sprint(p["file"])) == "features/cart.feature" && p["line"] == float64(gherkinRow) && p["column"] == float64(column) {
				return nil
			}
		}
		return fmt.Errorf("no mutation.survived at features/cart.feature line %d column %d\n%s", gherkinRow, column, m.w.report())
	})
	sc.Step(`^the run judged one mutant for each of the row's four cells, and none on the header row$`, func() error {
		mutants, err := gherkinMutants(m)
		if err != nil {
			return err
		}
		if len(mutants) != 4 {
			return fmt.Errorf("want 4 mutants, got %d\n%s", len(mutants), m.w.report())
		}
		for _, mutant := range mutants {
			if mutant["line"] != float64(gherkinRow) {
				return fmt.Errorf("a mutant is not on line %d: %v\n%s", gherkinRow, mutant, m.w.report())
			}
		}
		return nil
	})
	sc.Step(`^the problem is "tests\.unconfigured", naming mutation\.tests$`, func() error {
		a, err := m.w.json()
		if err != nil {
			return err
		}
		for _, p := range checkProblems(a) {
			if p["rule"] == "tests.unconfigured" && strings.Contains(fmt.Sprint(p["message"]), "mutation.tests") {
				return nil
			}
		}
		return fmt.Errorf("no tests.unconfigured problem naming mutation.tests\n%s", m.w.report())
	})
}

// gherkinProject writes the cart feature, its listed test and, with tests,
// the itos-cc.yaml that lists it, and commits them.
func gherkinProject(m *mutateState, tests bool) error {
	w := m.w
	files := map[string]string{"features/cart.feature": gherkinCartFeature, "check.sh": gherkinCartCheck, "go.mod": "module example.com/cart\n\ngo 1.22\n"}
	if tests {
		files["itos-cc.yaml"] = gherkinCartConfig
	}
	for name, text := range files {
		if err := w.write(name, text); err != nil {
			return err
		}
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-qm", "cart"}} {
		if err := w.git(args...); err != nil {
			return err
		}
	}
	if !tests {
		return nil
	}
	// The test passes for the note's mutant alone: it reads no other cell.
	return w.d.Tests(w.dir, Tests{Language: "go", Command: "sh check.sh ID-CART-01",
		Surviving: []Site{{File: "features/cart.feature", Line: gherkinRow, Original: "first", Replacement: "firsu"}}})
}

func gherkinLine(n int) string {
	return strings.Split(gherkinCartFeature, "\n")[n-1]
}

// gherkinMutants are the mutants of features/cart.feature in the last run's
// --json object.
func gherkinMutants(m *mutateState) ([]map[string]any, error) {
	a, err := m.w.json()
	if err != nil {
		return nil, err
	}
	for _, f := range objectList(a, "files") {
		if filepath.ToSlash(fmt.Sprint(f["file"])) == "features/cart.feature" {
			return objectList(f, "mutants"), nil
		}
	}
	return nil, fmt.Errorf("the run judged no features/cart.feature\n%s", m.w.report())
}

// gherkinWant checks the mutant of the row's cell, from original to
// replacement: its outcome, function and place.
func gherkinWant(m *mutateState, mutants []map[string]any, original, replacement, outcome, function string) error {
	column := cellColumn(gherkinLine(gherkinRow), original)
	for _, mutant := range mutants {
		if mutant["original"] != original || mutant["line"] != float64(gherkinRow) {
			continue
		}
		if mutant["replacement"] != replacement || mutant["outcome"] != outcome || mutant["function"] != function || mutant["column"] != float64(column) {
			return fmt.Errorf("the mutant of %q is %v, want %q, %s, %s, column %d\n%s", original, mutant, replacement, outcome, function, column, m.w.report())
		}
		return nil
	}
	return fmt.Errorf("no mutant of the cell %q on line %d\n%s", original, gherkinRow, m.w.report())
}

// cellColumn is the column, from 1, of the cell of line whose text is cell.
func cellColumn(line, cell string) int {
	parts := strings.Split(line, "|")
	at := len(parts[0]) + 1
	for _, part := range parts[1:] {
		if strings.TrimSpace(part) == cell {
			return at + len(part) - len(strings.TrimLeft(part, " ")) + 1
		}
		at += len(part) + 1
	}
	return 0
}
