// The report on one file, graph --show-file: where its module sits, what it
// may depend on, who depends on it and the findings that are its own.

package graph

import (
	"fmt"
	"io"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// FileReport is what graph says of one file, by its path from the project
// root. A file of a module takes the module's placement; a path no graphed
// source is at has no module, no layer and no neighbours, and the level and
// component it matches itself. A nil allowed list is one with no limit. The
// last four are the file's findings, each left out when there is none.
type FileReport struct {
	Path                 string   `json:"path"`
	Module               *string  `json:"module"`
	Layer                *int     `json:"layer"`
	Level                *string  `json:"level"`
	Component            *string  `json:"component"`
	AllowedLevels        []string `json:"allowed_levels"`
	AllowedComponents    []string `json:"allowed_components"`
	Dependencies         []string `json:"dependencies"`
	Dependents           []string `json:"dependents"`
	TransitiveDependents []string `json:"transitive_dependents"`

	Unassigned        bool               `json:"unassigned_level,omitempty"`
	AgainstLevels     []AgainstEdge      `json:"against_levels,omitempty"`
	AgainstComponents []ModuleDependency `json:"against_components,omitempty"`
	Comparison        *Comparison        `json:"comparison,omitempty"`
}

// ModuleDependency is one module depending on another that its component's
// allow leaves out, with the two components.
type ModuleDependency struct {
	From          string `json:"from"`
	FromComponent string `json:"from_component"`
	To            string `json:"to"`
	ToComponent   string `json:"to_component"`
}

// shownPath is the file --show-file names, cleaned, and whether it is a path
// from the project root: not empty, absolute, leaving it or the root itself.
func shownPath(name string) (string, bool) {
	cleaned := path.Clean(name)
	return cleaned, name != "" && cleaned != "." && filepath.IsLocal(filepath.FromSlash(cleaned))
}

// report is the report on file in g, built with levels and components, and
// compared with a saved graph when comparison is not nil.
func report(g *Graph, file string, levels []Level, components []Component, comparison *Comparison) *FileReport {
	r := &FileReport{Path: file, Dependencies: []string{}, Dependents: []string{}, TransitiveDependents: []string{}}
	paths := componentPaths(components)
	module, level, component := "", levelOf(levels, file), levelOf(paths, file)
	if i := slices.IndexFunc(g.Nodes, func(n *Node) bool { return n.Kind == "module" && slices.Contains(n.Files, file) }); i >= 0 {
		n := g.Nodes[i]
		module = n.ID
		r.Module, r.Layer = &n.ID, &n.Layer
		level, component = indexIn(levelsOf(g, levels), module), indexIn(levelsOf(g, paths), module)
		uses, users := adjacency(g)
		r.Dependencies = sortedIDs(uses[module])
		r.Dependents = sortedIDs(users[module])
		r.TransitiveDependents = sortedIDs(users.reach(module))
	}
	if level >= 0 {
		r.Level = &levels[level].Name
		for _, l := range levels[:level+1] {
			r.AllowedLevels = append(r.AllowedLevels, l.Name)
		}
	}
	r.Unassigned = len(levels) > 0 && level < 0
	if component >= 0 {
		r.Component = &components[component].Name
		if allow := components[component].Allow; allow != nil {
			for i, c := range components {
				if i == component || slices.Contains(allow, c.Name) {
					r.AllowedComponents = append(r.AllowedComponents, c.Name)
				}
			}
		}
	}
	if module != "" {
		r.addAgainst(g, components, levelsOf(g, paths))
	}
	if comparison != nil {
		r.Comparison = comparison.of(module)
	}
	return r
}

// addAgainst adds the dependencies of r's module that go against the levels
// or its component's allow, at being each module's component.
func (r *FileReport) addAgainst(g *Graph, components []Component, at map[string]int) {
	for _, e := range g.Edges {
		if e.From != *r.Module {
			continue
		}
		if e.AgainstLevels != nil {
			r.AgainstLevels = append(r.AgainstLevels, againstOf(e))
		}
		from, to := indexIn(at, e.From), indexIn(at, e.To)
		if from < 0 || to < 0 || from == to || components[from].Allow == nil || slices.Contains(components[from].Allow, components[to].Name) {
			continue
		}
		d := ModuleDependency{e.From, components[from].Name, e.To, components[to].Name}
		if !slices.Contains(r.AgainstComponents, d) {
			r.AgainstComponents = append(r.AgainstComponents, d)
		}
	}
}

// of is what c holds that is module's: the new cycles it is in and its own
// new dependencies against the levels.
func (c *Comparison) of(module string) *Comparison {
	out := &Comparison{Baseline: c.Baseline, NewCycles: []Cycle{}, NewAgainst: []AgainstEdge{}}
	for _, cycle := range c.NewCycles {
		if slices.Contains(cycle.Modules, module) {
			out.NewCycles = append(out.NewCycles, cycle)
		}
	}
	for _, e := range c.NewAgainst {
		if e.From == module {
			out.NewAgainst = append(out.NewAgainst, e)
		}
	}
	return out
}

// findings is r's findings as a whole graph's are held, so they fail by the
// same rules.
func (r *FileReport) findings() Written {
	w := Written{Against: r.AgainstLevels, Comparison: r.Comparison}
	if r.Unassigned {
		w.UnassignedModules = []string{r.Path}
	}
	for _, d := range r.AgainstComponents {
		w.AgainstComponents = append(w.AgainstComponents, Dependency{From: d.FromComponent, To: d.ToComponent})
	}
	return w
}

// indexIn is at's index of id, -1 for none.
func indexIn(at map[string]int, id string) int {
	if i, ok := at[id]; ok {
		return i
	}
	return -1
}

// sortedIDs is the ids of set ascending, never nil.
func sortedIDs(set map[string]bool) []string {
	ids := slices.AppendSeq([]string{}, maps.Keys(set))
	slices.Sort(ids)
	return ids
}

// writeFile writes r as the report a person reads.
func writeFile(w io.Writer, r *FileReport) {
	layer := "none"
	if r.Layer != nil {
		layer = strconv.Itoa(*r.Layer)
	}
	_, _ = fmt.Fprintf(w, "%s\n  module: %s\n  layer: %s\n  level: %s\n  component: %s\n", r.Path, orNone(r.Module), layer, orNone(r.Level), orNone(r.Component))
	_, _ = fmt.Fprintf(w, "  may depend on levels: %s\n  may depend on components: %s\n", allowed(r.AllowedLevels), allowed(r.AllowedComponents))
	_, _ = fmt.Fprintf(w, "  dependencies: %s\n  dependents: %s\n  all dependents: %s\n", names(r.Dependencies), names(r.Dependents), names(r.TransitiveDependents))
	if len(r.AgainstLevels) > 0 {
		_, _ = fmt.Fprintf(w, "\ndependencies against the levels: %d, each from a higher level to a lower one\n", len(r.AgainstLevels))
		writeAgainst(w, r.AgainstLevels)
	}
	if len(r.AgainstComponents) > 0 {
		_, _ = fmt.Fprintf(w, "\ndependencies against the components: %d\n", len(r.AgainstComponents))
		for _, d := range r.AgainstComponents {
			_, _ = fmt.Fprintf(w, "  %s (%s) -> %s (%s)\n", d.From, d.FromComponent, d.To, d.ToComponent)
		}
	}
	if r.Unassigned {
		_, _ = fmt.Fprint(w, "\nno level of graph.levels holds it\n")
	}
	if r.Comparison != nil {
		listComparison(w, r.Comparison)
	}
}

func orNone(name *string) string {
	if name == nil {
		return "none"
	}
	return *name
}

// allowed is a list of what may be depended on, "any" for no limit.
func allowed(list []string) string {
	if list == nil {
		return "any"
	}
	return names(list)
}

func names(list []string) string {
	if len(list) == 0 {
		return "none"
	}
	return strings.Join(list, ", ")
}
