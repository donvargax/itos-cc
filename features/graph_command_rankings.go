// The steps of graph_command.feature about fan-out and graph --rankings, the
// short report of the four rankings and its object. graphSteps, in
// graph_command.go, registers them and judges graph.json's full lists.
package features

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cucumber/godog"
)

// rankingSteps declares the steps about graph --rankings.
func (g *graphState) rankingSteps(sc *godog.ScenarioContext) {
	sc.Step(`^a Go module where a imports b and c, b and c import d, and e and f import nothing$`, func() error {
		g.root = g.w.dir
		return g.writePackages(map[string][]string{"a/a.go": {"b", "c"}, "b/b.go": {"d"}, "c/c.go": {"d"}, "d/d.go": nil, "e/e.go": nil, "f/f.go": nil})
	})
	sc.Step(`^its standard output is the ranked report:$`, g.stdoutIsFileReport)
	sc.Step(`^its object holds (\d+) modules and the rankings:$`, g.objectRanks)
	sc.Step(`^its object holds no rankings$`, g.objectRanksNothing)
	sc.Step(`^its report ends with:$`, g.reportEndsWith)
}

// objectRanks is whether the object printed counts modules modules and holds
// under "rankings" exactly the table's lists, each its modules and counts.
func (g *graphState) objectRanks(modules int, table *godog.Table) error {
	_, repo, err := g.graph()
	if err != nil {
		return err
	}
	var object struct {
		Modules  int `json:"modules"`
		Rankings map[string][]struct {
			ID    string `json:"id"`
			Count *int   `json:"count"`
		} `json:"rankings"`
	}
	if err := json.Unmarshal([]byte(g.w.stdout), &object); err != nil {
		return fmt.Errorf("no JSON object: %v\n%s", err, g.w.report())
	}
	if object.Modules != modules || len(object.Rankings) != len(table.Rows)-1 {
		return fmt.Errorf("the object holds %d modules and %d rankings\n%s", object.Modules, len(object.Rankings), g.w.report())
	}
	for _, row := range table.Rows[1:] {
		var got []string
		for _, e := range object.Rankings[row.Cells[0].Value] {
			if e.Count == nil {
				return fmt.Errorf("the entry of %s holds no \"count\"\n%s", e.ID, g.w.report())
			}
			got = append(got, fmt.Sprintf("%s %d", strings.TrimPrefix(e.ID, repo+"/"), *e.Count))
		}
		if strings.Join(got, ", ") != row.Cells[1].Value {
			return fmt.Errorf("rankings.%s is %q, not %q\n%s", row.Cells[0].Value, strings.Join(got, ", "), row.Cells[1].Value, g.w.report())
		}
	}
	return nil
}

// objectRanksNothing is whether the object printed holds no "rankings".
func (g *graphState) objectRanksNothing() error {
	var object map[string]any
	if err := json.Unmarshal([]byte(g.w.stdout), &object); err != nil {
		return fmt.Errorf("no JSON object: %v\n%s", err, g.w.report())
	}
	if _, ok := object["rankings"]; ok {
		return fmt.Errorf("the object holds \"rankings\"\n%s", g.w.report())
	}
	return nil
}
