// The steps of graph_command.feature about comparing with a saved graph,
// graph.baseline. graphSteps, in graph_command.go, registers them.
package features

import (
	"encoding/json"
	"fmt"
	"path"
	"reflect"
	"strings"

	"github.com/cucumber/godog"
)

// graphBaseline is the file the scenarios save the graph as.
const graphBaseline = "graph-base.json"

// baselineSteps declares the steps about graph.baseline.
func (g *graphState) baselineSteps(sc *godog.ScenarioContext) {
	sc.Step(`^a Go module where a imports b, b imports c, and c imports a$`, func() error {
		g.root = g.w.dir
		return g.writePackages(map[string][]string{"a/a.go": {"b"}, "b/b.go": {"c"}, "c/c.go": {"a"}})
	})
	sc.Step(`^the graph is saved as graph-base\.json$`, g.saveBaseline)
	sc.Step(`^(\S+\.go) now imports "([^"]*)"$`, g.writeImports)
	sc.Step(`^graph-base\.json loses its "cycles"$`, g.dropCycles)
	sc.Step(`^its git remote origin becomes "([^"]*)"$`, g.originBecomes)
	sc.Step(`^old\.json holds '([^']*)'$`, func(text string) error { return g.w.writeIn(g.root, "old.json", text) })
	sc.Step(`^old\.json still holds '([^']*)'$`, func(want string) error {
		got, err := g.w.readIn(g.root, "old.json")
		if err != nil {
			return err
		}
		if string(got) != want {
			return fmt.Errorf("old.json changed:\n%s\nwas:\n%s", got, want)
		}
		return nil
	})
	sc.Step(`^its report ends with the comparison:$`, g.reportEndsWith)
	sc.Step(`^its object holds the comparison:$`, g.objectHoldsComparison)
	sc.Step(`^graph-base\.json is byte for byte as saved$`, g.baselineAsSaved)
}

// saveBaseline runs graph, only reporting, and copies the file it writes to
// graph-base.json.
func (g *graphState) saveBaseline() error {
	if err := g.w.runEnv(g.root, g.w.env(), "graph", "--report-only"); err != nil {
		return err
	}
	if err := g.w.exitsWith(0); err != nil {
		return err
	}
	written, err := g.read()
	if err != nil {
		return err
	}
	g.written, g.saved = written, written
	return g.w.writeIn(g.root, graphBaseline, written)
}

// writeImports writes name, a file of the package its folder names,
// importing the comma-separated modules.
func (g *graphState) writeImports(name, modules string) error {
	text := "package " + path.Dir(name) + "\n"
	for _, to := range strings.Split(modules, ", ") {
		if to != "" {
			text += "\nimport _ \"example.com/shop/" + to + "\"\n"
		}
	}
	return g.w.writeIn(g.root, name, text)
}

// dropCycles rewrites the baseline as one saved before graphs listed cycles.
func (g *graphState) dropCycles() error {
	var graph map[string]any
	if err := json.Unmarshal([]byte(g.saved), &graph); err != nil {
		return fmt.Errorf("the baseline is no graph: %v\n%s", err, g.saved)
	}
	if _, held := graph["cycles"]; !held {
		return fmt.Errorf("the baseline holds no \"cycles\" to lose:\n%s", g.saved)
	}
	delete(graph, "cycles")
	text, err := json.Marshal(graph)
	if err != nil {
		return err
	}
	g.saved = string(text)
	return g.w.writeIn(g.root, graphBaseline, g.saved)
}

// originBecomes makes the module's folder a git repository whose remote
// origin is url, which renames the repository in the graph.
func (g *graphState) originBecomes(url string) error {
	for _, args := range [][]string{{"init", "-q"}, {"config", "maintenance.auto", "false"}, {"config", "gc.auto", "0"}, {"config", "remote.origin.url", url}} {
		if err := g.w.d.Git(g.root, args...); err != nil {
			return err
		}
	}
	return nil
}

// inRepo is text with each {repo} as the written graph's repository node's
// id.
func (g *graphState) inRepo(text string) (string, error) {
	_, repo, err := g.graph()
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(text, "{repo}", repo), nil
}

// reportEndsWith is whether what graph printed ends with the section, after
// a blank line; "\n" in an Examples cell is a new line.
func (g *graphState) reportEndsWith(section *godog.DocString) error {
	want, err := g.inRepo(strings.ReplaceAll(section.Content, `\n`, "\n"))
	if err != nil {
		return err
	}
	if !strings.HasSuffix(g.w.stdout, "\n\n"+want+"\n") {
		return fmt.Errorf("the report does not end with\n%s\n%s", want, g.w.report())
	}
	return nil
}

func (g *graphState) objectHoldsComparison(section *godog.DocString) error {
	text, err := g.inRepo(section.Content)
	if err != nil {
		return err
	}
	var want any
	if err := json.Unmarshal([]byte(text), &want); err != nil {
		return fmt.Errorf("the step's comparison is no JSON: %v", err)
	}
	var object map[string]any
	if err := json.Unmarshal([]byte(g.w.stdout), &object); err != nil {
		return fmt.Errorf("no JSON object: %v\n%s", err, g.w.report())
	}
	if !reflect.DeepEqual(object["comparison"], want) {
		return fmt.Errorf("\"comparison\" is %+v, not %s\n%s", object["comparison"], text, g.w.report())
	}
	return nil
}

func (g *graphState) baselineAsSaved() error {
	now, err := g.w.readIn(g.root, graphBaseline)
	if err != nil {
		return err
	}
	if string(now) != g.saved {
		return fmt.Errorf("%s changed:\n%s\nwas:\n%s", graphBaseline, now, g.saved)
	}
	return nil
}
