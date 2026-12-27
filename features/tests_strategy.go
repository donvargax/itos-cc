// The steps of tests_strategy.feature: the tests strategy report, judged from
// what itos-cc prints. The Givens write a module (tests_strategy_fixture.go)
// and declare what its tools measure, for the driver that runs none.
package features

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/cucumber/godog"
)

// testsStrategyFeature declares tests_strategy.feature's steps, which
// tools/bin/assemble lists in steps_gen.go.
var testsStrategyFeature = featureFile{Name: "tests_strategy.feature", Steps: testsStrategySteps}

// strategyReport is what the steps read of the report's JSON.
type strategyReport struct {
	Scenarios *struct {
		Both          int `json:"both"`
		BinaryOnly    int `json:"binary_only"`
		InProcessOnly int `json:"in_process_only"`
		Neither       int `json:"neither"`
		OneWay        []struct {
			ID   string `json:"id"`
			Runs string `json:"runs"`
		} `json:"one_way"`
		Drivers []struct {
			Kind     string `json:"kind"`
			Observed *struct {
				Passed int `json:"passed"`
				Failed int `json:"failed"`
			} `json:"observed"`
		} `json:"drivers"`
	} `json:"scenarios"`
	Domain []struct {
		Package    string `json:"package"`
		Properties string `json:"properties"`
	} `json:"domain"`
	Ports []struct {
		Port     string `json:"port"`
		Contract string `json:"contract"`
	} `json:"ports"`
	Examples []struct {
		Test string `json:"test"`
	} `json:"examples"`
	Tests    map[string]int `json:"tests"`
	Coverage *struct {
		Sample         bool              `json:"sample"`
		Selectors      map[string]string `json:"selectors"`
		ScenarioStatus string            `json:"scenario_status"`
		CombinedStatus string            `json:"combined_status"`
		Packages       []strategyFigure  `json:"packages"`
		Total          strategyFigure    `json:"total"`
	} `json:"coverage"`
	ExampleOnly *struct {
		Status   string `json:"status"`
		Packages []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
			Files  []struct {
				File  string `json:"file"`
				Lines []int  `json:"lines"`
			} `json:"files"`
		} `json:"packages"`
	} `json:"example_only"`
}

type strategyFigure struct {
	Name            string `json:"name"`
	Statements      int    `json:"statements"`
	ScenarioCovered *int   `json:"scenario_covered"`
	CombinedCovered *int   `json:"combined_covered"`
}

func strategyOf(w *world) (strategyReport, error) {
	var out strategyReport
	object, report, err := w.lastObject()
	if err != nil {
		return out, err
	}
	text, err := json.Marshal(object)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(text, &out); err != nil {
		return out, fmt.Errorf("the report does not decode: %w\n%s", err, report)
	}
	if out.Scenarios == nil || out.Coverage == nil {
		return out, fmt.Errorf("no scenarios or coverage in the report\n%s", report)
	}
	return out, nil
}

func strategyPairs(w *world, table *godog.Table, got map[string]string) error {
	want := map[string]string{}
	for _, row := range table.Rows {
		want[row.Cells[0].Value] = row.Cells[1].Value
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		return fmt.Errorf("the report gives %v, not %v\n%s", got, want, w.report())
	}
	return nil
}

func (r strategyReport) figure(name string) (strategyFigure, error) {
	for _, p := range r.Coverage.Packages {
		if p.Name == name {
			return p, nil
		}
	}
	return strategyFigure{}, fmt.Errorf("no package %s in the coverage", name)
}

func strategyShown(n *int) string {
	if n == nil {
		return "none"
	}
	return fmt.Sprint(*n)
}

// onlyOf is each file and line only example tests cover in the package name,
// and its comparison's status.
func (r strategyReport) onlyOf(name string) (map[string]string, string, error) {
	if r.ExampleOnly == nil {
		return nil, "", errors.New("no example_only in the report")
	}
	for _, p := range r.ExampleOnly.Packages {
		if p.Name == name {
			files := map[string]string{}
			for _, f := range p.Files {
				files[f.File] = strings.Trim(fmt.Sprint(f.Lines), "[]")
			}
			return files, p.Status, nil
		}
	}
	return nil, "", fmt.Errorf("no package %s in example_only", name)
}

func testsStrategySteps(sc *godog.ScenarioContext, w *world) {
	read := func(check func(strategyReport) error) error {
		r, err := strategyOf(w)
		if err != nil {
			return err
		}
		if err := check(r); err != nil {
			return fmt.Errorf("%w\n%s", err, w.report())
		}
		return nil
	}
	sc.Step(`^the Go module "shop", tested in every way the strategy names$`, func() error { return strategyShop(w) })
	sc.Step(`^the Go module "bare", with a unit test and no feature files$`, func() error { return strategyBare(w) })
	sc.Step(`^the Go module "unbuildable", which does not compile$`, func() error { return strategyUnbuildable(w) })
	sc.Step(`^its binary driver fails before running any scenario$`, func() error { return strategyBroken(w) })
	sc.Step(`^the report has scenarios, domain packages, ports, examples without a reason and coverage$`, func() error {
		return read(func(r strategyReport) error {
			if r.Scenarios.Both == 0 || len(r.Domain) == 0 || len(r.Ports) == 0 || len(r.Examples) == 0 || len(r.Coverage.Packages) == 0 {
				return fmt.Errorf("a point is empty: %+v", r)
			}
			return nil
		})
	})
	sc.Step(`^(\d+) rows run both ways, (\d+) run only against the binary, (\d+) runs only in process and none runs nowhere$`, func(both, binary, inProcess int) error {
		return read(func(r strategyReport) error {
			s := r.Scenarios
			if s.Both != both || s.BinaryOnly != binary || s.InProcessOnly != inProcess || s.Neither != 0 {
				return fmt.Errorf("rows: both %d, binary %d, in process %d, neither %d", s.Both, s.BinaryOnly, s.InProcessOnly, s.Neither)
			}
			return nil
		})
	})
	sc.Step(`^the one-way rows are "([^"]*)", "([^"]*)", "([^"]*)" and "([^"]*)"$`, func(a, b, c, d string) error {
		return read(func(r strategyReport) error {
			var got []string
			for _, row := range r.Scenarios.OneWay {
				got = append(got, strings.TrimPrefix(row.ID, "@")+" "+row.Runs)
			}
			slices.Sort(got)
			if want := []string{a, b, c, d}; !slices.Equal(got, want) {
				return fmt.Errorf("one-way rows %q, not %q", got, want)
			}
			return nil
		})
	})
	sc.Step(`^the domain packages' properties are:$`, func(table *godog.Table) error {
		return read(func(r strategyReport) error {
			got := map[string]string{}
			for _, d := range r.Domain {
				got[d.Package] = d.Properties
			}
			return strategyPairs(w, table, got)
		})
	})
	sc.Step(`^the ports' contract runs are:$`, func(table *godog.Table) error {
		return read(func(r strategyReport) error {
			got := map[string]string{}
			for _, p := range r.Ports {
				got[p.Port] = p.Contract
			}
			return strategyPairs(w, table, got)
		})
	})
	sc.Step(`^the examples without a reason are "([^"]*)" alone$`, func(name string) error {
		return read(func(r strategyReport) error {
			if len(r.Examples) != 1 || r.Examples[0].Test != name {
				return fmt.Errorf("examples %+v", r.Examples)
			}
			return nil
		})
	})
	sc.Step(`^the tests are counted as (\d+) properties, (\d+) stateful, (\d+) regression, (\d+) contract runs, (\d+) drivers and (\d+) examples$`, func(property, stateful, regression, contract, driver, example int) error {
		return read(func(r strategyReport) error {
			want := map[string]int{"property": property, "stateful": stateful, "regression": regression, "contract": contract, "driver": driver, "example": example, "architecture": 0}
			if fmt.Sprint(r.Tests) != fmt.Sprint(want) {
				return fmt.Errorf("tests %v, not %v", r.Tests, want)
			}
			return nil
		})
	})
	sc.Step(`^"([^"]*)" is covered (\d+) of (\d+) by scenarios and (\d+) of (\d+) with every test$`, func(name string, scenario, total, combined, again int) error {
		return read(func(r strategyReport) error {
			p, err := r.figure(name)
			if err != nil {
				return err
			}
			if p.Statements != total || total != again || strategyShown(p.ScenarioCovered) != fmt.Sprint(scenario) || strategyShown(p.CombinedCovered) != fmt.Sprint(combined) {
				return fmt.Errorf("%s: %s and %s of %d", name, strategyShown(p.ScenarioCovered), strategyShown(p.CombinedCovered), p.Statements)
			}
			return nil
		})
	})
	sc.Step(`^the total is the sum of the packages$`, func() error {
		return read(func(r strategyReport) error {
			var statements, scenario, combined int
			for _, p := range r.Coverage.Packages {
				if p.ScenarioCovered == nil || p.CombinedCovered == nil {
					return fmt.Errorf("%s has a figure missing", p.Name)
				}
				statements, scenario, combined = statements+p.Statements, scenario+*p.ScenarioCovered, combined+*p.CombinedCovered
			}
			total := r.Coverage.Total
			if total.Statements != statements || strategyShown(total.ScenarioCovered) != fmt.Sprint(scenario) || strategyShown(total.CombinedCovered) != fmt.Sprint(combined) {
				return fmt.Errorf("total %d, %s, %s is not %d, %d, %d", total.Statements, strategyShown(total.ScenarioCovered), strategyShown(total.CombinedCovered), statements, scenario, combined)
			}
			return nil
		})
	})
	sc.Step(`^the coverage is "([^"]*)" for scenarios and "([^"]*)" for every test$`, func(scenario, combined string) error {
		return read(func(r strategyReport) error {
			if r.Coverage.ScenarioStatus != scenario || r.Coverage.CombinedStatus != combined {
				return fmt.Errorf("coverage is %q and %q", r.Coverage.ScenarioStatus, r.Coverage.CombinedStatus)
			}
			return nil
		})
	})
	sc.Step(`^the coverage is a sample of scenarios "([^"]*)" and other tests "([^"]*)"$`, func(scenarios, unit string) error {
		return read(func(r strategyReport) error {
			c := r.Coverage
			if !c.Sample || c.Selectors["scenarios"] != scenarios || c.Selectors["unit_run"] != unit {
				return fmt.Errorf("sample %v, selectors %v", c.Sample, c.Selectors)
			}
			return nil
		})
	})
	sc.Step(`^"([^"]*)" has no scenario figure$`, func(name string) error {
		return read(func(r strategyReport) error {
			p, err := r.figure(name)
			if err != nil {
				return err
			}
			if p.ScenarioCovered != nil || r.Coverage.Total.ScenarioCovered != nil {
				return fmt.Errorf("%s: scenario covered %s, total %s", name, strategyShown(p.ScenarioCovered), strategyShown(r.Coverage.Total.ScenarioCovered))
			}
			return nil
		})
	})
	sc.Step(`^only example tests cover lines "([^"]*)" of "([^"]*)"$`, func(lines, file string) error {
		return read(func(r strategyReport) error {
			files, _, err := r.onlyOf(path.Dir(file))
			if err == nil && (len(files) != 1 || files[file] != lines) {
				err = fmt.Errorf("only example tests cover %v", files)
			}
			return err
		})
	})
	sc.Step(`^only example tests cover no line of "([^"]*)"$`, func(name string) error {
		return read(func(r strategyReport) error {
			files, _, err := r.onlyOf(name)
			if err == nil && len(files) != 0 {
				err = fmt.Errorf("only example tests cover %v", files)
			}
			return err
		})
	})
	sc.Step(`^the comparison of "([^"]*)" is "([^"]*)"$`, func(name, status string) error {
		return read(func(r strategyReport) error {
			_, got, err := r.onlyOf(name)
			if err == nil && got != status {
				err = fmt.Errorf("the comparison of %s is %q", name, got)
			}
			return err
		})
	})
	sc.Step(`^the comparison is "([^"]*)"$`, func(status string) error {
		return read(func(r strategyReport) error {
			if r.ExampleOnly == nil || r.ExampleOnly.Status != status {
				return fmt.Errorf("the comparison is %+v", r.ExampleOnly)
			}
			return nil
		})
	})
	sc.Step(`^the binary driver was seen to pass (\d+) and the in-process driver was not run$`, func(passed int) error {
		return read(func(r strategyReport) error {
			for _, d := range r.Scenarios.Drivers {
				switch {
				case d.Kind == "binary" && (d.Observed == nil || d.Observed.Passed != passed || d.Observed.Failed != 0):
					return fmt.Errorf("binary driver observed %+v", d.Observed)
				case d.Kind == "in-process" && d.Observed != nil:
					return fmt.Errorf("in-process driver observed %+v", d.Observed)
				}
			}
			if len(r.Scenarios.Drivers) != 2 {
				return fmt.Errorf("drivers %+v", r.Scenarios.Drivers)
			}
			return nil
		})
	})
}
