package features

import (
	"fmt"
	"time"

	"github.com/cucumber/godog"
)

// fuzzFeature declares fuzz.feature's steps, which tools/bin/assemble lists
// in steps_gen.go.
var fuzzFeature = featureFile{Name: "fuzz.feature", Steps: fuzzSteps}

// Fuzz is what a Go module's fuzz targets do in a folder, as a Given
// declares it for the in-process driver's fake go tool: the module's path
// and its targets, package by package. The binary driver runs the real go
// tool on real files, and refuses it.
type Fuzz struct {
	// Module is the module's path.
	Module string
	// Targets are the module's targets, in the order go lists them.
	Targets []FuzzTarget
}

// FuzzTarget is one Fuzz function of a package of the module.
type FuzzTarget struct {
	// Dir is the package's folder from the module root, "." for the root.
	Dir string
	// Name is the target's name, FuzzParse.
	Name string
	// Input is the contents of the failing input a run of the target
	// writes under the package's testdata/fuzz, "" when the target passes.
	Input string
	// Elapsed is how long a run of the target takes.
	Elapsed time.Duration
}

func fuzzSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the Go module "([^"]*)" has these fuzz targets:$`, func(module string, table *godog.Table) error {
		f := Fuzz{Module: module}
		for _, row := range table.Rows[1:] {
			if len(row.Cells) != 3 {
				return fmt.Errorf("a row of fuzz targets has package, target and fails with, not %d cells", len(row.Cells))
			}
			input := row.Cells[2].Value
			if input != "" {
				input += "\n"
			}
			f.Targets = append(f.Targets, FuzzTarget{Dir: row.Cells[0].Value, Name: row.Cells[1].Value, Input: input, Elapsed: time.Second})
		}
		if err := w.write("go.mod", "module "+module+"\n\ngo 1.22\n"); err != nil {
			return err
		}
		return w.d.Fuzz(w.dir, f)
	})
	sc.Step(`^the Go module "crashy" with a target that passes and one that fails on any input$`, func() error {
		for name, text := range fuzzCrashy {
			if err := w.write(name, text); err != nil {
				return err
			}
		}
		return nil
	})
}

// fuzzCrashy is a module of one package and two targets. FuzzSteady passes
// on every input; FuzzCrash passes on its seed, the empty input, and fails
// on any other, which go test -fuzz finds at once.
var fuzzCrashy = map[string]string{
	"go.mod": "module crashy\n\ngo 1.22\n",
	"crashy_test.go": `package crashy

import "testing"

func FuzzSteady(f *testing.F) {
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {})
}

func FuzzCrash(f *testing.F) {
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > 0 {
			t.Fatal("any input but the seed fails")
		}
	})
}
`,
}
