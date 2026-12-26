// The steps of graph_command.feature about graph.components: the groups and
// the dependencies between them, in the report, graph.json, serve's graph
// and the --json object. graphSteps, in graph_command.go, registers them.
// The @binary-only serve scenario runs in ./features, under
// ITOS_CC_FEATURES_BINARY_DRIVER=1.
package features

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/cucumber/godog"
)

// componentSteps declares the steps about graph.components.
func (g *graphState) componentSteps(sc *godog.ScenarioContext) {
	sc.Step(`^a Go module where a imports b and c in two files and requests a route b serves, b and c import d, and e imports nothing$`, g.writeComponentModule)
	sc.Step(`^\.metrics/graph\.json holds the nodes it held$`, g.holdsNodesHeld)
	sc.Step(`^its report holds the components:$`, g.reportHoldsComponents)
	sc.Step(`^\.metrics/graph\.json holds the components:$`, func(want *godog.DocString) error {
		text, err := g.read()
		if err != nil {
			return err
		}
		return g.componentsAre(text, want)
	})
	sc.Step(`^its object holds the components:$`, func(want *godog.DocString) error { return g.componentsAre(g.w.stdout, want) })
	sc.Step(`^serve's graph holds the components:$`, func(want *godog.DocString) error { return g.componentsAre(string(g.served), want) })
}

// writeComponentModule writes a, of two files that both import b, requesting
// the route b serves; b and c importing d; and e.
func (g *graphState) writeComponentModule() error {
	g.root = g.w.dir
	if err := g.writePackages(map[string][]string{"a/z.go": {"b"}, "c/c.go": {"d"}, "d/d.go": nil, "e/e.go": nil}); err != nil {
		return err
	}
	for name, text := range map[string]string{
		"a/a.go": "package a\n\nimport (\n\t\"net/http\"\n\n\t_ \"example.com/shop/b\"\n\t_ \"example.com/shop/c\"\n)\n\nfunc Ask() {\n\t_, _ = http.Get(\"http://localhost/api/things\")\n}\n",
		"b/b.go": "package b\n\nimport (\n\t\"net/http\"\n\n\t_ \"example.com/shop/d\"\n)\n\nfunc Routes() {\n\thttp.HandleFunc(\"/api/things\", nil)\n}\n",
	} {
		if err := g.w.writeIn(g.root, name, text); err != nil {
			return err
		}
	}
	return nil
}

// holdsNodesHeld is whether the written graph's nodes are those of the one a
// Given had written.
func (g *graphState) holdsNodesHeld() error {
	now, err := g.read()
	if err != nil {
		return err
	}
	var held, holds struct {
		Nodes []any `json:"nodes"`
	}
	if err := json.Unmarshal([]byte(g.written), &held); err != nil {
		return fmt.Errorf("no graph was held: %v\n%s", err, g.written)
	}
	if err := json.Unmarshal([]byte(now), &holds); err != nil {
		return fmt.Errorf(".metrics/graph.json is no graph: %v\n%s", err, now)
	}
	if len(held.Nodes) == 0 || !reflect.DeepEqual(holds.Nodes, held.Nodes) {
		return fmt.Errorf("the nodes changed:\n%s\nwas:\n%s", now, g.written)
	}
	return nil
}

// reportHoldsComponents is whether what graph printed holds the section,
// whole.
func (g *graphState) reportHoldsComponents(section *godog.DocString) error {
	want, err := g.inRepo(section.Content)
	if err != nil {
		return err
	}
	_, after, found := strings.Cut(g.w.stdout, "\n\n"+want+"\n")
	if !found || (after != "" && !strings.HasPrefix(after, "\n")) {
		return fmt.Errorf("the report holds no section\n%s\n%s", want, g.w.report())
	}
	return nil
}

// componentsAre is whether text, a JSON object, holds "components" and
// "against_components" as the step's object does, a key it leaves out being
// left out of text.
func (g *graphState) componentsAre(text string, section *godog.DocString) error {
	wanted, err := g.inRepo(section.Content)
	if err != nil {
		return err
	}
	var want, got map[string]any
	if err := json.Unmarshal([]byte(wanted), &want); err != nil {
		return fmt.Errorf("the step's components are no JSON: %v", err)
	}
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		return fmt.Errorf("no JSON object: %v\n%s", err, text)
	}
	for _, key := range []string{"components", "against_components"} {
		value, held := got[key]
		expected, wantedHeld := want[key]
		if held != wantedHeld || !reflect.DeepEqual(value, expected) {
			return fmt.Errorf("%q is %v (held: %v), not %v\n%s\n%s", key, value, held, expected, text, g.w.report())
		}
	}
	return nil
}
