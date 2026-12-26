// The steps of graph_command.feature about import cycles: the groups and
// cuts in the report, graph.json and the --json object. graphSteps, in
// graph_command.go, registers them.
package features

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/cucumber/godog"
)

// cycleSteps declares the steps about import cycles.
func (g *graphState) cycleSteps(sc *godog.ScenarioContext) {
	sc.Step(`^a Go module where a and b import each other, b and c import each other, x and y import each other, and c imports x$`, func() error {
		g.root = g.w.dir
		return g.writePackages(map[string][]string{"a/a.go": {"b"}, "b/b.go": {"a", "c"}, "c/c.go": {"b", "x"}, "x/x.go": {"y"}, "y/y.go": {"x"}})
	})
	sc.Step(`^a Go module where x and y import each other, a imports b, and b requests a route a serves$`, g.writeHTTPCycle)
	sc.Step(`^its report lists the import cycles:$`, g.reportListsCycles)
	sc.Step(`^\.metrics/graph\.json holds the import cycles:$`, func(table *godog.Table) error {
		text, err := g.read()
		if err != nil {
			return err
		}
		return g.cyclesAre(text, table)
	})
	sc.Step(`^its object holds the import cycles:$`, func(table *godog.Table) error { return g.cyclesAre(g.w.stdout, table) })
	sc.Step(`^\.metrics/graph\.json names no import cycle$`, func() error {
		text, err := g.read()
		if err != nil {
			return err
		}
		return namesNoCycle(text)
	})
	sc.Step(`^its object names no import cycle$`, func() error { return namesNoCycle(g.w.stdout) })
	sc.Step(`^\.metrics/graph\.json holds an http edge from (\S+) to (\S+)$`, g.holdsHTTPEdge)
}

// writeHTTPCycle writes x and y importing each other, and a importing b,
// which requests the route a serves: an import and an HTTP edge that would
// close a cycle if both counted.
func (g *graphState) writeHTTPCycle() error {
	g.root = g.w.dir
	if err := g.writePackages(map[string][]string{"x/x.go": {"y"}, "y/y.go": {"x"}}); err != nil {
		return err
	}
	for name, text := range map[string]string{
		"a/a.go": "package a\n\nimport (\n\t\"net/http\"\n\n\t_ \"example.com/shop/b\"\n)\n\nfunc Routes() {\n\thttp.HandleFunc(\"/api/things\", nil)\n}\n",
		"b/b.go": "package b\n\nimport \"net/http\"\n\nfunc Ask() {\n\t_, _ = http.Get(\"http://localhost/api/things\")\n}\n",
	} {
		if err := g.w.writeIn(g.root, name, text); err != nil {
			return err
		}
	}
	return nil
}

// cycle is one group of an import cycle table: its module ids and cuts.
type cycle struct {
	Modules []string `json:"modules"`
	Cuts    []cut    `json:"cuts"`
}

type cut struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// cyclesOf is the groups of table, "a, b" and "b -> a, c -> b", as ids of
// the written graph's repository.
func (g *graphState) cyclesOf(table *godog.Table) ([]cycle, error) {
	_, repo, err := g.graph()
	if err != nil {
		return nil, err
	}
	var cycles []cycle
	for _, row := range table.Rows[1:] {
		c := cycle{Modules: underRepo(repo, row.Cells[0].Value)}
		for _, entry := range strings.Split(row.Cells[1].Value, ", ") {
			from, to, ok := strings.Cut(entry, " -> ")
			if !ok {
				return nil, fmt.Errorf("%q is no cut", entry)
			}
			c.Cuts = append(c.Cuts, cut{repo + "/" + from, repo + "/" + to})
		}
		cycles = append(cycles, c)
	}
	return cycles, nil
}

// reportListsCycles is whether what graph printed holds the section of
// table's cycles, whole.
func (g *graphState) reportListsCycles(table *godog.Table) error {
	cycles, err := g.cyclesOf(table)
	if err != nil {
		return err
	}
	want := fmt.Sprintf("\nimport cycles: %d\n", len(cycles))
	for _, c := range cycles {
		want += "  " + strings.Join(c.Modules, ", ") + "\n"
		for _, cut := range c.Cuts {
			want += "    cut: " + cut.From + " -> " + cut.To + "\n"
		}
	}
	_, after, found := strings.Cut(g.w.stdout, want)
	if !found || (after != "" && !strings.HasPrefix(after, "\n")) {
		return fmt.Errorf("the report holds no section %q\n%s", want, g.w.report())
	}
	return nil
}

// cyclesAre is whether text, a JSON object, holds table's cycles as
// "cycles".
func (g *graphState) cyclesAre(text string, table *godog.Table) error {
	want, err := g.cyclesOf(table)
	if err != nil {
		return err
	}
	var object struct {
		Cycles []cycle `json:"cycles"`
	}
	if err := json.Unmarshal([]byte(text), &object); err != nil {
		return fmt.Errorf("no JSON object: %v\n%s", err, text)
	}
	if !reflect.DeepEqual(object.Cycles, want) {
		return fmt.Errorf("\"cycles\" is %+v, not %+v\n%s\n%s", object.Cycles, want, text, g.w.report())
	}
	return nil
}

// namesNoCycle is whether text, a JSON object, has no "cycles" key.
func namesNoCycle(text string) error {
	var object map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &object); err != nil {
		return fmt.Errorf("no JSON object: %v\n%s", err, text)
	}
	if _, held := object["cycles"]; held {
		return fmt.Errorf("\"cycles\" is held:\n%s", text)
	}
	return nil
}

// holdsHTTPEdge is whether the written graph has an http edge between the
// modules from and to.
func (g *graphState) holdsHTTPEdge(from, to string) error {
	graph, repo, err := g.graph()
	if err != nil {
		return err
	}
	for _, e := range graph.Edges {
		if e.From == repo+"/"+from && e.To == repo+"/"+to && e.Kind == "http" {
			return nil
		}
	}
	return fmt.Errorf("no http edge from %s to %s: %+v", from, to, graph.Edges)
}
