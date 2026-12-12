// Package golang is the Go adapter of the tests slice's Language port: it
// finds a Go project's unit tests by parsing its _test.go files, never by
// running go. A project is Go's when its root holds a go.mod.
package golang

import (
	"context"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// Language is Go, over the project's files and, for the packages that import
// a package, over go list run in Dir, the working directory when it is empty.
type Language struct{ Dir string }

var _ domain.Language = Language{}

// Name is Go's.
func (Language) Name() string { return "Go" }

// Packages are the packages of the module at the root whose _test.go files
// hold a Test function, each named as a ./ path from the root, "." for the
// root's. A folder with a go.mod of its own is another module, left out, as
// are the folders List leaves out.
func (Language) Packages(ctx context.Context, files domain.Files) ([]domain.Package, bool, error) {
	if _, found, err := files.Read(ctx, "go.mod"); err != nil || !found {
		return nil, false, err
	}
	names, err := files.List(ctx, "")
	if err != nil {
		return nil, true, err
	}
	var modules []string
	for _, name := range names {
		if path.Base(name) == "go.mod" && name != "go.mod" {
			modules = append(modules, path.Dir(name)+"/")
		}
	}
	tests := map[string][]string{}
	smoke := map[string][]string{}
	others := map[string][]string{}
	for _, name := range names {
		if !strings.HasSuffix(name, "_test.go") || slices.ContainsFunc(modules, func(m string) bool { return strings.HasPrefix(name, m) }) {
			continue
		}
		text, found, err := files.Read(ctx, name)
		if err != nil {
			return nil, true, err
		}
		if !found {
			continue
		}
		dir := path.Dir(name)
		pkg := "."
		if dir != "." {
			pkg = "./" + dir
		}
		tests[pkg] = append(tests[pkg], testsIn(name, text)...)
		smoke[pkg] = append(smoke[pkg], SmokeTests(name, text)...)
		others[pkg] = append(others[pkg], othersIn(name, text)...)
	}
	var packages []domain.Package
	for pkg, found := range tests {
		slices.Sort(found)
		marked := smoke[pkg]
		slices.Sort(marked)
		extra := others[pkg]
		slices.Sort(extra)
		packages = append(packages, domain.Package{Name: pkg, Tests: slices.Compact(found), Smoke: slices.Compact(marked), Others: slices.Compact(extra)})
	}
	slices.SortFunc(packages, func(a, b domain.Package) int { return strings.Compare(a.Name, b.Name) })
	return packages, true, nil
}

// testsIn are the Test functions of a _test.go file's text: top-level
// functions named Test and a name that does not begin with a lowercase
// letter, taking one *testing.T. A file that does not parse yields the
// functions the parser read before the error.
func testsIn(name string, text []byte) []string {
	file, _ := parser.ParseFile(token.NewFileSet(), name, text, parser.SkipObjectResolution)
	if file == nil {
		return nil
	}
	var tests []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Recv == nil && isTest(fn) {
			tests = append(tests, fn.Name.Name)
		}
	}
	return tests
}

// othersIn are the runnable checks of a _test.go file's text that go test runs
// besides its Test functions: the Examples with an output comment (an empty
// one too; one with none is only compiled) and the Fuzz functions, whose seeds
// run as subtests. Go's JSON reports each by its top-level name, which is the
// name a check credits.
func othersIn(name string, text []byte) []string {
	file, _ := parser.ParseFile(token.NewFileSet(), name, text, parser.SkipObjectResolution|parser.ParseComments)
	if file == nil {
		return nil
	}
	var others []string
	for _, ex := range doc.Examples(file) {
		if ex.Output == "" && !ex.EmptyOutput {
			continue
		}
		full := "Example" + ex.Name
		if ex.Suffix != "" {
			full += "_" + ex.Suffix
		}
		others = append(others, full)
	}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && isFuzz(fn) {
			others = append(others, fn.Name.Name)
		}
	}
	return others
}

// isFuzz is a top-level function named Fuzz and a name that does not begin
// with a lowercase letter, taking one *testing.F.
func isFuzz(fn *ast.FuncDecl) bool {
	return isTestingFunc(fn, "Fuzz", "F")
}

func isTest(fn *ast.FuncDecl) bool {
	return isTestingFunc(fn, "Test", "T")
}

func isTestingFunc(fn *ast.FuncDecl, prefix, param string) bool {
	rest, ok := strings.CutPrefix(fn.Name.Name, prefix)
	if !ok {
		return false
	}
	if r, _ := utf8.DecodeRuneInString(rest); rest != "" && unicode.IsLower(r) {
		return false
	}
	params := fn.Type.Params.List
	if len(params) != 1 || len(params[0].Names) > 1 {
		return false
	}
	star, ok := params[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == param
}

// SmokeDirective is the line of a Test function's doc comment that puts it in
// the smoke set.
const SmokeDirective = "//itoscc:smoke"

// SmokeTests are the Test functions of a _test.go file's text whose doc
// comment holds a line that is SmokeDirective, as Go's own directives are
// written, with no space after the slashes. A file that does not parse yields
// the functions the parser read before the error.
func SmokeTests(name string, text []byte) []string {
	file, _ := parser.ParseFile(token.NewFileSet(), name, text, parser.SkipObjectResolution|parser.ParseComments)
	if file == nil {
		return nil
	}
	var marked []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Doc == nil || !isTest(fn) {
			continue
		}
		for _, c := range fn.Doc.List {
			if strings.TrimSpace(c.Text) == SmokeDirective {
				marked = append(marked, fn.Name.Name)
				break
			}
		}
	}
	return marked
}
