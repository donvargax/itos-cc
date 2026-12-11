package features

import (
	"fmt"
	"strings"
)

// The Go modules of floors_changed.feature. Each holds a base commit whose
// one function, Add, a scenario's binary runs, and a change over it. None has a
// dependency, so each builds with no network.

// floorsChangedConfig names the scenario command every module of this feature
// is measured by.
const floorsChangedConfig = "coverage:\n  scenario_command: go test -tags scenarios ./features\n"

// floorsChangedBase is the module at the base commit: calc.go's lines 1 to 4.
var floorsChangedBase = map[string]string{
	"go.mod": fmt.Sprintf(floorsGoMod, "pr"),
	"calc/calc.go": `package calc

// Add adds b to a.
func Add(a, b int) int { return a + b }
`,
	"itos-cc.yaml": floorsChangedConfig,
	"cmd/calc/main.go": `package main

import "example.com/pr/calc"

func main() { calc.Add(1, 2) }
`,
	"features/features_test.go": floorsScenarioTest("calc"),
}

// floorsChangedPR adds Double, lines 7 to 9, which the binary runs, and
// Triple, lines 12 to 14, which none does; go's block for it starts after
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
	"cmd/calc/main.go": `package main

import "example.com/pr/calc"

func main() {
	calc.Add(1, 2)
	calc.Double(2)
}
`,
}

// floorsChangedWide adds a package of twelve one-line functions, F1 on
// line 4 and each next three lines below the last, F12 on line 37, with no
// scenario: twelve ranges of one line each.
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
