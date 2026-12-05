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

// floorsPooled: package a holds eight statements, all run by its test, and
// b two, of which its test runs one: the pooled figure is 90%.
var floorsPooled = map[string]string{
	"go.mod":      fmt.Sprintf(floorsGoMod, "pooled"),
	"a/a.go":      floorsFuncs("a", "F", 8),
	"a/a_test.go": floorsCalls("a", "F", 8),
	"b/b.go":      floorsFuncs("b", "G", 2),
	"b/b_test.go": floorsCalls("b", "G", 1),
}

// floorsFailing: one package whose test fails.
var floorsFailing = map[string]string{
	"go.mod":      fmt.Sprintf(floorsGoMod, "failing"),
	"p/p.go":      floorsFuncs("p", "F", 1),
	"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestF(t *testing.T) { t.Fatal(\"broken\") }\n",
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
