package graph

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Cycle is one group of modules that import each other: a maximal set of at
// least two that each reach the others through imports, its ids ascending,
// and Cuts, imports whose removal leaves no cycle among them, not promised
// to be the fewest.
type Cycle struct {
	Modules []string `json:"modules"`
	Cuts    []Cut    `json:"cuts"`
}

// Cut is every import of one module by another.
type Cut struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// cyclesOf is the import cycles of edges, groups by their first id, none for
// none. Only import edges between two modules count. Within a group each
// edge, in ascending (from, to) order, is kept unless it would close a cycle
// among those kept before it, and is a cut when it would.
func cyclesOf(edges []Edge) []Cycle {
	uses := dependencies{}
	var imports []Cut
	for _, e := range edges {
		if e.Kind == "import" && e.From != e.To {
			uses.add(e.From, e.To)
			imports = append(imports, Cut{e.From, e.To})
		}
	}
	slices.SortFunc(imports, func(a, b Cut) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To))
	})
	reach := map[string]map[string]bool{}
	var modules []string
	for id := range uses {
		modules = append(modules, id)
		reach[id] = uses.reach(id)
	}
	slices.Sort(modules)
	var cycles []Cycle
	grouped := map[string]bool{}
	for _, id := range modules {
		if grouped[id] {
			continue
		}
		group := map[string]bool{id: true}
		for other := range reach[id] {
			if reach[other][id] {
				group[other] = true
			}
		}
		if len(group) < 2 {
			continue
		}
		c := Cycle{}
		for member := range group {
			grouped[member] = true
			c.Modules = append(c.Modules, member)
		}
		slices.Sort(c.Modules)
		kept := dependencies{}
		for _, i := range imports {
			switch {
			case !group[i.From] || !group[i.To]:
			case kept.reach(i.To)[i.From]:
				c.Cuts = append(c.Cuts, i)
			default:
				kept.add(i.From, i.To)
			}
		}
		cycles = append(cycles, c)
	}
	return cycles
}

// listCycles writes each group of cycles and its cuts under their count,
// nothing for none.
func listCycles(w io.Writer, cycles []Cycle) {
	if len(cycles) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "\nimport cycles: %d\n", len(cycles))
	writeCycles(w, cycles)
}

// writeCycles writes each group's members on a line and its cuts below it.
func writeCycles(w io.Writer, cycles []Cycle) {
	for _, c := range cycles {
		_, _ = fmt.Fprintf(w, "  %s\n", strings.Join(c.Modules, ", "))
		for _, cut := range c.Cuts {
			_, _ = fmt.Fprintf(w, "    cut: %s -> %s\n", cut.From, cut.To)
		}
	}
}
