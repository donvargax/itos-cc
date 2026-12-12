package golang_test

import (
	"context"
	"errors"
	"go/format"
	"slices"
	"strings"
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/tests/adapters/golang"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain/porttest"
)

func TestAProjectWithNoGoModIsNotGos(t *testing.T) {
	packages, applies, err := (golang.Language{}).Packages(t.Context(), porttest.Files{"a/a_test.go": "package a\n"})
	if applies || err != nil || packages != nil {
		t.Errorf("packages %v, applies %v, %v", packages, applies, err)
	}
	if (golang.Language{}).Name() != "Go" {
		t.Error("Go's name is not Go")
	}
}

func TestPackagesAreTheFoldersWithATestFunctionNamedAsAPath(t *testing.T) {
	files := porttest.Files{
		"go.mod":             "module m\n",
		"root_test.go":       "package m\nimport \"testing\"\nfunc TestRoot(t *testing.T) {}\n",
		"cart/a_test.go":     "package cart\nimport \"testing\"\nfunc TestAdd(t *testing.T) {}\nfunc Test_under(t *testing.T) {}\nfunc Testlower(t *testing.T) {}\nfunc TestMethod() {}\nfunc TestTwo(t *testing.T, x int) {}\nfunc TestBare(testing.T) {}\nfunc TestOther(t *other.B) {}\nfunc TestStar(t *int) {}\nfunc (x X) TestRecv(t *testing.T) {}\nfunc Test(t *testing.T) {}\n",
		"cart/b_test.go":     "package cart_test\nimport \"testing\"\nfunc TestAdd(t *testing.T) {}\nfunc TestAlso(t *testing.T) {}\n",
		"cart/c.go":          "package cart\nfunc TestNotATestFile(t *testing.T) {}\n",
		"util/u_test.go":     "package util\nfunc helper() {}\n",
		"broken/b_test.go":   "package broken\nimport \"testing\"\nfunc TestBefore(t *testing.T) {}\nfunc TestBroken(t *testing.T) {\n",
		"sub/go.mod":         "module sub\n",
		"sub/s_test.go":      "package sub\nimport \"testing\"\nfunc TestSub(t *testing.T) {}\n",
		"testdata/t_test.go": "package t\nimport \"testing\"\nfunc TestData(t *testing.T) {}\n",
	}
	packages, applies, err := (golang.Language{}).Packages(t.Context(), files)
	if !applies || err != nil {
		t.Fatalf("applies %v, %v", applies, err)
	}
	got := map[string][]string{}
	for _, p := range packages {
		got[p.Name] = p.Tests
	}
	want := map[string][]string{
		".":        {"TestRoot"},
		"./cart":   {"Test", "TestAdd", "TestAlso", "Test_under"},
		"./util":   nil,
		"./broken": {"TestBefore", "TestBroken"},
	}
	if len(got) != len(want) {
		t.Fatalf("packages = %v, want %v", got, want)
	}
	for name, tests := range want {
		if !slices.Equal(got[name], tests) {
			t.Errorf("%s tests = %q, want %q", name, got[name], tests)
		}
	}
	if !slices.IsSortedFunc(packages, func(a, b domain.Package) int { return strings.Compare(a.Name, b.Name) }) {
		t.Errorf("packages are not in name order: %v", packages)
	}
}

// failing is a Files whose reads fail, listing a Go module with one test file.
type failing struct{ listing, reading bool }

func (f failing) List(context.Context, string) ([]string, error) {
	if f.listing {
		return nil, errors.New("list failed")
	}
	return []string{"a_test.go"}, nil
}

func (f failing) Read(_ context.Context, name string) ([]byte, bool, error) {
	if name == "go.mod" {
		return []byte("module m"), true, nil
	}
	if f.reading {
		return nil, false, errors.New("read failed")
	}
	return nil, false, nil
}

func (failing) Write(context.Context, string, []byte) error  { return errors.New("not written") }
func (failing) Append(context.Context, string, []byte) error { return errors.New("not written") }

func TestPackagesReturnWhatTheFilesFail(t *testing.T) {
	for name, files := range map[string]failing{"list": {listing: true}, "read": {reading: true}} {
		if _, applies, err := (golang.Language{}).Packages(t.Context(), files); err == nil || !applies {
			t.Errorf("%s: applies %v, err %v", name, applies, err)
		}
	}
	if packages, _, err := (golang.Language{}).Packages(t.Context(), failing{}); err != nil || len(packages) != 0 {
		t.Errorf("a file that vanished: %v, %v", packages, err)
	}
}

func TestSmokeTestsAreTheTestFunctionsWhoseDocCommentHoldsTheDirective(t *testing.T) {
	text := "package a\n\nimport \"testing\"\n\n// TestOne is central.\n//\n//itoscc:smoke\nfunc TestOne(t *testing.T) {}\n\n//itoscc:smoke\nfunc helper(t *testing.T) {}\n\n// itoscc:smoke with a space is no directive\nfunc TestTwo(t *testing.T) {}\n\n//itoscc:smoke\nfunc (s suite) TestThree(t *testing.T) {}\n\nfunc TestFour(t *testing.T) {}\n\n//itoscc:smoke\nfunc TestFive(t *testing.T) {}\n"
	if got := golang.SmokeTests("a_test.go", []byte(text)); !slices.Equal(got, []string{"TestOne", "TestFive"}) {
		t.Errorf("SmokeTests = %q", got)
	}
	if got := golang.SmokeTests("a_test.go", []byte("not go at all {")); got != nil {
		t.Errorf("a file that does not parse gave %q", got)
	}
	files := porttest.Files{"go.mod": "module x\n", "a/a_test.go": text, "a/b_test.go": "package a\n\nimport \"testing\"\n\n//itoscc:smoke\nfunc TestAlpha(t *testing.T) {}\n"}
	packages, _, err := (golang.Language{}).Packages(t.Context(), files)
	if err != nil || len(packages) != 1 || !slices.Equal(packages[0].Smoke, []string{"TestAlpha", "TestFive", "TestOne"}) {
		t.Errorf("packages = %+v, %v", packages, err)
	}
}

func TestSmokeTestsSurviveGofmt(t *testing.T) {
	source := "package a\n\nimport \"testing\"\n\n// TestOne is central.\n//itoscc:smoke\nfunc TestOne(t *testing.T) {}\n\n//itos-cc:smoke\nfunc TestHyphen(t *testing.T) {}\n"
	formatted, err := format.Source([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if got := golang.SmokeTests("a_test.go", formatted); !slices.Equal(got, []string{"TestOne"}) {
		t.Errorf("after gofmt, SmokeTests = %q in\n%s", got, formatted)
	}
}

func TestOthersAreTheExamplesWithAnOutputCommentAndTheFuzzFunctions(t *testing.T) {
	text := "package a\nimport \"testing\"\n" +
		"func ExampleRuns() {\n\t// Output:\n}\n" +
		"func ExampleT_M_second() {\n\t// Unordered output: x\n}\n" +
		"func ExampleCompiledOnly() {}\n" +
		"func FuzzSeed(f *testing.F) {}\n" +
		"func Fuzzlower(f *testing.F) {}\n" +
		"func FuzzWrong(t *testing.T) {}\n"
	packages, _, err := (golang.Language{}).Packages(t.Context(), porttest.Files{"go.mod": "module m\n", "a/a_test.go": text})
	if err != nil || len(packages) != 1 {
		t.Fatalf("packages %v, %v", packages, err)
	}
	if want := []string{"ExampleRuns", "ExampleT_M_second", "FuzzSeed"}; !slices.Equal(packages[0].Others, want) {
		t.Errorf("others %v, want %v", packages[0].Others, want)
	}
}
