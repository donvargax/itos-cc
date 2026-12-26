// The steps of graph_command.feature about graph --show-file: one file's
// report and its object. graphSteps, in graph_command.go, registers them.
package features

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"github.com/cucumber/godog"
)

// showFileSteps declares the steps about graph --show-file.
func (g *graphState) showFileSteps(sc *godog.ScenarioContext) {
	sc.Step(`^its standard output is the file report:$`, g.stdoutIsFileReport)
	sc.Step(`^its object holds only the counts and the file:$`, g.objectHoldsFile)
	sc.Step(`^\.metrics/graph\.json is the one "itos-cc graph" writes$`, g.writtenAsWholeRun)
	sc.Step(`^"itos-cc graph --report-only" has written \.metrics/graph\.json$`, g.hasWrittenReporting)
}

// stdoutIsFileReport is whether what graph printed is the report, whole.
func (g *graphState) stdoutIsFileReport(report *godog.DocString) error {
	want, err := g.inRepo(report.Content)
	if err != nil {
		return err
	}
	if g.w.stdout != want+"\n" {
		return fmt.Errorf("standard output is not\n%s\n%s", want, g.w.report())
	}
	return nil
}

// objectHoldsFile is whether the object printed holds "file" as the step's
// object, the counts, and no other key of graph's own.
func (g *graphState) objectHoldsFile(section *godog.DocString) error {
	text, err := g.inRepo(section.Content)
	if err != nil {
		return err
	}
	var want any
	if err := json.Unmarshal([]byte(text), &want); err != nil {
		return fmt.Errorf("the step's file is no JSON: %v", err)
	}
	var object map[string]any
	if err := json.Unmarshal([]byte(g.w.stdout), &object); err != nil {
		return fmt.Errorf("no JSON object: %v\n%s", err, g.w.report())
	}
	if !reflect.DeepEqual(object["file"], want) {
		return fmt.Errorf("\"file\" is %+v, not %s\n%s", object["file"], text, g.w.report())
	}
	own := []string{"schema", "ok", "problems", "repositories", "modules", "functions", "edges", "file"}
	for key := range object {
		if !slices.Contains(own, key) {
			return fmt.Errorf("the object holds %q\n%s", key, g.w.report())
		}
	}
	return nil
}

// writtenAsWholeRun is whether the graph.json the last run wrote is byte for
// byte the one a run of the whole report writes.
func (g *graphState) writtenAsWholeRun() error {
	focused, err := g.read()
	if err != nil {
		return err
	}
	code, stdout, stderr, err := g.w.capture(g.root, g.w.env(), "graph")
	if err != nil {
		return err
	}
	whole, err := g.read()
	if err != nil {
		return err
	}
	if code != 0 || focused != whole {
		return fmt.Errorf(".metrics/graph.json was\n%s\nnot that of itos-cc graph (exit %d)\n%s\n%s%s", focused, code, whole, stdout, stderr)
	}
	return nil
}

// hasWrittenReporting runs itos-cc graph --report-only, which must exit 0,
// and keeps the file it writes.
func (g *graphState) hasWrittenReporting() error {
	if err := g.w.runWith(g.w.env(), "graph --report-only"); err != nil {
		return err
	}
	if err := g.w.exitsWith(0); err != nil {
		return err
	}
	written, err := g.read()
	g.written = written
	return err
}
