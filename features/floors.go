package features

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/cucumber/godog"
)

// floorsFeature declares floors.feature's steps, which tools/bin/assemble
// lists in steps_gen.go.
var floorsFeature = featureFile{Name: "floors.feature", Steps: floorsSteps}

func floorsSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the Go module "quotes": price has three statements, the quote binary runs two of them and its unit test runs one of those, and stock has two statements and no test$`, func() error {
		return floorsWrite(w, floorsQuotes)
	})
	sc.Step(`^the Go module "pooled": the pool binary runs all eight statements of package a and one of the two of package b, and unit tests run every statement of both$`, func() error {
		return floorsWrite(w, floorsPooled)
	})
	sc.Step(`^the Go module "mixed": package tested has two statements that only its unit test runs, and package reached has two that only the reach binary runs$`, func() error {
		return floorsWrite(w, floorsMixed)
	})
	sc.Step(`^the Go module "failing", whose unit test fails$`, func() error {
		return floorsWrite(w, floorsFailing)
	})
	sc.Step(`^the Go module "uncounted": its scenario test builds the binary with plain go build, so no counter is written$`, func() error {
		return floorsWrite(w, floorsUncounted)
	})
	sc.Step(`^each package has its name, statements, covered, percent, floor and status$`, func() error {
		var object map[string]any
		if err := floorsDecode(w, &object); err != nil {
			return err
		}
		packages, _ := object["packages"].([]any)
		if len(packages) == 0 {
			return fmt.Errorf("no packages: %v\n%s", object, w.report())
		}
		for _, raw := range packages {
			p, _ := raw.(map[string]any)
			for _, key := range []string{"name", "statements", "covered", "percent", "status"} {
				if p[key] == nil {
					return fmt.Errorf("package lacks %s: %v", key, p)
				}
			}
			if status, _ := p["status"].(string); status == "below" && p["floor"] == nil {
				return fmt.Errorf("a package below its floor names no floor: %v", p)
			}
		}
		return nil
	})
}

// floorsWrite writes a module's files into the scenario's folder, which a
// module an earlier step of the scenario wrote leaves empty first.
func floorsWrite(w *world, files map[string]string) error {
	left, err := os.ReadDir(w.dir)
	if err != nil {
		return err
	}
	for _, e := range left {
		if err := os.RemoveAll(filepath.Join(w.dir, e.Name())); err != nil {
			return err
		}
	}
	for name, text := range files {
		if err := w.write(name, text); err != nil {
			return err
		}
	}
	return nil
}

func floorsDecode(w *world, into *map[string]any) error {
	object, _, err := w.lastObject()
	if err != nil {
		return err
	}
	*into = object
	return nil
}
