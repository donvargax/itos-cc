package features

import (
	"fmt"
	"strings"
)

// The Go modules of floors_changed.feature. Each holds a base commit whose
// one function, Add, a test runs, and a change over it. None has a
// dependency, so each builds with no network.

// floorsChangedBase is the module at the base commit: calc.go's lines 1 to 4.
var floorsChangedBase = map[string]string{
	"go.mod": fmt.Sprintf(floorsGoMod, "pr"),
	"calc/calc.go": `package calc

// Add adds b to a.
func Add(a, b int) int { return a + b }
`,
	"calc/calc_test.go": `package calc

import "testing"

func TestAdd(t *testing.T) {
	if Add(1, 2) != 3 {
		t.Fatal("Add(1, 2) is not 3")
	}
}
`,
}

// floorsChangedPR adds Double, lines 7 to 9, which its test runs, and
// Triple, lines 12 to 14, which no test runs; go's block for it starts after
// the opening brace, so its uncovered lines are 13 and 14.
var floorsChangedPR = map[string]string{
	"calc/calc.go": `package calc

// Add adds b to a.
func Add(a, b int) int { return a + b }

// Double doubles n.
func Double(n int) int {
	return n * 2
}

// Triple triples n.
func Triple(n int) int {
	return n * 3
}
`,
	"calc/calc_test.go": `package calc

import "testing"

func TestAdd(t *testing.T) {
	if Add(1, 2) != 3 {
		t.Fatal("Add(1, 2) is not 3")
	}
}

func TestDouble(t *testing.T) {
	if Double(2) != 4 {
		t.Fatal("Double(2) is not 4")
	}
}
`,
}

// floorsChangedWide adds a package of twelve one-line functions, F1 on
// line 4 and each next three lines below the last, F12 on line 37, with no
// test: twelve ranges of one line each.
var floorsChangedWide = map[string]string{
	"wide/wide.go": func() string {
		var b strings.Builder
		b.WriteString("package wide\n")
		for i := 1; i <= 12; i++ {
			fmt.Fprintf(&b, "\n// F%d is n.\nfunc F%d(n int) int { return n }\n", i, i)
		}
		return b.String()
	}(),
}
