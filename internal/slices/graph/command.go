package graph

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/donvargax/itos-cc/internal/cli"
	langport "github.com/donvargax/itos-cc/internal/lang/port"
	selport "github.com/donvargax/itos-cc/internal/selection/port"
	"github.com/donvargax/itos-cc/internal/snapshot"
	snapport "github.com/donvargax/itos-cc/internal/snapshot/port"
)

// Command is the graph command as cmd assembles it (ADR-0051): its name,
// the line the top-level help lists it by, and a fresh command line for
// each parser.
var Command = cli.Declaration{
	Name: "graph",
	Help: "write the architecture graph as .metrics/graph.json, for a viewer",
	New:  func() any { return &CLI{} },
}

// CLI is the graph command's command line: whether it prints the line a
// person reads or the one object a script reads, whether its findings are
// only reported, the one file to report on, and whether the report ends
// with the leading modules of the rankings. It selects nothing, since the
// graph is the whole project's (q-95, D3).
type CLI struct {
	ShowFile   *string `name:"show-file" placeholder:"PATH" help:"report one file alone: its module, what it may depend on and who depends on it"`
	Rankings   bool    `name:"rankings" help:"end the report with the first five modules of fan-in, fan-out, blast radius and dependency cone"`
	ReportOnly bool    `name:"report-only" help:"report findings against graph.levels, graph.components and graph.baseline and succeed, instead of exiting 1"`
	JSON       bool    `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
}

// Contract is what graph's help says beyond its flags: what it writes, the
// --json object a script reads, and every exit code it can return.
func (CLI) Contract() cli.Contract {
	return cli.Contract{
		About: `
Writes the architecture of the project as .metrics/graph.json, which a
viewer reads without asking itos-cc: its repository, directories, modules
and functions, the modules' import and HTTP edges, each function's
complexity and the coverage, CRAP, duplicates and mutation results the
other snapshots hold, its mutation results stale exactly when mutation
check calls them stale. The repository is named by its git remote origin's
repository name, or by its folder's without one. Every file of the project
is read, whatever itos-cc.yaml's exclude says. The file is sorted and holds
no time, so an unchanged project writes it byte for byte again.

--show-file PATH reports one file of that graph, which is still written
whole, to ask before changing it: PATH is from the project root, ./ allowed.
The report holds its module, layer, level and component, the levels and
components it may depend on ("any" without a limit), and its module's direct
dependencies, direct dependents and all dependents, imports and HTTP edges
together. A file takes its module's level and component. A module may depend
on its own level and those above it, on its own component and those its allow
lists, and on any unlevelled module. A path no graphed source is at, such as a
file not written yet, has no module and takes the level and component it
matches. Only the file's own findings fail: no level holding it, when levels
are declared, and its module's dependencies against the levels or the allow;
with graph.baseline, the comparison is cut down to the new cycles its module
is in and its own new dependencies against the levels.

itos-cc.yaml's graph.levels lists architectural levels from the highest
(policy) to the lowest (details), each with a name and paths, doublestar
globs from the project root: graph.levels: [{name: domain, paths:
["internal/**/domain/**"]}, {name: adapters, paths: ["internal/**/adapters/**"]}].
A file takes the first level whose glob matches it, and a module that of its
first file with one. An edge from a module at a higher level to one at a
lower level, against the Dependency Rule, is marked in graph.json with
"against_levels", and listed in the report. An
edge with an unlevelled end, or within one level, is not marked.

itos-cc.yaml's graph.components lists components, each with a name of its
own, paths as a level's and optionally allow, the names of the components it
may depend on: graph.components: [{name: shop/orders, paths:
["internal/orders/**"], allow: [shop/money]}, {name: shop/money, paths:
["internal/money/**"], allow: []}]. A module belongs to the first component
matching its first matched file, whatever its level; one none matches is in no
component. Without allow a component may depend on any, with [] on none but
itself. The report lists each component's modules and each dependency between
two, imports and HTTP edges together, once each, marking "(against policy)"
those allow leaves out; graph.json, /api/graph and --json hold them as
"components", each {"name", "modules", "depends_on"}, and
"against_components", each {"from", "to"}, left out when there is none. A
dependency against policy is a finding, and graph.baseline does not compare
it. Without graph.components nothing names one.

With levels, the report also names the modules no level holds, by id, and the
levels that hold no file, in their order, one that earlier levels shadow
entirely included; graph.json, /api/graph and --json hold them as
"unassigned_modules" and "empty_levels", each left out when empty.

Declared levels are held: an edge against them, a module no level holds and a
level that holds no file are findings, and any finding exits 1 with
graph.violations, after graph.json and the whole report are written.
--report-only reports the same and succeeds. Without levels, an allow or a
baseline graph only measures, and succeeds.

graph.baseline names a saved graph.json by a path from the project root,
such as graph-base.json, a copy of an earlier .metrics/graph.json, read
before graph.json is written and never written. With it the report ends with
"compared with <baseline>", "new import cycles: N" and "new dependencies
against the levels: N", each listed. A cycle is new when an import between
two of its modules was in no cycle in the saved graph, so a removed import or
a split group is not; a dependency against the levels is new when the saved
graph marked no edge of its modules and kind. Modules are compared by their
ids less the repository's name. Then only what is new fails for those rules:
the cycles and dependencies the saved graph holds never do, while modules no
level holds and levels that hold no file still do. A baseline that is no
path from the project root, is graph.json itself, or is no readable version 1
graph is config.invalid, with nothing written.

Each module also holds "layer", computed from the dependencies with or
without levels: 0 for a module that depends on no other, else one above its
deepest direct dependency, the modules of a cycle sharing one; and "level",
the name of its declared level, or null. "rankings" lists every module by
"fan_in" (direct dependents), "fan_out" (direct dependencies),
"blast_radius" (all dependents) and "dependency_cone" (all dependencies),
each {"id", "count"}, the largest first and ties by id.

--rankings ends the report with the first five modules of each of the four,
fewer when fewer exist, by id with their counts, and --json then holds those
shortened lists as "rankings". graph.json holds every module either way. A
rank is a measurement, never a finding. --show-file reports one file alone,
so it cannot be used with --rankings.

A group of at least two modules that each reach the others through imports
is an import cycle. The report lists each, its members by id and the
imports to cut, "cut: from -> to" meaning every import of "to" in "from",
and graph.json, /api/graph and --json hold them as "cycles", each
{"modules", "cuts": [{"from", "to"}]}, left out when there is none. Taking
the cuts out leaves no cycle; they are not promised to be the fewest. HTTP
edges and external dependencies make no cycle. Without graph.baseline a
cycle is measured only: it is no finding, and fails nothing.`,
		JSON: `"repositories", "modules", "functions", "edges"; with --show-file, only those and "file" {"path", "module", "layer", "level", "component", "allowed_levels", "allowed_components" (null for any), "dependencies", "dependents", "transitive_dependents", and when it has them "unassigned_level", "against_levels", "against_components" {"from", "from_component", "to", "to_component"}, "comparison"}; otherwise, with graph.levels, "against_levels", "unassigned_modules" and "empty_levels", each left out when empty; with graph.components, "components" and "against_components", the latter left out when empty; "cycles", left out without one; "comparison" {"baseline", "new_cycles", "new_against_levels"}, only with graph.baseline; with --rankings, also "rankings" {"fan_in", "fan_out", "blast_radius", "dependency_cone"}, each a list of at most five {"id", "count"}`,
		Rules: []string{
			"flags.conflict    --rankings with --show-file: flag",
			"graph.violations  the graph does not hold to graph.levels or graph.components, or holds more than graph.baseline does",
		},
		Exits: []cli.Exit{
			{Code: 0, Meaning: "no finding, no levels, allow or baseline declared, or --report-only"},
			{Code: cli.CodeNo, Meaning: "a finding against graph.levels, graph.components or graph.baseline"},
			{Code: cli.CodeUsage, Meaning: "a usage error: a bad flag or an argument; or config.invalid: a graph.levels level with no name or no paths, or a path that is no pattern, a graph.components entry with no name or paths, a name declared twice, a path that is no pattern or an allow naming no component, or a graph.baseline that cannot be used"},
		},
		Examples: []string{
			"itos-cc graph",
			"itos-cc graph --json",
			"itos-cc graph --report-only",
			"itos-cc graph --rankings",
			"itos-cc graph --show-file internal/app/app.go",
		},
	}
}

// Handler is the graph command's application: the tree it finds and reads
// the project's files in, what surrounds them, the store of the project's
// snapshots, whose root is the project's and which the graph is written
// to, mutation's judgment, and Origin, the URL of the git remote origin of
// the repository at a root, "" for none. cmd gives each through Ports
// (NewHandler).
type Handler struct {
	Tree         selport.Tree
	Surroundings langport.Surroundings
	Store        snapport.Store
	Mutation     Mutation
	Origin       func(ctx context.Context, root string) string
	// Config is the text of itos-cc.yaml at a root, nil for no file; nil
	// for no levels to read.
	Config func(ctx context.Context, root string) ([]byte, error)
	// Baseline is the text of the saved graph at name, a path from root,
	// which is never the graph.json Handle writes, nor the same file.
	Baseline func(ctx context.Context, root, name string) ([]byte, error)
}

// Ports are what the graph command reaches the world through, which cmd's
// adapters give it: the tree, the surroundings and the snapshot store every
// command reads through, the Mutation port bound to mutation's judgment, or
// why it cannot be, and the URL of a repository's git remote origin.
type Ports interface {
	SelectionTree() selport.Tree
	LangSurroundings() langport.Surroundings
	SnapshotStore() snapport.Store
	GraphMutation() (Mutation, error)
	RepositoryOrigin(ctx context.Context, root string) string
	GraphConfig(ctx context.Context, root string) ([]byte, error)
	GraphBaseline(ctx context.Context, root, name string) ([]byte, error)
}

// NewHandler is the handler over p's ports; the Mutation port's failure is
// returned as p gave it.
func NewHandler(_ context.Context, p Ports) (Handler, error) {
	mutation, err := p.GraphMutation()
	if err != nil {
		return Handler{}, err
	}
	return Handler{Tree: p.SelectionTree(), Surroundings: p.LangSurroundings(), Store: p.SnapshotStore(), Mutation: mutation, Origin: p.RepositoryOrigin, Config: p.GraphConfig, Baseline: p.GraphBaseline}, nil
}

// Written is what Handle wrote: the counts of the graph's repositories,
// modules, functions and edges.
type Written struct {
	Repositories int `json:"repositories"`
	Modules      int `json:"modules"`
	Functions    int `json:"functions"`
	Edges        int `json:"edges"`
	// Against lists the edges that point from a higher level of
	// graph.levels to a lower one, none, and not written, without levels.
	Against []AgainstEdge `json:"against_levels,omitempty"`
	// Cycles lists the groups of modules that import each other, none, and
	// not written, without any. A cycle alone is no finding.
	Cycles []Cycle `json:"cycles,omitempty"`
	Gaps
	Grouping
	// Comparison is what is new against graph.baseline, nil, and not
	// written, without one.
	Comparison *Comparison `json:"comparison,omitempty"`
	// Rankings is the first leading modules of each ranking, nil, and not
	// written, unless asked for.
	Rankings *Rankings `json:"rankings,omitempty"`
	// File is the report on the one file asked for, nil, and not written,
	// otherwise. With it none of the lists above is set: they are the whole
	// project's.
	File *FileReport `json:"file,omitempty"`
}

// AgainstEdge is one edge that points from a higher level to a lower one:
// its two modules and the levels they are at.
type AgainstEdge struct {
	From      string `json:"from"`
	FromLevel string `json:"from_level"`
	To        string `json:"to"`
	ToLevel   string `json:"to_level"`
}

// againstOf is e, an edge marked against the levels, as the report lists it.
func againstOf(e Edge) AgainstEdge {
	return AgainstEdge{From: e.From, FromLevel: e.AgainstLevels.From, To: e.To, ToLevel: e.AgainstLevels.To}
}

// settings is what itos-cc.yaml at root declares for graph: its levels, its
// components and its baseline's name, "" for none, with the saved graph
// read.
func (h Handler) settings(ctx context.Context, root string) (levels []Level, components []Component, name string, base saved, err error) {
	if h.Config == nil {
		return nil, nil, "", base, nil
	}
	text, err := h.Config(ctx, root)
	if err != nil {
		return nil, nil, "", base, err
	}
	if levels, err = ParseLevels(text); err != nil {
		return nil, nil, "", base, err
	}
	if components, err = ParseComponents(text); err != nil {
		return nil, nil, "", base, err
	}
	if name, err = ParseBaseline(text); err != nil || name == "" {
		return levels, components, "", base, err
	}
	data, err := h.Baseline(ctx, root, name)
	if err == nil {
		base, err = parseSaved(data)
	}
	if err != nil {
		return nil, nil, "", base, invalidBaseline(name + " cannot be used: " + err.Error())
	}
	return levels, components, name, base, nil
}

// Handle builds the graph of the project whose root is the store's, under
// ctx, its repository named by its git remote origin (RepositoryName), and
// writes it to the store as graph.json, its version the snapshot format's.
// With show, a path from the root (shownPath) rather than "", Written reports
// that file alone, and else with ranked it holds the rankings' leaders. A saved graph graph.baseline names is read before that, and what is new
// against it is in Written. A failure to read the project stops it with nothing written; a failure
// to write returns the counts beside it.
func (h Handler) Handle(ctx context.Context, show string, ranked bool) (Written, error) {
	root, failure := h.Store.Root(ctx)
	if failure != nil {
		return Written{}, failure
	}
	name := RepositoryName(h.Origin(ctx, root), filepath.Base(root))
	levels, components, baseline, base, err := h.settings(ctx, root)
	if err != nil {
		return Written{}, err
	}
	b, err := NewBuilder([]string{root}, Reading{Tree: h.Tree, Surroundings: h.Surroundings, Store: func(string) snapport.Store { return h.Store },
		Mutation: h.Mutation, Top: func(string) string { return root }, Name: func(string) string { return name }, Levels: levels, Components: components})
	if err != nil {
		return Written{}, err
	}
	g, _, err := b.Build(ctx)
	if err != nil {
		return Written{}, err
	}
	g.Version = snapshot.Version
	written := Written{Edges: len(g.Edges), Cycles: g.Cycles, Gaps: g.Gaps, Grouping: g.Grouping}
	for _, e := range g.Edges {
		if e.AgainstLevels != nil {
			written.Against = append(written.Against, againstOf(e))
		}
	}
	if baseline != "" {
		written.Comparison = compare(baseline, base, g)
	}
	if ranked {
		written.Rankings = g.Rankings.leaders()
	}
	if show != "" {
		written = Written{Edges: written.Edges, File: report(g, show, levels, components, written.Comparison)}
	}
	for _, n := range g.Nodes {
		switch n.Kind {
		case "repo":
			written.Repositories++
		case "module":
			written.Modules++
		}
		written.Functions += len(n.Units)
	}
	if failure := h.Store.Write(ctx, "graph.json", g); failure != nil {
		return written, failure
	}
	return written, nil
}

// RepositoryName is the name of the repository whose git remote origin is
// url, as a forge names it: the last segment of its path, without .git;
// folder, its folder's name, when it has no remote or url names nothing.
func RepositoryName(url, folder string) string {
	name := strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(url), "/"), ".git")
	if i := strings.LastIndexAny(name, "/:\\"); i >= 0 {
		name = name[i+1:]
	}
	if name == "" {
		return folder
	}
	return name
}

// violations is the problem a run ends with when w holds a finding, none
// otherwise. With a baseline, only what is new against it counts of the
// edges against the levels and the cycles; without one every edge against
// the levels counts and no cycle does. A dependency against graph.components
// counts either way. Without levels, an allow or a baseline w holds none.
func (w Written) violations() []*cli.Problem {
	if w.File != nil {
		w = w.File.findings()
	}
	findings := len(w.UnassignedModules) + len(w.EmptyLevels)
	message := "the graph does not hold to graph.levels"
	fix := "Fix the dependencies or graph.levels in itos-cc.yaml, or run with --report-only."
	switch c := w.Comparison; {
	case c == nil:
		findings += len(w.Against)
	case len(c.NewCycles)+len(c.NewAgainst) > 0:
		findings += len(c.NewCycles) + len(c.NewAgainst)
		message = "the graph holds more than graph.baseline does"
		fix = "Remove the new import cycles and dependencies, save a new baseline to accept them, or run with --report-only."
	}
	if against := len(w.AgainstComponents); against > 0 {
		if findings == 0 {
			message = "the graph does not hold to graph.components"
			fix = "Fix the dependencies or graph.components in itos-cc.yaml, or run with --report-only."
		} else {
			message += ", and does not hold to graph.components"
			fix += " Fix those against graph.components or its allow lists too."
		}
		findings += against
	}
	if findings == 0 {
		return nil
	}
	return []*cli.Problem{cli.NewProblem(cli.CodeNo, "graph.violations", message, fix)}
}

// Run writes the graph through h with the context cmd made, and prints the
// line a person reads, or the object, or reports the failure it met, with
// the counts written before it in the object, and returns the exit code
// the UI gives it.
func (c CLI) Run(ctx context.Context, ui *cli.UI, h Handler) int {
	var show string
	if c.ShowFile != nil {
		var ok bool
		if show, ok = shownPath(*c.ShowFile); !ok {
			return ui.Emit(c.JSON, struct{}{}, []*cli.Problem{cli.NewProblem(cli.CodeUsage, "flags.value-invalid",
				fmt.Sprintf("--show-file needs a path from the project root, and was given %q", *c.ShowFile),
				"Give it a path such as internal/app/app.go.").With("flag", "--show-file").With("value", *c.ShowFile)})
		}
	}
	if c.ShowFile != nil && c.Rankings {
		return ui.Emit(c.JSON, struct{}{}, []*cli.Problem{cli.NewProblem(cli.CodeUsage, "flags.conflict",
			"--rankings and --show-file cannot be used together: --rankings ranks the whole project, and --show-file reports one file alone",
			"Run them apart.").With("flag", "--rankings")})
	}
	written, err := h.Handle(ctx, show, c.Rankings)
	if err != nil {
		return ui.Emit(c.JSON, written, ui.Problems(err))
	}
	switch {
	case c.JSON:
	case written.File != nil:
		writeFile(ui.Stdout, written.File)
	default:
		_, _ = fmt.Fprintf(ui.Stdout, "%d modules, %d functions and %d edges in .metrics/graph.json\n", written.Modules, written.Functions, written.Edges)
		if len(written.Against) > 0 {
			_, _ = fmt.Fprintf(ui.Stdout, "\ndependencies against the levels: %d, each from a higher level to a lower one\n", len(written.Against))
			writeAgainst(ui.Stdout, written.Against)
		}
		list(ui.Stdout, "modules no level holds", written.UnassignedModules)
		list(ui.Stdout, "levels that hold no file", written.EmptyLevels)
		listCycles(ui.Stdout, written.Cycles)
		listComponents(ui.Stdout, written.Grouping)
		if written.Comparison != nil {
			listComparison(ui.Stdout, written.Comparison)
		}
		if written.Rankings != nil {
			listRankings(ui.Stdout, written.Rankings)
		}
	}
	var problems []*cli.Problem
	if !c.ReportOnly {
		problems = written.violations()
	}
	return ui.Emit(c.JSON, written, problems)
}

// writeAgainst writes each edge against the levels on a line.
func writeAgainst(w io.Writer, edges []AgainstEdge) {
	for _, e := range edges {
		_, _ = fmt.Fprintf(w, "  %s (%s) -> %s (%s)\n", e.From, e.FromLevel, e.To, e.ToLevel)
	}
}

// listRankings writes each ranking of r that holds a module, a module and
// its count on a line.
func listRankings(w io.Writer, r *Rankings) {
	for _, l := range r.lists() {
		if len(*l.list) == 0 {
			continue
		}
		_, _ = fmt.Fprintf(w, "\ntop modules by %s:\n", l.name)
		for _, m := range *l.list {
			_, _ = fmt.Fprintf(w, "  %s %d\n", m.ID, m.Count)
		}
	}
}

// list writes names under heading and their count, nothing for none.
func list(w io.Writer, heading string, names []string) {
	if len(names) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "\n%s: %d\n", heading, len(names))
	for _, name := range names {
		_, _ = fmt.Fprintf(w, "  %s\n", name)
	}
}
