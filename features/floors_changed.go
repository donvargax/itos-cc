package features

import (
	"fmt"
	"strings"

	"github.com/cucumber/godog"
)

// floorsChangedFeature declares floors_changed.feature's steps, which
// tools/bin/assemble lists in steps_gen.go.
var floorsChangedFeature = featureFile{Name: "floors_changed.feature", Steps: floorsChangedSteps}

func floorsChangedSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the Go module "pr": its commit tagged "base" holds Add, and the change adds Double, which a scenario runs, and Triple, which none does$`, func() error {
		return floorsChangedRepo(w, floorsChangedBase, floorsChangedPR)
	})
	sc.Step(`^the Go module "wide": its commit tagged "base" holds Add, and the change adds twelve functions that no scenario runs, each alone on a line$`, func() error {
		return floorsChangedRepo(w, floorsChangedBase, floorsChangedWide)
	})
	sc.Step(`^(its standard output|the file "([^"]*)") holds (\d+) lines? starting with "([^"]*)"$`, func(_, name string, want int, prefix string) error {
		text := w.stdout
		if name != "" {
			got, err := w.readIn(w.dir, name)
			if err != nil {
				return fmt.Errorf("%s cannot be read: %w\n%s", name, err, w.report())
			}
			text = string(got)
		}
		n := 0
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, prefix) {
				n++
			}
		}
		if n != want {
			return fmt.Errorf("%d lines start with %q, not %d:\n%s\n%s", n, prefix, want, text, w.report())
		}
		return nil
	})
	sc.Step(`^the ranges are (\S+) (\d+) to (\d+), (\d+) lines$`, func(file string, start, end, lines int) error {
		var object map[string]any
		if err := floorsDecode(w, &object); err != nil {
			return err
		}
		ranges, _ := object["ranges"].([]any)
		if len(ranges) != 1 {
			return fmt.Errorf("want one range, got %v\n%s", object["ranges"], w.report())
		}
		r, _ := ranges[0].(map[string]any)
		got := fmt.Sprintf("%v %v to %v, %v lines", r["file"], r["start"], r["end"], r["lines"])
		if want := fmt.Sprintf("%s %d to %d, %d lines", file, start, end, lines); got != want {
			return fmt.Errorf("the range is %s, not %s\n%s", got, want, w.report())
		}
		return nil
	})
	sc.Step(`^the summary counts (\d+) ranges?, (\d+) lines? and (\d+) files?$`, func(ranges, lines, files int) error {
		var object map[string]any
		if err := floorsDecode(w, &object); err != nil {
			return err
		}
		summary, _ := object["summary"].(map[string]any)
		got := fmt.Sprintf("%v %v %v", summary["ranges"], summary["lines"], summary["files"])
		if want := fmt.Sprintf("%d %d %d", ranges, lines, files); got != want {
			return fmt.Errorf("the summary counts (ranges, lines, files) %s, not %s\n%s", got, want, w.report())
		}
		return nil
	})
}

// floorsChangedRepo makes the scratch folder a git repository whose first
// commit, tagged base, holds the files of base, and whose second holds
// those of change over them.
func floorsChangedRepo(w *world, base, change map[string]string) error {
	if err := floorsWrite(w, base); err != nil {
		return err
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"commit", "-q", "-m", "base"}, {"tag", "base"}} {
		if err := w.git(args...); err != nil {
			return err
		}
	}
	for name, text := range change {
		if err := w.write(name, text); err != nil {
			return err
		}
	}
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "change"}} {
		if err := w.git(args...); err != nil {
			return err
		}
	}
	return nil
}
