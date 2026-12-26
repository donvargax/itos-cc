// The steps of graph_command.feature about what graph.levels does not cover:
// the gaps named in the report and the JSON, and the runs compared with a
// --report-only one. graphSteps, in graph_command.go, registers them.
package features

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// reportOnly is what "itos-cc graph --report-only" prints in g.root with
// args, a run that must succeed.
func (g *graphState) reportOnly(args ...string) (string, error) {
	code, stdout, stderr, err := g.w.capture(g.root, g.w.env(), append([]string{"graph", "--report-only"}, args...)...)
	if err != nil {
		return "", err
	}
	if code != 0 {
		return "", fmt.Errorf("itos-cc graph --report-only %v exited %d\n%s%s", args, code, stdout, stderr)
	}
	return stdout, nil
}

// writtenAsReportOnly is whether the last run printed and wrote what a
// --report-only run does.
func (g *graphState) writtenAsReportOnly() error {
	written, err := g.read()
	if err != nil {
		return err
	}
	report, err := g.reportOnly()
	if err != nil {
		return err
	}
	if g.w.stdout != report {
		return fmt.Errorf("the report is not the --report-only run's:\n%s\n%s", report, g.w.report())
	}
	only, err := g.read()
	if err != nil {
		return err
	}
	if written != only {
		return fmt.Errorf(".metrics/graph.json is\n%s\nnot the --report-only run's\n%s", written, only)
	}
	return nil
}

// objectAsReportOnly is whether the object printed is the --report-only
// run's but for "ok", false, and "problems".
func (g *graphState) objectAsReportOnly() error {
	text, err := g.reportOnly("--json")
	if err != nil {
		return err
	}
	var got, want map[string]any
	if err := json.Unmarshal([]byte(text), &want); err != nil {
		return fmt.Errorf("--report-only printed no object: %v\n%s", err, text)
	}
	if err := json.Unmarshal([]byte(g.w.stdout), &got); err != nil {
		return fmt.Errorf("no object: %v\n%s", err, g.w.report())
	}
	if got["ok"] != false || got["problems"] == nil {
		return fmt.Errorf("the object is ok, or has no problem\n%s", g.w.report())
	}
	delete(got, "problems")
	got["ok"] = true
	if !reflect.DeepEqual(got, want) {
		return fmt.Errorf("the object is not the --report-only run's:\n%s\n%s", text, g.w.report())
	}
	return nil
}

// gapHeadings are the report's headings of what graph.levels does not cover.
const (
	unassignedHeading  = "modules no level holds: "
	emptyLevelsHeading = "levels that hold no file: "
)

// listedUnder is the indented lines under the report's line starting with
// heading, nil when it holds no such line; the line's count must be theirs.
func (g *graphState) listedUnder(heading string) ([]string, error) {
	lines := strings.Split(g.w.stdout, "\n")
	for i, line := range lines {
		count, ok := strings.CutPrefix(line, heading)
		if !ok {
			continue
		}
		listed := []string{}
		for _, entry := range lines[i+1:] {
			if !strings.HasPrefix(entry, "  ") {
				break
			}
			listed = append(listed, strings.TrimSpace(entry))
		}
		if count != strconv.Itoa(len(listed)) {
			return nil, fmt.Errorf("%q counts %s, and lists %d\n%s", heading, count, len(listed), g.w.report())
		}
		return listed, nil
	}
	return nil, nil
}

func (g *graphState) reportNamesUnassigned(want string) error {
	_, repo, err := g.graph()
	if err != nil {
		return err
	}
	got, err := g.listedUnder(unassignedHeading)
	if err != nil {
		return err
	}
	if !slices.Equal(got, underRepo(repo, want)) {
		return fmt.Errorf("the report names the unassigned modules %q, not %q of %s\n%s", got, want, repo, g.w.report())
	}
	return nil
}

func (g *graphState) reportNamesEmpty(want string) error {
	got, err := g.listedUnder(emptyLevelsHeading)
	if err != nil {
		return err
	}
	if strings.Join(got, ", ") != want {
		return fmt.Errorf("the report names the empty levels %q, not %q\n%s", got, want, g.w.report())
	}
	return nil
}

// underRepo is each of the comma-separated modules as its id in repo.
func underRepo(repo, modules string) []string {
	var ids []string
	for _, m := range strings.Split(modules, ", ") {
		if m != "" {
			ids = append(ids, repo+"/"+m)
		}
	}
	return ids
}

// gapsAre is whether text, a JSON object, holds the lists
// "unassigned_modules" and "empty_levels" as wanted, a key left out exactly
// when its list is "".
func (g *graphState) gapsAre(text, unassigned, empty string) error {
	_, repo, err := g.graph()
	if err != nil {
		return err
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &object); err != nil {
		return fmt.Errorf("no JSON object: %v\n%s", err, text)
	}
	var levels []string
	if empty != "" {
		levels = strings.Split(empty, ", ")
	}
	for key, want := range map[string][]string{"unassigned_modules": underRepo(repo, unassigned), "empty_levels": levels} {
		raw, held := object[key]
		if held != (want != nil) {
			return fmt.Errorf("%q is held: %v, wanted %q\n%s", key, held, want, text)
		}
		var got []string
		if held {
			if err := json.Unmarshal(raw, &got); err != nil {
				return fmt.Errorf("%q is no list of names: %v\n%s", key, err, text)
			}
		}
		if !slices.Equal(got, want) {
			return fmt.Errorf("%q is %q, not %q\n%s", key, got, want, text)
		}
	}
	return nil
}
