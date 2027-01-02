// The components of graph.components: which modules form each, the
// dependencies between them, and those its allow lists leave out.

package graph

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"go.yaml.in/yaml/v4"

	"github.com/donvargax/itos-cc/internal/cli"
)

// Component is one entry of itos-cc.yaml's graph.components: its name, the
// globs of its files, as a level's, and the names of the components it may
// depend on, nil for any and empty for none.
type Component struct {
	Name  string
	Paths []string
	Allow []string
}

// Group is one component of a graph: its modules' ids, and the names of the
// components they depend on, both ascending and never nil.
type Group struct {
	Name      string   `json:"name"`
	Modules   []string `json:"modules"`
	DependsOn []string `json:"depends_on"`
}

// Dependency is one component depending on another.
type Dependency struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Grouping is a graph's modules by component, in declaration order, and the
// dependencies the policy does not allow, each nil, and not written, when
// there is none.
type Grouping struct {
	Components        []Group      `json:"components,omitempty"`
	AgainstComponents []Dependency `json:"against_components,omitempty"`
}

// ParseComponents reads graph.components from the text of itos-cc.yaml,
// none for no text or no key. An entry with no name or no paths, a path that
// is no pattern, a name declared twice, or an allow that names no component
// is a config.invalid problem naming its key.
func ParseComponents(text []byte) ([]Component, error) {
	var raw struct {
		Graph *struct {
			Components []struct {
				Name  *string  `yaml:"name"`
				Paths []string `yaml:"paths"`
				Allow []string `yaml:"allow"`
			} `yaml:"components"`
		} `yaml:"graph"`
	}
	if err := yaml.Unmarshal(text, &raw); err != nil {
		return nil, invalidComponents("graph.components cannot be read: "+err.Error(), "graph.components")
	}
	if raw.Graph == nil {
		return nil, nil
	}
	components := make([]Component, 0, len(raw.Graph.Components))
	declared := map[string]bool{}
	for i, c := range raw.Graph.Components {
		at := fmt.Sprintf("graph.components[%d]", i)
		switch {
		case c.Name == nil || strings.TrimSpace(*c.Name) == "":
			return nil, invalidComponents(at+" has no name", at)
		case declared[*c.Name]:
			return nil, invalidComponents(at+".name is declared twice: "+*c.Name, at+".name")
		case len(c.Paths) == 0:
			return nil, invalidComponents(at+" has no paths", at)
		}
		for j, p := range c.Paths {
			if !doublestar.ValidatePattern(p) {
				key := fmt.Sprintf("%s.paths[%d]", at, j)
				return nil, invalidComponents(key+" is no pattern: "+p, key)
			}
		}
		declared[*c.Name] = true
		components = append(components, Component{Name: *c.Name, Paths: c.Paths, Allow: c.Allow})
	}
	// A name may be declared after the entry that allows it.
	for i, c := range components {
		for j, name := range c.Allow {
			if !declared[name] {
				key := fmt.Sprintf("graph.components[%d].allow[%d]", i, j)
				return nil, invalidComponents(key+" names no component: "+name, key)
			}
		}
	}
	return components, nil
}

// invalidComponents is config.invalid for a graph.components that cannot be
// used.
func invalidComponents(reason, key string) error {
	return cli.NewProblem(cli.CodeUsage, "config.invalid", "itos-cc.yaml: "+reason,
		"Fix it: graph.components lists components, each with a name of its own, paths, doublestar globs from the project root, and optionally allow, the names of the components it may depend on.").
		With("file", "itos-cc.yaml").With("key", key)
}

// groupingOf is g's modules by component, a module belonging to the first
// component that matches its first matched file, and the dependencies
// between components that its import and http edges make, one for each pair.
func groupingOf(g *Graph, components []Component) Grouping {
	var out Grouping
	if len(components) == 0 {
		return out
	}
	paths := componentPaths(components)
	for _, c := range components {
		out.Components = append(out.Components, Group{Name: c.Name, Modules: []string{}, DependsOn: []string{}})
	}
	at := levelsOf(g, paths)
	for id, i := range at {
		out.Components[i].Modules = append(out.Components[i].Modules, id)
	}
	for _, e := range g.Edges {
		from, fromOK := at[e.From]
		to, toOK := at[e.To]
		if fromOK && toOK && from != to {
			group := &out.Components[from]
			group.DependsOn = appendUnique(group.DependsOn, components[to].Name)
		}
	}
	for i, c := range components {
		group := out.Components[i]
		slices.Sort(group.Modules)
		slices.Sort(group.DependsOn)
		for _, to := range group.DependsOn {
			if c.Allow != nil && !slices.Contains(c.Allow, to) {
				out.AgainstComponents = append(out.AgainstComponents, Dependency{From: c.Name, To: to})
			}
		}
	}
	return out
}

// componentPaths is components as levels, since a module takes its component
// as it takes its level.
func componentPaths(components []Component) []Level {
	paths := make([]Level, len(components))
	for i, c := range components {
		paths[i] = Level{Name: c.Name, Paths: c.Paths}
	}
	return paths
}

// listComponents writes each component and its modules, then each dependency
// between two, those against policy marked, nothing without components.
func listComponents(w io.Writer, grouping Grouping) {
	if len(grouping.Components) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "\ncomponents: %d\n", len(grouping.Components))
	var dependencies []Dependency
	for _, group := range grouping.Components {
		modules := strings.Join(group.Modules, ", ")
		if modules == "" {
			modules = "(no modules)"
		}
		_, _ = fmt.Fprintf(w, "  %s: %s\n", group.Name, modules)
		for _, to := range group.DependsOn {
			dependencies = append(dependencies, Dependency{From: group.Name, To: to})
		}
	}
	if len(dependencies) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "dependencies between components: %d\n", len(dependencies))
	for _, d := range dependencies {
		mark := ""
		if slices.Contains(grouping.AgainstComponents, d) {
			mark = " (against policy)"
		}
		_, _ = fmt.Fprintf(w, "  %s -> %s%s\n", d.From, d.To, mark)
	}
}
