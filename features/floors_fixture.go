package features

import (
	"fmt"
	"strings"
)

// The Go modules of floors.feature. None has a dependency, so each builds
// with no network.

const floorsGoMod = "module example.com/%s\n\ngo 1.22\n"

// floorsQuotes: price holds three statements, one a function. Its unit test
// runs Quote; the quote binary, which a go test of ./features launches, runs
// Quote and Label. stock has two statements and no test, and kinds has none.
// Only the binary counts toward a floor: the unit test is there to show it
// does not.
var floorsQuotes = map[string]string{
	"go.mod": fmt.Sprintf(floorsGoMod, "quotes"),
	"price/price.go": `package price

// Quote doubles n.
func Quote(n int) int { return n * 2 }

// Big is whether n is above ten.
func Big(n int) bool { return n > 10 }

// Label names a quote.
func Label() string { return "quote" }
`,
	"price/price_test.go": `package price

import "testing"

func TestQuote(t *testing.T) {
	if Quote(2) != 4 {
		t.Fatal("Quote(2) is not 4")
	}
}
`,
	"cmd/quote/main.go": `package main

import (
	"fmt"

	"example.com/quotes/price"
)

func main() { fmt.Println(price.Quote(2), price.Label()) }
`,
	"stock/stock.go": `package stock

// Count is how many.
func Count() int { return 1 }

// Name is what it is called.
func Name() string { return "stock" }
`,
	"kinds/kinds.go": `package kinds

// Kind is a kind.
type Kind int

// A is the first kind.
const A Kind = 1
`,
	"features/features_test.go": `//go:build scenarios

package features

import (
	"os/exec"
	"strings"
	"testing"
)

// TestQuote runs the covered quote binary, found on PATH.
func TestQuote(t *testing.T) {
	out, err := exec.Command("quote").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "4 quote") {
		t.Fatalf("quote printed %q: %v", out, err)
	}
}
`,
}

// floorsPooled: package a holds eight statements, all run by the pool
// binary, and b two, of which the binary runs one: the pooled figure would be
// 90%. A unit test of each runs all of it, and counts for nothing.
var floorsPooled = map[string]string{
	"go.mod":      fmt.Sprintf(floorsGoMod, "pooled"),
	"a/a.go":      floorsFuncs("a", "F", 8),
	"a/a_test.go": floorsCalls("a", "F", 8),
	"b/b.go":      floorsFuncs("b", "G", 2),
	"b/b_test.go": floorsCalls("b", "G", 2),
	"cmd/pool/main.go": "package main\n\nimport (\n\t\"example.com/pooled/a\"\n\t\"example.com/pooled/b\"\n)\n\nfunc main() {\n" +
		floorsMainCalls("a", "F", 8) + floorsMainCalls("b", "G", 1) + "}\n",
	"features/features_test.go": floorsScenarioTest("pool"),
}

// floorsMixed: tested holds two statements, both run by its unit test and by
// no binary; reached holds two, both run by the reach binary and by no unit
// test.
var floorsMixed = map[string]string{
	"go.mod":                    fmt.Sprintf(floorsGoMod, "mixed"),
	"tested/tested.go":          floorsFuncs("tested", "T", 2),
	"tested/tested_test.go":     floorsCalls("tested", "T", 2),
	"reached/reached.go":        floorsFuncs("reached", "R", 2),
	"cmd/reach/main.go":         "package main\n\nimport \"example.com/mixed/reached\"\n\nfunc main() {\n" + floorsMainCalls("reached", "R", 2) + "}\n",
	"features/features_test.go": floorsScenarioTest("reach"),
}

// floorsFailing: one package whose test fails, and the run binary, which a
// go test of ./features launches and which runs its one statement.
var floorsFailing = map[string]string{
	"go.mod":                    fmt.Sprintf(floorsGoMod, "failing"),
	"p/p.go":                    floorsFuncs("p", "F", 1),
	"p/p_test.go":               "package p\n\nimport \"testing\"\n\nfunc TestF(t *testing.T) { t.Fatal(\"broken\") }\n",
	"cmd/run/main.go":           "package main\n\nimport \"example.com/failing/p\"\n\nfunc main() {\n" + floorsMainCalls("p", "F", 1) + "}\n",
	"features/features_test.go": floorsScenarioTest("run"),
}

// floorsUncounted: one package a binary runs, but the scenario test builds its
// own copy of the binary with plain go build, so no counter is written.
var floorsUncounted = map[string]string{
	"go.mod":          fmt.Sprintf(floorsGoMod, "uncounted"),
	"p/p.go":          floorsFuncs("p", "U", 1),
	"cmd/own/main.go": "package main\n\nimport \"example.com/uncounted/p\"\n\nfunc main() {\n" + floorsMainCalls("p", "U", 1) + "}\n",
	"features/features_test.go": `//go:build scenarios

package features

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// TestOwnBuild builds the binary without -cover and runs it.
func TestOwnBuild(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "own")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, "../cmd/own").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if out, err := exec.Command(bin).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
`,
}

// floorsFuncs is package name with n one-statement functions prefix1...
func floorsFuncs(name, prefix string, n int) string {
	var b strings.Builder
	b.WriteString("package " + name + "\n")
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "\n// %s%d is n.\nfunc %s%d(n int) int { return n }\n", prefix, i, prefix, i)
	}
	return b.String()
}

// floorsCalls is a test of package name that calls prefix1... n functions.
func floorsCalls(name, prefix string, n int) string {
	var b strings.Builder
	b.WriteString("package " + name + "\n\nimport \"testing\"\n\nfunc TestAll(t *testing.T) {\n")
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "\t%s%d(1)\n", prefix, i)
	}
	b.WriteString("}\n")
	return b.String()
}

// floorsMainCalls is the lines of a main that call prefix1... n functions of
// the package name.
func floorsMainCalls(name, prefix string, n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "\t%s.%s%d(1)\n", name, prefix, i)
	}
	return b.String()
}

// floorsScenarioTest is a scenarios-tagged go test, the scenario command of
// a fixture, that runs the binary bin found on PATH.
func floorsScenarioTest(bin string) string {
	return `//go:build scenarios

package features

import (
	"os/exec"
	"testing"
)

// TestBinary runs the covered binary, found on PATH.
func TestBinary(t *testing.T) {
	if out, err := exec.Command("` + bin + `").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
`
}
