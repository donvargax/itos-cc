// The steps of graph's Blood scenarios: a project of .blood files, and the
// import edges graph.json holds for it.
package features

import (
	"fmt"
	"slices"
	"strings"

	"github.com/cucumber/godog"
)

// bloodProject is a Blood project: two shapes referring to each other, a
// file whose local name shadows one of theirs, an app using them by
// qualified names, and a file whose names are its own or nobody's.
var bloodProject = map[string]string{
	"shapes/square.blood": "namespace shapes\n\npub struct Square { side: u64 }\n\n" +
		"pub fn Square.new(n: u64) -> Square { Square { side: n } }\n\n" +
		"pub fn Square.area(s: Square) -> u64 { scale(s.side) * s.side }\n",
	"shapes/scale.blood": "namespace shapes\n\npriv fn scale(n: u64) -> u64 { n * 2u64 }\n\n" +
		"pub fn total(s: Square) -> u64 { Square.area(s) }\n",
	"shapes/shadow.blood": "namespace shapes\n\nfn halve(scale: u64, total: u64) -> u64 {\n" +
		"    let Square = total\n    scale / 2u64 + Square\n}\n",
	"app/main.blood": "namespace app\n\nfn run() -> u64 {\n" +
		"    let s: shapes.Square = shapes.Square.new(2u64)\n" +
		"    let n: u64 = shapes.total(s)\n" +
		"    std.io.println(\"$n\")\n    s.area()\n}\n",
	"lone.blood": "namespace lone\n\nfn area() -> u64 { 1u64 }\n\n" +
		"fn use_it(v: u64) -> u64 {\n    std.Show.show(v.total())\n    area() + scale(v)\n}\n",
}

func (g *graphState) bloodSteps(sc *godog.ScenarioContext) {
	sc.Step(`^a Blood project whose shapes refer to each other and whose app uses them$`, func() error {
		g.root = g.w.dir
		for name, text := range bloodProject {
			if err := g.w.writeIn(g.root, name, text); err != nil {
				return err
			}
		}
		return nil
	})
	sc.Step(`^\.metrics/graph\.json holds exactly the import edges:$`, g.importEdgesAre)
}

// importEdgesAre is whether graph.json's import edges are the table's rows,
// each a module's path from the repository, in any order.
func (g *graphState) importEdgesAre(table *godog.Table) error {
	graph, repo, err := g.graph()
	if err != nil {
		return err
	}
	var got, want []string
	for _, e := range graph.Edges {
		if e.Kind == "import" {
			got = append(got, strings.TrimPrefix(e.From, repo+"/")+" -> "+strings.TrimPrefix(e.To, repo+"/"))
		}
	}
	for _, row := range table.Rows[1:] {
		want = append(want, row.Cells[0].Value+" -> "+row.Cells[1].Value)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		return fmt.Errorf("the import edges are\n  %s\nnot\n  %s\n%s", strings.Join(got, "\n  "), strings.Join(want, "\n  "), g.w.report())
	}
	return nil
}
