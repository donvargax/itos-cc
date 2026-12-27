package gostrategy

import (
	"go/ast"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

var (
	regressionName = regexp.MustCompile(`Regression|Counterexample|Shrunk`)
	fakeName       = regexp.MustCompile(`Memory|Fake`)
	optIn          = regexp.MustCompile(`^[A-Z0-9_]*_BINARY_DRIVER$`)
)

// isTest is whether decl is a test or fuzz function, as go test names them.
func isTest(file goFile, decl *ast.FuncDecl) bool {
	if !strings.HasSuffix(file.name, "_test.go") || decl.Recv != nil || decl.Type.Params.NumFields() != 1 {
		return false
	}
	name := decl.Name.Name
	for _, prefix := range []string{"Test", "Fuzz"} {
		rest, ok := strings.CutPrefix(name, prefix)
		if ok && name != "TestMain" && (rest == "" || !unicode.IsLower([]rune(rest)[0])) {
			return true
		}
	}
	return false
}

// body is what a test and the functions of its folder it calls do.
type body struct {
	property, stateful, contract, suite, goRun, build, defers bool
}

func (p *module) body(fns []funcIn) body {
	var b body
	for _, fn := range fns {
		from := func(e ast.Expr) (pkg, name string) {
			switch x := e.(type) {
			case *ast.Ident:
				return "", x.Name
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok {
					return fn.file.imports[id.Name], x.Sel.Name
				}
				return "", x.Sel.Name
			}
			return "", ""
		}
		ast.Inspect(fn.decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.BasicLit:
				b.build = b.build || text(x) == "build"
			case *ast.Ident:
				b.defers = b.defers || x.Name == "Deferred"
			case *ast.CompositeLit:
				if pkg, name := from(x.Type); name == "TestSuite" && strings.HasSuffix(pkg, "/godog") {
					b.suite = true
				}
			case *ast.CallExpr:
				pkg, name := from(x.Fun)
				switch {
				case pkg == "pgregory.net/rapid" && (name == "Check" || name == "MakeCheck" || name == "MakeFuzz"),
					pkg == "testing/quick" && (name == "Check" || name == "CheckEqual"),
					strings.Contains(pkg, "/gopter") && (name == "TestingRun" || name == "NewProperties"),
					name == "TestingRun":
					b.property = true
				case pkg == "os/exec" && (name == "Command" || name == "CommandContext"):
					b.goRun = b.goRun || slices.ContainsFunc(x.Args, func(a ast.Expr) bool { return text(a) == "go" })
				case strings.HasSuffix(name, "Contract"):
					b.contract = true
				}
				if pkg == "" && name == "Repeat" && len(x.Args) == 1 {
					b.stateful = true
				}
			}
			return true
		})
	}
	return b
}

// kind is the one kind a test is, by what it does first: a driver, a
// contract's run, a fixed regression, a property, an architecture check, else
// an example.
func kind(file goFile, name string, b body) string {
	switch {
	case b.suite:
		return domain.DriverTest
	case b.contract:
		return domain.ContractTest
	case regressionName.MatchString(name):
		return domain.RegressionTest
	case b.stateful && b.property:
		return domain.StatefulTest
	case b.property || strings.HasPrefix(name, "Fuzz"):
		return domain.PropertyTest
	case strings.Contains(name, "Architecture") || strings.Contains(file.dir, "architecture"):
		return domain.ArchitectureTest
	}
	return domain.ExampleTest
}

// tests reads every test, and the drivers among them that the run command
// names.
func (p *module) tests(d declared, facts *domain.Facts) {
	var all, named []domain.Driver
	for _, file := range p.files {
		for _, decl := range file.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !isTest(file, fn) {
				continue
			}
			b := p.body(p.reach(funcIn{file, fn}))
			name := fn.Name.Name
			facts.Tests = append(facts.Tests, domain.Test{
				Package: file.dir, File: file.name, Line: p.fset.Position(fn.Pos()).Line, Name: name,
				Kind: kind(file, name, b), Documented: strings.TrimSpace(fn.Doc.Text()) != "",
			})
			if !b.suite {
				continue
			}
			driver := domain.Driver{Name: name, Package: "./" + file.dir, Kind: domain.InProcess, Defers: b.defers}
			if file.dir == "." {
				driver.Package = "."
			}
			if b.goRun && b.build {
				driver.Kind, driver.Env = domain.Binary, p.optIns(file.dir)
			}
			all = append(all, driver)
			if slices.ContainsFunc(d.packages, func(pkg string) bool { return covers(pkg, file.dir) }) && (d.run == nil || d.run.MatchString(name)) {
				named = append(named, driver)
			}
		}
	}
	switch {
	case len(named) > 0:
		facts.Drivers = named
	case len(all) > 0:
		facts.Drivers = all
		facts.Limits = append(facts.Limits, "itos.yaml's scenario run names no driver, so every test holding a godog.TestSuite is read as one")
	default:
		facts.Limits = append(facts.Limits, "no scenario driver: no test holds a godog.TestSuite")
	}
}

// covers is whether the go package pattern, cleaned, holds the folder dir.
func covers(pattern, dir string) bool {
	if prefix, ok := strings.CutSuffix(pattern, "..."); ok {
		prefix = strings.TrimSuffix(prefix, "/")
		return prefix == "" || prefix == "." || dir == prefix || strings.HasPrefix(dir, prefix+"/")
	}
	return pattern == dir
}

// optIns are the variables that opt a binary driver in, as its folder's
// strings name them.
func (p *module) optIns(dir string) []string {
	var out []string
	for _, file := range p.files {
		if file.dir != dir {
			continue
		}
		ast.Inspect(file.ast, func(n ast.Node) bool {
			if e, ok := n.(ast.Expr); ok && optIn.MatchString(text(e)) && !slices.Contains(out, text(e)+"=1") {
				out = append(out, text(e)+"=1")
			}
			return true
		})
	}
	return out
}

// contracts reads the ports each contract reaches and the tests running it.
func (p *module) contracts(facts *domain.Facts) {
	ports := map[domain.Port]bool{}
	for _, port := range facts.Ports {
		ports[port] = true
	}
	reached := map[[2]string][]domain.Port{}
	for _, funcs := range p.funcs {
		for name, fn := range funcs {
			if !fn.decl.Name.IsExported() || !strings.HasSuffix(name, "Contract") || strings.HasPrefix(name, "Test") {
				continue
			}
			seen := map[domain.Port]bool{}
			var walk func(file goFile, e ast.Node)
			visit := func(dir, name string) {
				key := domain.Port{Package: dir, Name: name}
				if seen[key] {
					return
				}
				seen[key] = true
				if ports[key] {
					reached[[2]string{fn.file.dir, fn.decl.Name.Name}] = append(reached[[2]string{fn.file.dir, fn.decl.Name.Name}], key)
				}
				if t, ok := p.types[dir][name]; ok {
					walk(t.file, t.spec.Type)
				}
			}
			walk = func(file goFile, e ast.Node) {
				ast.Inspect(e, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.SelectorExpr:
						if id, ok := x.X.(*ast.Ident); ok {
							if at, ok := p.dirOf(file.imports[id.Name]); ok {
								visit(at, x.Sel.Name)
							}
						}
						return false
					case *ast.Field:
						walk(file, x.Type)
						return false
					case *ast.Ident:
						visit(file.dir, x.Name)
					}
					return true
				})
			}
			walk(fn.file, fn.decl.Type.Params)
		}
	}
	for _, file := range p.files {
		for _, decl := range file.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !isTest(file, fn) {
				continue
			}
			for _, called := range p.reach(funcIn{file, fn}) {
				ast.Inspect(called.decl, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					at, name := called.file.dir, ""
					switch x := call.Fun.(type) {
					case *ast.Ident:
						name = x.Name
					case *ast.SelectorExpr:
						if id, ok := x.X.(*ast.Ident); ok {
							if dir, ok := p.dirOf(called.file.imports[id.Name]); ok {
								at, name = dir, x.Sel.Name
							}
						}
					}
					for _, port := range reached[[2]string{at, name}] {
						fake := fakeName.MatchString(fn.Name.Name) || slices.Contains(strings.Split(file.dir, "/"), "porttest")
						facts.Runs = append(facts.Runs, domain.ContractRun{Port: port, Test: fn.Name.Name, Fake: fake})
					}
					return true
				})
			}
		}
	}
}
