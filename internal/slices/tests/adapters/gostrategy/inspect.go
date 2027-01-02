// Package gostrategy is tests strategy's Go adapter: Inspector reads a Go
// module's facts from its sources and declarations through the slice's Files
// (scenario harness, domain lint rule, ports, contracts and tests), parsing
// and never running them, and Measurer measures its two coverage figures with
// the go tool. What it recognizes, and what it does not, is Limits.
package gostrategy

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	gherkin "github.com/cucumber/gherkin/go/v42"
	messages "github.com/cucumber/messages/go/v34"
	"go.yaml.in/yaml/v4"

	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// Inspector reads a Go project's facts.
type Inspector struct{}

var _ domain.Inspector = Inspector{}

// Limits are what reading the code cannot tell.
var Limits = []string{
	"drivers are test functions holding a godog.TestSuite; a binary driver is one whose folder's functions it calls run go build, so one that runs a prebuilt binary only reads as in process",
	"which feature files and tags a driver passes godog is read from @binary-only, @in-process-only, @wip and Deferred alone; a skip at run time is seen only in the observed counts",
	"properties are recognized by rapid, testing/quick, gopter and fuzz targets called in the test or its folder's helpers; a fixed regression by its name",
	"a contract is an exported ...Contract function; the fake's run is one in a porttest folder or named Memory or Fake, every other the adapter's",
	"a written reason is a doc comment on the test, which is not judged",
}

// goFile is a parsed Go file.
type goFile struct {
	name, dir string
	ast       *ast.File
	imports   map[string]string // the name a file uses, to the import path
}

// module is what Inspect reads the facts from.
type module struct {
	fset   *token.FileSet
	module string
	files  []goFile
	funcs  map[string]map[string]funcIn // by folder, then name
	types  map[string]map[string]typeIn
}

type funcIn struct {
	file goFile
	decl *ast.FuncDecl
}

type typeIn struct {
	file goFile
	spec *ast.TypeSpec
}

// Inspect reads the facts of the module at files' root.
func (Inspector) Inspect(ctx context.Context, files domain.Files) (domain.Facts, error) {
	facts := domain.Facts{Deferred: map[string]string{}, Limits: slices.Clone(Limits)}
	names, err := files.List(ctx, "")
	if err != nil {
		return facts, err
	}
	read := func(name string) ([]byte, bool, error) { return files.Read(ctx, name) }
	p, err := parse(names, read, &facts)
	if err != nil {
		return facts, err
	}
	facts.Module = p.module
	declared, err := declarations(read, &facts)
	if err != nil {
		return facts, err
	}
	if err := rows(names, read, declared.root, &facts); err != nil {
		return facts, err
	}
	p.tests(declared, &facts)
	p.domain(declared.domainGlobs, &facts)
	p.contracts(&facts)
	p.deferred(&facts)
	return facts, nil
}

// parse reads go.mod and every Go file of the module, leaving out the folders
// of a module of their own.
func parse(names []string, read func(string) ([]byte, bool, error), facts *domain.Facts) (*module, error) {
	p := &module{fset: token.NewFileSet(), funcs: map[string]map[string]funcIn{}, types: map[string]map[string]typeIn{}}
	mod, found, err := read("go.mod")
	if err != nil {
		return nil, err
	}
	if found {
		for _, line := range strings.Split(string(mod), "\n") {
			if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
				p.module = strings.Trim(strings.TrimSpace(rest), `"`)
			}
		}
	}
	var other []string
	for _, name := range names {
		if path.Base(name) == "go.mod" && name != "go.mod" {
			other = append(other, path.Dir(name)+"/")
		}
	}
	for _, name := range names {
		if path.Ext(name) != ".go" || slices.ContainsFunc(other, func(d string) bool { return strings.HasPrefix(name, d) }) {
			continue
		}
		text, found, err := read(name)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		f, err := parser.ParseFile(p.fset, name, text, parser.ParseComments)
		if err != nil {
			facts.Limits = append(facts.Limits, name+" does not parse, so what it holds is not counted")
			continue
		}
		file := goFile{name: name, dir: path.Dir(name), ast: f, imports: map[string]string{}}
		for _, spec := range f.Imports {
			at, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			as := importName(at)
			if spec.Name != nil {
				as = spec.Name.Name
			}
			file.imports[as] = at
		}
		p.add(file)
	}
	return p, nil
}

// importName is the name a package is used by when an import names none.
func importName(at string) string {
	base := path.Base(at)
	if len(base) > 1 && base[0] == 'v' {
		if _, err := strconv.Atoi(base[1:]); err == nil {
			base = path.Base(path.Dir(at))
		}
	}
	return base
}

func (p *module) add(file goFile) {
	p.files = append(p.files, file)
	if p.funcs[file.dir] == nil {
		p.funcs[file.dir], p.types[file.dir] = map[string]funcIn{}, map[string]typeIn{}
	}
	for _, decl := range file.ast.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				p.funcs[file.dir][d.Name.Name] = funcIn{file, d}
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				if t, ok := spec.(*ast.TypeSpec); ok {
					p.types[file.dir][t.Name.Name] = typeIn{file, t}
				}
			}
		}
	}
}

// dirOf is the folder of the module's package at import path at, ok false for
// a package of another module.
func (p *module) dirOf(at string) (string, bool) {
	if at == p.module {
		return ".", true
	}
	rest, ok := strings.CutPrefix(at, p.module+"/")
	return rest, ok && p.module != ""
}

// reach is fn and the functions of its folder it calls, directly or not.
func (p *module) reach(fn funcIn) []funcIn {
	seen := map[string]bool{fn.decl.Name.Name: true}
	out := []funcIn{fn}
	for i := 0; i < len(out); i++ {
		ast.Inspect(out[i].decl, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if id, ok := call.Fun.(*ast.Ident); ok {
					if next, ok := p.funcs[fn.file.dir][id.Name]; ok && !seen[id.Name] {
						seen[id.Name] = true
						out = append(out, next)
					}
				}
			}
			return true
		})
	}
	return out
}

// declared is what the project's configuration says.
type declared struct {
	root        string // the feature folder
	packages    []string
	run         *regexp.Regexp
	domainGlobs []string
}

// declarations reads itos.yaml's scenario tests, itos-cc.yaml's coverage keys
// and the domain rules of the golangci configuration.
func declarations(read func(string) ([]byte, bool, error), facts *domain.Facts) (declared, error) {
	d := declared{root: "features"}
	decode := func(name string, into any) (bool, error) {
		text, found, err := read(name)
		if err != nil || !found {
			return false, err
		}
		if err := yaml.Unmarshal(text, into); err != nil { //nolint:forbidigo // another tool's configuration
			facts.Limits = append(facts.Limits, name+" does not parse, so it declares nothing here")
			return false, nil
		}
		return true, nil
	}
	var itos struct {
		Tests struct {
			Scenario struct {
				Root string `yaml:"root"`
				Run  struct {
					Whole string `yaml:"whole"`
				} `yaml:"run"`
			} `yaml:"scenario"`
		} `yaml:"tests"`
	}
	if _, err := decode("itos.yaml", &itos); err != nil {
		return d, err
	}
	if root := itos.Tests.Scenario.Root; root != "" {
		d.root = path.Clean(root)
	}
	words := strings.Fields(itos.Tests.Scenario.Run.Whole)
	for i, word := range words {
		word = strings.Trim(word, `'"`)
		switch {
		case word == "." || strings.HasPrefix(word, "./"):
			d.packages = append(d.packages, path.Clean(word))
		case word == "-run" && i+1 < len(words):
			d.run, _ = regexp.Compile(strings.Trim(words[i+1], `'"`))
		case strings.HasPrefix(word, "-run="):
			d.run, _ = regexp.Compile(strings.Trim(word[len("-run="):], `'"`))
		}
	}
	var cc struct {
		Coverage struct {
			ScenarioCommand string   `yaml:"scenario_command"`
			Binaries        []string `yaml:"binaries"`
		} `yaml:"coverage"`
	}
	if _, err := decode("itos-cc.yaml", &cc); err != nil {
		return d, err
	}
	facts.ScenarioCommand, facts.Binaries = cc.Coverage.ScenarioCommand, cc.Coverage.Binaries
	type rules struct {
		Depguard struct {
			Rules map[string]struct {
				Files []string `yaml:"files"`
			} `yaml:"rules"`
		} `yaml:"depguard"`
	}
	for _, name := range []string{".golangci.yml", ".golangci.yaml"} {
		var lint struct {
			Linters struct {
				Settings rules `yaml:"settings"`
			} `yaml:"linters"`
			Old rules `yaml:"linters-settings"`
		}
		if _, err := decode(name, &lint); err != nil {
			return d, err
		}
		for _, set := range []rules{lint.Linters.Settings, lint.Old} {
			for rule, r := range set.Depguard.Rules {
				if !strings.HasPrefix(rule, "domain") {
					continue
				}
				for _, glob := range r.Files {
					if !strings.HasPrefix(glob, "!") && !strings.HasPrefix(glob, "$") {
						d.domainGlobs = append(d.domainGlobs, glob)
					}
				}
			}
		}
	}
	slices.Sort(d.domainGlobs)
	return d, nil
}

// rows reads the live example rows of the feature files under root, each with
// every tag it inherits.
func rows(names []string, read func(string) ([]byte, bool, error), root string, facts *domain.Facts) error {
	found := false
	for _, name := range names {
		if path.Ext(name) != ".feature" || !strings.HasPrefix(name, root+"/") {
			continue
		}
		found = true
		text, ok, err := read(name)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		id := 0
		newID := func() string { id++; return strconv.Itoa(id) }
		doc, err := gherkin.ParseGherkinDocument(strings.NewReader(string(text)), newID)
		if err != nil {
			facts.Limits = append(facts.Limits, name+" does not parse, so its scenarios are not counted")
			continue
		}
		lines := scenarioLines(doc)
		for _, pickle := range gherkin.Pickles(*doc, name, newID) {
			row := domain.Row{File: name, Name: pickle.Name}
			for _, tag := range pickle.Tags {
				row.Tags = append(row.Tags, tag.Name)
				if row.ID == "" && strings.HasPrefix(tag.Name, "@ID-") {
					row.ID = tag.Name
				}
			}
			if len(pickle.AstNodeIds) > 0 {
				row.Line = lines[pickle.AstNodeIds[0]]
			}
			if !slices.Contains(row.Tags, "@wip") {
				facts.Rows = append(facts.Rows, row)
			}
		}
	}
	if !found {
		facts.Limits = append(facts.Limits, "no feature file under "+root)
	}
	return nil
}

// scenarioLines is each scenario's line, by its node's id.
func scenarioLines(doc *messages.GherkinDocument) map[string]int {
	lines := map[string]int{}
	if doc.Feature == nil {
		return lines
	}
	add := func(s *messages.Scenario) {
		if s != nil {
			lines[s.Id] = int(s.Location.Line)
		}
	}
	for _, child := range doc.Feature.Children {
		add(child.Scenario)
		if child.Rule != nil {
			for _, c := range child.Rule.Children {
				add(c.Scenario)
			}
		}
	}
	return lines
}

// matches is whether the folder dir is one of globs' files.
func matches(globs []string, dir string) bool {
	return slices.ContainsFunc(globs, func(glob string) bool {
		ok, _ := doublestar.Match(glob, path.Join(dir, "x.go"))
		if !ok {
			ok, _ = doublestar.Match(glob, "/"+path.Join(dir, "x.go"))
		}
		return ok
	})
}

// domain are the folders of the domain packages and the ports they and the
// port packages declare.
func (p *module) domain(globs []string, facts *domain.Facts) {
	seen := map[string]bool{}
	var portDirs []string
	for _, f := range p.files {
		if strings.HasSuffix(f.name, "_test.go") || seen[f.dir] {
			continue
		}
		seen[f.dir] = true
		parts := strings.Split(f.dir, "/")
		if slices.Contains(parts, "porttest") {
			continue
		}
		last := parts[len(parts)-1]
		if last == "port" || last == "ports" {
			portDirs = append(portDirs, f.dir)
			continue
		}
		if slices.Contains(parts, "domain") || matches(globs, f.dir) {
			facts.Domain = append(facts.Domain, f.dir)
			portDirs = append(portDirs, f.dir)
		}
	}
	slices.Sort(facts.Domain)
	slices.Sort(portDirs)
	for _, dir := range portDirs {
		for name, t := range p.types[dir] {
			face, ok := t.spec.Type.(*ast.InterfaceType)
			if ok && t.spec.Name.IsExported() && !strings.HasSuffix(t.file.name, "_test.go") && isPort(face) {
				facts.Ports = append(facts.Ports, domain.Port{Package: dir, Name: name})
			}
		}
	}
	slices.SortFunc(facts.Ports, func(a, b domain.Port) int { return strings.Compare(a.String(), b.String()) })
}

// isPort is whether an interface has methods an adapter can implement: at
// least one method or interface of its own, and no unexported method, which
// marks a sealed set.
func isPort(face *ast.InterfaceType) bool {
	found := false
	for _, m := range face.Methods.List {
		if len(m.Names) == 0 {
			if id, ok := m.Type.(*ast.Ident); !ok || id.Name != "error" {
				found = true
			}
			continue
		}
		if !m.Names[0].IsExported() {
			return false
		}
		found = true
	}
	return found
}

// deferred are the tags of a package-level Deferred.
func (p *module) deferred(facts *domain.Facts) {
	for _, f := range p.files {
		for _, decl := range f.ast.Decls {
			d, ok := decl.(*ast.GenDecl)
			if !ok || d.Tok != token.VAR {
				continue
			}
			for _, spec := range d.Specs {
				v, ok := spec.(*ast.ValueSpec)
				if !ok || len(v.Names) == 0 || v.Names[0].Name != "Deferred" || len(v.Values) != 1 {
					continue
				}
				lit, ok := v.Values[0].(*ast.CompositeLit)
				if !ok {
					continue
				}
				for _, element := range lit.Elts {
					if kv, ok := element.(*ast.KeyValueExpr); ok {
						element = kv.Key
					}
					if tag := text(element); strings.HasPrefix(tag, "@") {
						facts.Deferred[tag] = f.name
					}
				}
			}
		}
	}
}

// text is a string literal's value, "" for anything else.
func text(e ast.Expr) string {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	s, _ := strconv.Unquote(lit.Value)
	return s
}
