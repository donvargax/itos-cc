package graph

import (
	"cmp"
	"slices"
)

// Placement is where a module sits: Layer, computed from the dependencies,
// 0 for a module that depends on no other and else one above its deepest
// direct dependency, a cycle counting as one group; and Level, the name of
// its level of graph.levels, nil for none, which is every module when no
// levels are declared. A repository or directory has no placement.
type Placement struct {
	Layer int     `json:"layer"`
	Level *string `json:"level"`
}

// Rankings lists every module four ways, each by descending count and then
// ascending id: by the modules that depend on it directly (FanIn), by those
// it depends on directly (FanOut), by those that depend on it directly or
// through others (BlastRadius), and by those it depends on directly or
// through others (DependencyCone). A module never counts itself.
type Rankings struct {
	FanIn          []Ranked `json:"fan_in"`
	FanOut         []Ranked `json:"fan_out"`
	BlastRadius    []Ranked `json:"blast_radius"`
	DependencyCone []Ranked `json:"dependency_cone"`
}

// Ranked is one module's place in a ranking.
type Ranked struct {
	ID    string `json:"id"`
	Count int    `json:"count"`
}

// leading is how many modules of each ranking graph --rankings names.
const leading = 5

// ranking is one of the four lists of Rankings, under the name the report
// gives it.
type ranking struct {
	name string
	list *[]Ranked
}

// lists is the four rankings of r, in the report's order.
func (r *Rankings) lists() []ranking {
	return []ranking{{"fan-in", &r.FanIn}, {"fan-out", &r.FanOut}, {"blast radius", &r.BlastRadius}, {"dependency cone", &r.DependencyCone}}
}

// leaders is r cut down to the first leading modules of each ranking.
func (r Rankings) leaders() *Rankings {
	for _, l := range r.lists() {
		*l.list = (*l.list)[:min(leading, len(*l.list))]
	}
	return &r
}

// dependencies is each module's distinct direct neighbours, by module id.
type dependencies map[string]map[string]bool

func (d dependencies) add(from, to string) {
	if d[from] == nil {
		d[from] = map[string]bool{}
	}
	d[from][to] = true
}

// reach is the modules start leads to through d, directly or through others,
// start never among them.
func (d dependencies) reach(start string) map[string]bool {
	seen := map[string]bool{}
	for queue := []string{start}; len(queue) > 0; queue = queue[1:] {
		for next := range d[queue[0]] {
			if next != start && !seen[next] {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
	return seen
}

// adjacency is what each module of g depends on directly, and what depends
// on it, over edges of either kind, a module never among its own.
func adjacency(g *Graph) (uses, users dependencies) {
	uses, users = dependencies{}, dependencies{}
	for _, e := range g.Edges {
		if e.From != e.To {
			uses.add(e.From, e.To)
			users.add(e.To, e.From)
		}
	}
	return uses, users
}

// rank places each module of g, its level from levels, and ranks them, over
// g's edges of either kind.
func rank(g *Graph, levels []Level) {
	uses, users := adjacency(g)
	at := levelsOf(g, levels)
	cones := map[string]map[string]bool{}
	var modules []*Node
	for _, n := range g.Nodes {
		if n.Kind == "module" {
			modules = append(modules, n)
			cones[n.ID] = uses.reach(n.ID)
		}
	}
	layers := layersOf(uses, cones)
	r := Rankings{FanIn: []Ranked{}, FanOut: []Ranked{}, BlastRadius: []Ranked{}, DependencyCone: []Ranked{}}
	for _, n := range modules {
		n.Placement = &Placement{Layer: layers[n.ID]}
		if i, ok := at[n.ID]; ok {
			n.Level = &levels[i].Name
		}
		r.FanIn = append(r.FanIn, Ranked{n.ID, len(users[n.ID])})
		r.FanOut = append(r.FanOut, Ranked{n.ID, len(uses[n.ID])})
		r.BlastRadius = append(r.BlastRadius, Ranked{n.ID, len(users.reach(n.ID))})
		r.DependencyCone = append(r.DependencyCone, Ranked{n.ID, len(cones[n.ID])})
	}
	for _, l := range r.lists() {
		slices.SortFunc(*l.list, func(a, b Ranked) int {
			return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.ID, b.ID))
		})
	}
	g.Rankings = r
}

// layersOf is each module's layer, from its direct dependencies and its
// cone, everything it reaches. Two modules that reach each other are in one
// cycle and share a layer. A module outside a module's cycle has a smaller
// cone than it, so taking modules by the size of their cones finds every
// dependency's layer already computed.
func layersOf(uses dependencies, cones map[string]map[string]bool) map[string]int {
	order := make([]string, 0, len(cones))
	for id := range cones {
		order = append(order, id)
	}
	slices.SortFunc(order, func(a, b string) int {
		return cmp.Or(cmp.Compare(len(cones[a]), len(cones[b])), cmp.Compare(a, b))
	})
	layers := map[string]int{}
	for _, id := range order {
		if _, done := layers[id]; done {
			continue
		}
		group := map[string]bool{id: true}
		for other := range cones[id] {
			if cones[other][id] {
				group[other] = true
			}
		}
		layer := 0
		for member := range group {
			for to := range uses[member] {
				if !group[to] {
					layer = max(layer, layers[to]+1)
				}
			}
		}
		for member := range group {
			layers[member] = layer
		}
	}
	return layers
}
