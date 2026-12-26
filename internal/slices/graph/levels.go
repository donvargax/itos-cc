package graph

import (
	"fmt"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"go.yaml.in/yaml/v3"

	"github.com/donvargax/itos-cc/internal/cli"
)

// Level is one architectural level of itos-cc.yaml's graph.levels: its name
// and the globs, doublestar patterns from the project root as exclude's are,
// of the files that belong to it.
type Level struct {
	Name  string
	Paths []string
}

// Against is what marks an edge that points from a higher level to a lower
// one, the Dependency Rule's wrong way: the names of its two levels.
type Against struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// ParseLevels reads graph.levels from the text of itos-cc.yaml, listed from
// the highest level to the lowest, none for no text or no key. A level with
// no name, or with no paths, or a path that is no pattern, is a
// config.invalid problem naming its key.
func ParseLevels(text []byte) ([]Level, error) {
	var raw struct {
		Graph *struct {
			Levels []struct {
				Name  *string  `yaml:"name"`
				Paths []string `yaml:"paths"`
			} `yaml:"levels"`
		} `yaml:"graph"`
	}
	if err := yaml.Unmarshal(text, &raw); err != nil {
		return nil, invalidLevels("graph.levels cannot be read: "+err.Error(), "graph.levels")
	}
	if raw.Graph == nil {
		return nil, nil
	}
	levels := make([]Level, 0, len(raw.Graph.Levels))
	for i, l := range raw.Graph.Levels {
		at := fmt.Sprintf("graph.levels[%d]", i)
		switch {
		case l.Name == nil || strings.TrimSpace(*l.Name) == "":
			return nil, invalidLevels(at+" has no name", at)
		case len(l.Paths) == 0:
			return nil, invalidLevels(at+" has no paths", at)
		}
		for j, p := range l.Paths {
			if !doublestar.ValidatePattern(p) {
				key := fmt.Sprintf("%s.paths[%d]", at, j)
				return nil, invalidLevels(key+" is no pattern: "+p, key)
			}
		}
		levels = append(levels, Level{Name: *l.Name, Paths: l.Paths})
	}
	return levels, nil
}

// invalidLevels is config.invalid for a graph.levels that cannot be used.
func invalidLevels(reason, key string) error {
	return cli.NewProblem(cli.CodeUsage, "config.invalid", "itos-cc.yaml: "+reason,
		"Fix it: graph.levels lists levels from the highest to the lowest, each with a name and paths, doublestar globs from the project root, such as internal/**/domain/**.").
		With("file", "itos-cc.yaml").With("key", key)
}

// levelOf is the index in levels of the first level one of whose globs
// matches file, a slash-separated path from the project root, -1 for none.
func levelOf(levels []Level, file string) int {
	for i, l := range levels {
		for _, p := range l.Paths {
			if ok, _ := doublestar.Match(p, file); ok {
				return i
			}
		}
	}
	return -1
}

// levelsOf is the index in levels of each module of g that has a level, by
// id, a module taking the level of its first file that has one.
func levelsOf(g *Graph, levels []Level) map[string]int {
	at := map[string]int{}
	for _, n := range g.Nodes {
		if n.Kind != "module" {
			continue
		}
		for _, f := range n.Files {
			if i := levelOf(levels, f); i >= 0 {
				at[n.ID] = i
				break
			}
		}
	}
	return at
}

// markAgainst sets AgainstLevels on each edge of g whose source module is at
// a higher level than its target. An edge with an unlevelled end, or within
// one level, is left as it is.
func markAgainst(g *Graph, levels []Level) {
	at := levelsOf(g, levels)
	for i, e := range g.Edges {
		from, fromOK := at[e.From]
		to, toOK := at[e.To]
		if fromOK && toOK && from < to {
			g.Edges[i].AgainstLevels = &Against{From: levels[from].Name, To: levels[to].Name}
		}
	}
}

// gapsOf is what levels do not cover of g, whose modules are placed (rank).
// Every file of a module counts for its level, though only the first one
// with a level places the module.
func gapsOf(g *Graph, levels []Level) Gaps {
	var gaps Gaps
	if len(levels) == 0 {
		return gaps
	}
	held := make([]bool, len(levels))
	for _, n := range g.Nodes {
		if n.Kind != "module" {
			continue
		}
		if n.Level == nil {
			gaps.UnassignedModules = append(gaps.UnassignedModules, n.ID)
		}
		for _, f := range n.Files {
			if i := levelOf(levels, f); i >= 0 {
				held[i] = true
			}
		}
	}
	// The nodes are in order within one repository only.
	slices.Sort(gaps.UnassignedModules)
	for i, l := range levels {
		if !held[i] {
			gaps.EmptyLevels = append(gaps.EmptyLevels, l.Name)
		}
	}
	return gaps
}
