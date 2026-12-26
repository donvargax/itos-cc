// The steps of graph_command.feature: the architecture graph itos-cc graph
// writes as .metrics/graph.json, judged from the file it leaves, what it
// prints and, where a scenario compares them, what mutation check prints.
// Like every step here, they read the binary's output alone, never its
// code.
package features

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/cucumber/godog"
)

// graphFeature declares graph_command.feature's steps, graphSteps, which
// tools/bin/assemble lists in steps_gen.go.
var graphFeature = featureFile{Name: "graph_command.feature", Steps: graphSteps}

// The Go module graph_command.feature's scenarios run in: package app,
// whose Total calls app/store's Count and whose Empty calls nothing, and
// app's test, which kills every mutant of both.
const (
	graphModule = "module example.com/shop\n\ngo 1.22\n"
	graphApp    = "package app\n\nimport \"example.com/shop/app/store\"\n\n" +
		"func Total(n int) bool {\n\treturn store.Count(n) > 1\n}\n\n" +
		"func Empty(n int) bool {\n\treturn n == 0\n}\n"
	graphAppTest = "package app\n\nimport \"testing\"\n\n" +
		"func TestTotal(t *testing.T) {\n\tif !Total(2) || Total(1) {\n\t\tt.Fatal(\"Total\")\n\t}\n}\n\n" +
		"func TestEmpty(t *testing.T) {\n\tif !Empty(0) || Empty(1) {\n\t\tt.Fatal(\"Empty\")\n\t}\n}\n"
	graphStore = "package store\n\nfunc Count(n int) int {\n\treturn n\n}\n"
)

// graphState is one graph_command.feature scenario's state beside the
// world's.
type graphState struct {
	w *world
	// root is the folder the module is in, which itos-cc runs in: the
	// scratch folder, or a folder of the name a Given chose under it.
	root string
	// written is .metrics/graph.json as a run wrote it before the When.
	written string
	// served is what serve's /api/graph answered.
	served []byte
}

func graphSteps(sc *godog.ScenarioContext, w *world) {
	g := &graphState{w: w}
	sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
		*g = graphState{w: w}
		return ctx, nil
	})

	sc.Step(`^a Go module with the packages app and app/store, app importing app/store$`, func() error {
		g.root = w.dir
		return g.writeModule()
	})
	sc.Step(`^a Go module where a imports b and c, b and c import d, and e imports nothing$`, func() error {
		g.root = w.dir
		return g.writePackages(map[string][]string{"a/a.go": {"b", "c"}, "b/b.go": {"d"}, "c/c.go": {"d"}, "d/d.go": nil, "e/e.go": nil})
	})
	sc.Step(`^a Go module where x and y import each other and z, and w imports x in two files$`, func() error {
		g.root = w.dir
		return g.writePackages(map[string][]string{"w/w.go": {"x"}, "w/more.go": {"x"}, "x/x.go": {"y", "z"}, "y/y.go": {"x", "z"}, "z/z.go": nil})
	})
	sc.Step(`^in \.metrics/graph\.json the modules' layers and levels are:$`, g.layersAndLevels)
	sc.Step(`^\.metrics/graph\.json ranks the modules by (fan-in|blast radius|dependency cone) as "([^"]*)"$`, g.ranks)
	sc.Step(`^I request serve's graph$`, func(ctx context.Context) error {
		served, err := w.d.Graph(ctx, Run{Dir: g.root, Env: w.env()})
		g.served = served
		return err
	})
	sc.Step(`^serve's graph has the nodes, edges and rankings of \.metrics/graph\.json$`, g.servedAsWritten)
	sc.Step(`^its git remote origin is "([^"]*)" while its folder is named "([^"]*)"$`, g.remoteAndFolder)
	sc.Step(`^\.metrics/mutate holds a fresh snapshot for one function of app and a stale one for another$`, g.freshAndStale)
	sc.Step(`^"itos-cc graph" has written \.metrics/graph\.json$`, g.hasWritten)
	sc.Step(`^I run "itos-cc graph" again$`, func() error { return w.runWith(w.env(), "graph") })
	sc.Step(`^\.metrics/graph\.json holds "version": 1, nodes and edges$`, g.holdsVersionNodesAndEdges)
	sc.Step(`^in \.metrics/graph\.json the repository is a repo node, app and app/store are module nodes, and app imports app/store$`, g.repoModulesAndImport)
	sc.Step(`^in \.metrics/graph\.json the repo node is named "([^"]*)"$`, g.repoNamed)
	sc.Step(`^in \.metrics/graph\.json app/store is a module node$`, func() error {
		graph, repo, err := g.graph()
		if err != nil {
			return err
		}
		return graph.isModule(repo + "/app/store")
	})
	sc.Step(`^each function in \.metrics/graph\.json is marked stale exactly when "itos-cc mutation check" calls it stale$`, g.staleAsCheck)
	sc.Step(`^in \.metrics/graph\.json the edge from (\S+) to (\S+) is marked against the levels "([^"]*)" to "([^"]*)"$`, g.edgeMarked)
	sc.Step(`^in \.metrics/graph\.json the edge from (\S+) to (\S+) is not marked against the levels$`, g.edgeNotMarked)
	sc.Step(`^its report lists the dependency from (\S+) \(([^)]*)\) to (\S+) \(([^)]*)\)$`, g.reportLists)
	sc.Step(`^its report lists no dependency against the levels$`, func() error {
		if strings.Contains(w.stdout, "against the levels") {
			return fmt.Errorf("the report lists dependencies against the levels\n%s", w.report())
		}
		return nil
	})
	sc.Step(`^its report names the modules no level holds as "([^"]*)"$`, g.reportNamesUnassigned)
	sc.Step(`^its report names the levels that hold no file as "([^"]*)"$`, g.reportNamesEmpty)
	sc.Step(`^its report names no level that holds no file$`, func() error { return g.reportNamesEmpty("") })
	sc.Step(`^\.metrics/graph\.json names the unassigned modules "([^"]*)" and the empty levels "([^"]*)"$`, func(unassigned, empty string) error {
		text, err := g.read()
		if err != nil {
			return err
		}
		return g.gapsAre(text, unassigned, empty)
	})
	sc.Step(`^its object names the unassigned modules "([^"]*)" and the empty levels "([^"]*)"$`, func(unassigned, empty string) error {
		return g.gapsAre(w.stdout, unassigned, empty)
	})
	sc.Step(`^itos-cc\.yaml, if any, holds '([^']*)'$`, func(text string) error {
		if text == "" {
			return nil
		}
		return w.writeIn(g.root, "itos-cc.yaml", text+"\n")
	})
	sc.Step(`^its report and \.metrics/graph\.json are those of "itos-cc graph --report-only"$`, g.writtenAsReportOnly)
	sc.Step(`^its object is that of "itos-cc graph --report-only --json", but not ok and with the problem$`, g.objectAsReportOnly)
	sc.Step(`^\.metrics/graph\.json is byte for byte as it was$`, func() error {
		now, err := g.read()
		if err != nil {
			return err
		}
		if now != g.written {
			return fmt.Errorf(".metrics/graph.json changed:\n%s\nwas:\n%s\n%s", now, g.written, w.report())
		}
		return nil
	})
}

// reportOnly is what "itos-cc graph --report-only" prints in g.root with
// args, a run that must succeed.
func (g *graphState) reportOnly(args ...string) (string, error) {
	code, stdout, stderr, err := g.w.capture(g.root, g.w.env(), append([]string{"graph", "--report-only"}, args...)...)
	if err != nil {
		return "", err
	}
	if code != 0 {
		return "", fmt.Errorf("itos-cc graph --report-only %v exited %d\n%s%s", args, code, stdout, stderr)
	}
	return stdout, nil
}

// writtenAsReportOnly is whether the last run printed and wrote what a
// --report-only run does.
func (g *graphState) writtenAsReportOnly() error {
	written, err := g.read()
	if err != nil {
		return err
	}
	report, err := g.reportOnly()
	if err != nil {
		return err
	}
	if g.w.stdout != report {
		return fmt.Errorf("the report is not the --report-only run's:\n%s\n%s", report, g.w.report())
	}
	only, err := g.read()
	if err != nil {
		return err
	}
	if written != only {
		return fmt.Errorf(".metrics/graph.json is\n%s\nnot the --report-only run's\n%s", written, only)
	}
	return nil
}

// objectAsReportOnly is whether the object printed is the --report-only
// run's but for "ok", false, and "problems".
func (g *graphState) objectAsReportOnly() error {
	text, err := g.reportOnly("--json")
	if err != nil {
		return err
	}
	var got, want map[string]any
	if err := json.Unmarshal([]byte(text), &want); err != nil {
		return fmt.Errorf("--report-only printed no object: %v\n%s", err, text)
	}
	if err := json.Unmarshal([]byte(g.w.stdout), &got); err != nil {
		return fmt.Errorf("no object: %v\n%s", err, g.w.report())
	}
	if got["ok"] != false || got["problems"] == nil {
		return fmt.Errorf("the object is ok, or has no problem\n%s", g.w.report())
	}
	delete(got, "problems")
	got["ok"] = true
	if !reflect.DeepEqual(got, want) {
		return fmt.Errorf("the object is not the --report-only run's:\n%s\n%s", text, g.w.report())
	}
	return nil
}

// gapHeadings are the report's headings of what graph.levels does not cover.
const (
	unassignedHeading  = "modules no level holds: "
	emptyLevelsHeading = "levels that hold no file: "
)

// listedUnder is the indented lines under the report's line starting with
// heading, nil when it holds no such line; the line's count must be theirs.
func (g *graphState) listedUnder(heading string) ([]string, error) {
	lines := strings.Split(g.w.stdout, "\n")
	for i, line := range lines {
		count, ok := strings.CutPrefix(line, heading)
		if !ok {
			continue
		}
		listed := []string{}
		for _, entry := range lines[i+1:] {
			if !strings.HasPrefix(entry, "  ") {
				break
			}
			listed = append(listed, strings.TrimSpace(entry))
		}
		if count != strconv.Itoa(len(listed)) {
			return nil, fmt.Errorf("%q counts %s, and lists %d\n%s", heading, count, len(listed), g.w.report())
		}
		return listed, nil
	}
	return nil, nil
}

func (g *graphState) reportNamesUnassigned(want string) error {
	_, repo, err := g.graph()
	if err != nil {
		return err
	}
	got, err := g.listedUnder(unassignedHeading)
	if err != nil {
		return err
	}
	if !slices.Equal(got, underRepo(repo, want)) {
		return fmt.Errorf("the report names the unassigned modules %q, not %q of %s\n%s", got, want, repo, g.w.report())
	}
	return nil
}

func (g *graphState) reportNamesEmpty(want string) error {
	got, err := g.listedUnder(emptyLevelsHeading)
	if err != nil {
		return err
	}
	if strings.Join(got, ", ") != want {
		return fmt.Errorf("the report names the empty levels %q, not %q\n%s", got, want, g.w.report())
	}
	return nil
}

// underRepo is each of the comma-separated modules as its id in repo.
func underRepo(repo, modules string) []string {
	var ids []string
	for _, m := range strings.Split(modules, ", ") {
		if m != "" {
			ids = append(ids, repo+"/"+m)
		}
	}
	return ids
}

// gapsAre is whether text, a JSON object, holds the lists
// "unassigned_modules" and "empty_levels" as wanted, a key left out exactly
// when its list is "".
func (g *graphState) gapsAre(text, unassigned, empty string) error {
	_, repo, err := g.graph()
	if err != nil {
		return err
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &object); err != nil {
		return fmt.Errorf("no JSON object: %v\n%s", err, text)
	}
	var levels []string
	if empty != "" {
		levels = strings.Split(empty, ", ")
	}
	for key, want := range map[string][]string{"unassigned_modules": underRepo(repo, unassigned), "empty_levels": levels} {
		raw, held := object[key]
		if held != (want != nil) {
			return fmt.Errorf("%q is held: %v, wanted %q\n%s", key, held, want, text)
		}
		var got []string
		if held {
			if err := json.Unmarshal(raw, &got); err != nil {
				return fmt.Errorf("%q is no list of names: %v\n%s", key, err, text)
			}
		}
		if !slices.Equal(got, want) {
			return fmt.Errorf("%q is %q, not %q\n%s", key, got, want, text)
		}
	}
	return nil
}

// writeModule writes the module in g.root.
func (g *graphState) writeModule() error {
	for name, text := range map[string]string{"go.mod": graphModule, "app/app.go": graphApp, "app/app_test.go": graphAppTest, "app/store/store.go": graphStore} {
		if err := g.w.writeIn(g.root, name, text); err != nil {
			return err
		}
	}
	return nil
}

// writePackages writes a module of one package for each file's folder, each
// file importing the packages listed for it, which graph only reads: an
// import cycle is as good to it as any other.
func (g *graphState) writePackages(files map[string][]string) error {
	if err := g.w.writeIn(g.root, "go.mod", graphModule); err != nil {
		return err
	}
	for name, imports := range files {
		text := "package " + path.Dir(name) + "\n"
		for _, to := range imports {
			text += "\nimport _ \"example.com/shop/" + to + "\"\n"
		}
		if err := g.w.writeIn(g.root, name, text); err != nil {
			return err
		}
	}
	return nil
}

// layersAndLevels compares each module of the table with the "layer" and
// "level" its node holds, "-" for a level that is null. Both keys must be
// there, and no other module or kind of node may hold either.
func (g *graphState) layersAndLevels(table *godog.Table) error {
	_, repo, err := g.graph()
	if err != nil {
		return err
	}
	text, err := g.read()
	if err != nil {
		return err
	}
	var graph struct {
		Nodes []map[string]any `json:"nodes"`
	}
	if err := json.Unmarshal([]byte(text), &graph); err != nil {
		return fmt.Errorf(".metrics/graph.json is no graph: %v\n%s", err, text)
	}
	var want, got []string
	for _, row := range table.Rows[1:] {
		level := strconv.Quote(row.Cells[2].Value)
		if row.Cells[2].Value == "-" {
			level = "null"
		}
		want = append(want, fmt.Sprintf("%s/%s layer %s level %s", repo, row.Cells[0].Value, row.Cells[1].Value, level))
	}
	for _, n := range graph.Nodes {
		layer, hasLayer := n["layer"]
		level, hasLevel := n["level"]
		if n["kind"] != "module" && !hasLayer && !hasLevel {
			continue
		}
		if !hasLayer || !hasLevel {
			return fmt.Errorf("the node %v holds no \"layer\" and \"level\":\n%s", n["id"], text)
		}
		name, err := json.Marshal(level)
		if err != nil {
			return err
		}
		got = append(got, fmt.Sprintf("%v layer %v level %s", n["id"], layer, name))
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		return fmt.Errorf("the modules are\n%s\nnot\n%s\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"), text)
	}
	return nil
}

// ranks is whether the ranking's entries, in their order, are want, each a
// module and its count.
func (g *graphState) ranks(ranking, want string) error {
	_, repo, err := g.graph()
	if err != nil {
		return err
	}
	text, err := g.read()
	if err != nil {
		return err
	}
	var graph struct {
		Rankings map[string][]struct {
			ID    string `json:"id"`
			Count *int   `json:"count"`
		} `json:"rankings"`
	}
	if err := json.Unmarshal([]byte(text), &graph); err != nil {
		return fmt.Errorf(".metrics/graph.json is no graph: %v\n%s", err, text)
	}
	key := map[string]string{"fan-in": "fan_in", "blast radius": "blast_radius", "dependency cone": "dependency_cone"}[ranking]
	var got []string
	for _, e := range graph.Rankings[key] {
		if e.Count == nil {
			return fmt.Errorf("the %s entry of %s holds no \"count\":\n%s", key, e.ID, text)
		}
		got = append(got, fmt.Sprintf("%s %d", strings.TrimPrefix(e.ID, repo+"/"), *e.Count))
	}
	if strings.Join(got, ", ") != want {
		return fmt.Errorf("rankings.%s is %q, not %q:\n%s", key, strings.Join(got, ", "), want, text)
	}
	return nil
}

// servedAsWritten compares what serve sent with the written file, all but
// "version", which serve counts its rebuilds with.
func (g *graphState) servedAsWritten() error {
	text, err := g.read()
	if err != nil {
		return err
	}
	var served, written map[string]any
	if err := json.Unmarshal(g.served, &served); err != nil {
		return fmt.Errorf("serve's graph is no graph: %v\n%s", err, g.served)
	}
	if err := json.Unmarshal([]byte(text), &written); err != nil {
		return fmt.Errorf(".metrics/graph.json is no graph: %v\n%s", err, text)
	}
	delete(served, "version")
	delete(written, "version")
	if !reflect.DeepEqual(served, written) {
		return fmt.Errorf("serve's graph is\n%s\nnot the written\n%s", g.served, text)
	}
	return nil
}

// remoteAndFolder writes the module again in a folder named folder under
// the scratch folder, makes it a git repository whose remote origin is url,
// and has itos-cc run there.
func (g *graphState) remoteAndFolder(url, folder string) error {
	g.root = filepath.Join(g.w.dir, folder)
	if err := g.writeModule(); err != nil {
		return err
	}
	for _, args := range [][]string{{"init", "-q"}, {"config", "maintenance.auto", "false"}, {"config", "gc.auto", "0"}, {"config", "remote.origin.url", url}} {
		if err := g.w.d.Git(g.root, args...); err != nil {
			return err
		}
	}
	g.w.runIn = g.root
	return nil
}

// freshAndStale has mutation run record every function of app/app.go,
// with the tests declared to kill every mutant, then changes Empty, so its
// results are stale while Total's stay fresh.
func (g *graphState) freshAndStale() error {
	report := "SF:app/app.go\n"
	for i, line := range strings.Split(graphApp, "\n") {
		if strings.Contains(line, "return ") {
			report += fmt.Sprintf("DA:%d,1\n", i+1)
		}
	}
	report += "end_of_record\n"
	if err := g.w.d.Coverage(g.root, Coverage{Language: "go", Report: report}); err != nil {
		return err
	}
	if err := g.w.d.Tests(g.root, Tests{Language: "go", Command: "go test -count=1 -failfast ./app"}); err != nil {
		return err
	}
	if err := g.w.runEnv(g.root, g.w.env(), "mutation", "run", "app/app.go", "--no-annotate", "--json"); err != nil {
		return err
	}
	if _, err := g.w.readIn(g.root, ".metrics/mutate/app/app.go.json"); err != nil {
		return fmt.Errorf("mutation run recorded no snapshot of app/app.go: %v\n%s", err, g.w.report())
	}
	return g.w.writeIn(g.root, "app/app.go", strings.Replace(graphApp, "return n == 0", "return 0 == n", 1))
}

// hasWritten runs itos-cc graph, which must exit 0, and keeps the file it
// writes.
func (g *graphState) hasWritten() error {
	if err := g.w.runWith(g.w.env(), "graph"); err != nil {
		return err
	}
	if err := g.w.exitsWith(0); err != nil {
		return err
	}
	written, err := g.read()
	g.written = written
	return err
}

// read is .metrics/graph.json as it is now.
func (g *graphState) read() (string, error) {
	data, err := g.w.readIn(g.root, ".metrics/graph.json")
	if err != nil {
		return "", fmt.Errorf("no .metrics/graph.json: %v\n%s", err, g.w.report())
	}
	return string(data), nil
}

// writtenGraph is .metrics/graph.json as a viewer reads it.
type writtenGraph struct {
	Version *int          `json:"version"`
	Nodes   []writtenNode `json:"nodes"`
	Edges   []struct {
		From          string `json:"from"`
		To            string `json:"to"`
		Kind          string `json:"kind"`
		AgainstLevels *struct {
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"against_levels"`
	} `json:"edges"`
}

// writtenNode is a node of the written graph.
type writtenNode struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Units []struct {
		Name      string `json:"name"`
		Namespace string `json:"namespace"`
		File      string `json:"file"`
		Stale     bool   `json:"stale"`
	} `json:"units"`
}

// graph is the written graph and its repository node's id.
func (g *graphState) graph() (writtenGraph, string, error) {
	text, err := g.read()
	if err != nil {
		return writtenGraph{}, "", err
	}
	var graph writtenGraph
	if err := json.Unmarshal([]byte(text), &graph); err != nil {
		return writtenGraph{}, "", fmt.Errorf(".metrics/graph.json is no graph: %v\n%s", err, text)
	}
	var repos []string
	for _, n := range graph.Nodes {
		if n.Kind == "repo" {
			repos = append(repos, n.ID)
		}
	}
	if len(repos) != 1 {
		return graph, "", fmt.Errorf(".metrics/graph.json holds the repository nodes %v, not one\n%s", repos, text)
	}
	return graph, repos[0], nil
}

// node is the node id of graph, nil for none.
func (graph writtenGraph) node(id string) *writtenNode {
	for i := range graph.Nodes {
		if graph.Nodes[i].ID == id {
			return &graph.Nodes[i]
		}
	}
	return nil
}

// isModule is whether id is a module node of graph.
func (graph writtenGraph) isModule(id string) error {
	if n := graph.node(id); n == nil || n.Kind != "module" {
		return fmt.Errorf("%s is no module node of .metrics/graph.json: %+v", id, n)
	}
	return nil
}

func (g *graphState) holdsVersionNodesAndEdges() error {
	text, err := g.read()
	if err != nil {
		return err
	}
	var graph struct {
		Version *int             `json:"version"`
		Nodes   []map[string]any `json:"nodes"`
		Edges   []map[string]any `json:"edges"`
	}
	if err := json.Unmarshal([]byte(text), &graph); err != nil {
		return fmt.Errorf(".metrics/graph.json is no graph: %v\n%s", err, text)
	}
	if graph.Version == nil || *graph.Version != 1 || len(graph.Nodes) == 0 || graph.Edges == nil {
		return fmt.Errorf(".metrics/graph.json holds no \"version\": 1, nodes and edges:\n%s", text)
	}
	return nil
}

func (g *graphState) repoModulesAndImport() error {
	graph, repo, err := g.graph()
	if err != nil {
		return err
	}
	for _, module := range []string{repo + "/app", repo + "/app/store"} {
		if err := graph.isModule(module); err != nil {
			return err
		}
	}
	for _, e := range graph.Edges {
		if e.From == repo+"/app" && e.To == repo+"/app/store" && e.Kind == "import" {
			return nil
		}
	}
	return fmt.Errorf("no import edge from %s/app to %s/app/store: %+v", repo, repo, graph.Edges)
}

func (g *graphState) repoNamed(name string) error {
	graph, repo, err := g.graph()
	if err != nil {
		return err
	}
	if n := graph.node(repo); repo != name || n.Label != name {
		return fmt.Errorf("the repo node is %s, labelled %s, not %s", repo, n.Label, name)
	}
	return nil
}

// staleAsCheck compares the graph's functions with what mutation check
// calls each, over every source of the module: a function check calls
// stale is stale in the graph and every other is not, and the scenario's
// Given left at least one of each.
func (g *graphState) staleAsCheck() error {
	graph, _, err := g.graph()
	if err != nil {
		return err
	}
	inGraph := map[string]bool{}
	for _, n := range graph.Nodes {
		for _, u := range n.Units {
			inGraph[u.Namespace+"#"+u.Name] = u.Stale
		}
	}
	code, stdout, _, err := g.w.capture(g.root, g.w.env(), "mutation", "check", "app/app.go", "app/store/store.go", "--json")
	if err != nil {
		return err
	}
	var check struct {
		Files []struct {
			Functions []struct {
				Function string `json:"function"`
				State    string `json:"state"`
			} `json:"functions"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(stdout), &check); err != nil {
		return fmt.Errorf("mutation check printed no object (exit %d): %v\n%s", code, err, stdout)
	}
	states := map[string]string{}
	for _, f := range check.Files {
		for _, fn := range f.Functions {
			states[fn.Function] = fn.State
		}
	}
	seen := map[string]bool{}
	for function, state := range states {
		seen[state] = true
		stale, ok := inGraph[function]
		if !ok {
			return fmt.Errorf("mutation check judges %s, which .metrics/graph.json does not hold: %v", function, inGraph)
		}
		if stale != (state == "stale") {
			return fmt.Errorf("%s: stale=%v in .metrics/graph.json, %q to mutation check", function, stale, state)
		}
	}
	if !seen["stale"] || !seen["fresh"] {
		return fmt.Errorf("mutation check calls the functions %v, not one fresh and one stale\n%s", states, stdout)
	}
	return nil
}

// edgeMarked is whether the import edge from module from to module to, the
// repository's own, is marked as pointing from level from to level to.
func (g *graphState) edgeMarked(from, to, fromLevel, toLevel string) error {
	graph, repo, err := g.graph()
	if err != nil {
		return err
	}
	for _, e := range graph.Edges {
		if e.From == repo+"/"+from && e.To == repo+"/"+to && e.Kind == "import" {
			if e.AgainstLevels == nil || e.AgainstLevels.From != fromLevel || e.AgainstLevels.To != toLevel {
				return fmt.Errorf("the edge from %s to %s is marked %+v, not from %s to %s\n%s", from, to, e.AgainstLevels, fromLevel, toLevel, g.w.report())
			}
			return nil
		}
	}
	return fmt.Errorf("no import edge from %s to %s: %+v", from, to, graph.Edges)
}

// edgeNotMarked is whether the import edge from module from to module to
// carries no mark.
func (g *graphState) edgeNotMarked(from, to string) error {
	graph, repo, err := g.graph()
	if err != nil {
		return err
	}
	for _, e := range graph.Edges {
		if e.From == repo+"/"+from && e.To == repo+"/"+to && e.Kind == "import" {
			if e.AgainstLevels != nil {
				return fmt.Errorf("the edge from %s to %s is marked %+v\n%s", from, to, *e.AgainstLevels, g.w.report())
			}
			return nil
		}
	}
	return fmt.Errorf("no import edge from %s to %s: %+v", from, to, graph.Edges)
}

// reportLists is whether what graph printed lists a dependency from module
// from, at level fromLevel, to module to, at toLevel, as a line of its own.
func (g *graphState) reportLists(from, fromLevel, to, toLevel string) error {
	_, repo, err := g.graph()
	if err != nil {
		return err
	}
	want := fmt.Sprintf("%s/%s (%s) -> %s/%s (%s)", repo, from, fromLevel, repo, to, toLevel)
	for _, line := range strings.Split(g.w.stdout, "\n") {
		if strings.TrimSpace(line) == want {
			return nil
		}
	}
	return fmt.Errorf("the report holds no line %q\n%s", want, g.w.report())
}
