// Comparing a graph with a saved one, graph.baseline, so that the import
// cycles and the dependencies against the levels a project already has are
// known and only new ones are findings.

package graph

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/snapshot"
)

// Comparison is what a graph holds that the saved one did not: the import
// cycles with an import that was in no cycle, and the edges against the
// levels the saved graph marked none of, each list empty, never nil, when
// there is none.
type Comparison struct {
	Baseline   string        `json:"baseline"`
	NewCycles  []Cycle       `json:"new_cycles"`
	NewAgainst []AgainstEdge `json:"new_against_levels"`
}

// link is an edge between two modules, each named without its repository,
// so a renamed clone compares equal.
type link struct{ from, to, kind string }

func linkOf(e Edge) link {
	inRepo := func(id string) string {
		_, rest, _ := strings.Cut(id, "/")
		return rest
	}
	return link{inRepo(e.From), inRepo(e.To), e.Kind}
}

// saved is what a comparison needs of a saved graph: its imports within an
// import cycle and its edges against the levels.
type saved struct {
	cyclic  map[link]bool
	against map[link]bool
}

// ParseBaseline reads graph.baseline from the text of itos-cc.yaml: the
// path from the project root of the saved graph, "" without the key. A value
// that is no such path, or is the graph.json graph writes, is a
// config.invalid problem.
func ParseBaseline(text []byte) (string, error) {
	var raw struct {
		Graph map[string]any `yaml:"graph"`
	}
	if err := yaml.Unmarshal(text, &raw); err != nil {
		return "", cli.NewProblem(cli.CodeUsage, "config.invalid", "itos-cc.yaml: graph cannot be read: "+err.Error(),
			"Fix it: graph is a mapping of baseline and levels.").With("file", "itos-cc.yaml").With("key", "graph")
	}
	value, declared := raw.Graph["baseline"]
	if !declared {
		return "", nil
	}
	name, ok := value.(string)
	switch {
	case !ok || name == "":
		return "", invalidBaseline("names no file")
	case !filepath.IsLocal(filepath.FromSlash(name)):
		return "", invalidBaseline(name + " is no path from the project root")
	case path.Clean(name) == snapshot.Folder+"/graph.json":
		return "", invalidBaseline(name + " is the graph this command writes")
	}
	return name, nil
}

// invalidBaseline is config.invalid for a graph.baseline that cannot be used.
func invalidBaseline(reason string) error {
	return cli.NewProblem(cli.CodeUsage, "config.invalid", "itos-cc.yaml: graph.baseline "+reason,
		"Save a graph to compare with, as by copying .metrics/graph.json to graph-base.json after \"itos-cc graph --report-only\" without the key, and name it: graph.baseline: graph-base.json.").
		With("file", "itos-cc.yaml").With("key", "graph.baseline")
}

// savedNode is what a comparison checks of a saved graph's node.
type savedNode struct {
	ID string `json:"id"`
}

// parseSaved is what a comparison needs of text, a graph.json of this
// format's version with its nodes and edges.
func parseSaved(text []byte) (saved, error) {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(text, &keys); err != nil {
		return saved{}, fmt.Errorf("is no graph: %w", err)
	}
	var version int
	if err := json.Unmarshal(keys["version"], &version); err != nil || version != snapshot.Version {
		return saved{}, fmt.Errorf("is no version %d graph", snapshot.Version)
	}
	if keys["nodes"] == nil || keys["edges"] == nil {
		return saved{}, errors.New("is no graph: it holds no nodes and edges")
	}
	var nodes []savedNode
	if err := json.Unmarshal(keys["nodes"], &nodes); err != nil {
		return saved{}, fmt.Errorf("is no graph: its nodes cannot be read: %w", err)
	}
	if nodes == nil || slices.ContainsFunc(nodes, func(n savedNode) bool { return n.ID == "" }) {
		return saved{}, errors.New("is no graph: its nodes are no list of nodes with an id")
	}
	var edges []Edge
	if err := json.Unmarshal(keys["edges"], &edges); err != nil {
		return saved{}, fmt.Errorf("is no graph: its edges cannot be read: %w", err)
	}
	s := saved{cyclic: map[link]bool{}, against: map[link]bool{}}
	for _, e := range edges {
		if e.From == "" || e.To == "" || e.Kind == "" {
			return saved{}, errors.New("is no graph: an edge lacks its from, to or kind")
		}
		if e.AgainstLevels != nil {
			s.against[linkOf(e)] = true
		}
	}
	// The saved "cycles" name cuts, not every import within a group, and an
	// older graph.json has none, so they are computed from the edges.
	for _, e := range within(edges, cyclesOf(edges)) {
		s.cyclic[linkOf(e)] = true
	}
	return s, nil
}

// within is the imports of edges that join two modules of one group of
// cycles.
func within(edges []Edge, cycles []Cycle) []Edge {
	group := map[string]int{}
	for i, c := range cycles {
		for _, m := range c.Modules {
			group[m] = i + 1
		}
	}
	var out []Edge
	for _, e := range edges {
		if e.Kind == "import" && e.From != e.To && group[e.From] != 0 && group[e.From] == group[e.To] {
			out = append(out, e)
		}
	}
	return out
}

// compare is what g holds that s, saved in the file name, does not, in g's
// order.
func compare(name string, s saved, g *Graph) *Comparison {
	c := &Comparison{Baseline: name, NewCycles: []Cycle{}, NewAgainst: []AgainstEdge{}}
	for _, cycle := range g.Cycles {
		for _, e := range within(g.Edges, []Cycle{cycle}) {
			if !s.cyclic[linkOf(e)] {
				c.NewCycles = append(c.NewCycles, cycle)
				break
			}
		}
	}
	for _, e := range g.Edges {
		if e.AgainstLevels != nil && !s.against[linkOf(e)] {
			c.NewAgainst = append(c.NewAgainst, againstOf(e))
		}
	}
	return c
}

// listComparison writes c's section of the report, its counts written even
// when zero.
func listComparison(w io.Writer, c *Comparison) {
	_, _ = fmt.Fprintf(w, "\ncompared with %s\nnew import cycles: %d\n", c.Baseline, len(c.NewCycles))
	writeCycles(w, c.NewCycles)
	_, _ = fmt.Fprintf(w, "new dependencies against the levels: %d\n", len(c.NewAgainst))
	writeAgainst(w, c.NewAgainst)
}
