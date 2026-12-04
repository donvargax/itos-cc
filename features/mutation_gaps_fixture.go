package features

// The Go module "gapfix" of mutation_gaps.feature: one generic function a file,
// owned by a godog scenario (adult.go), by unit tests (max.go, even.go) or by
// nothing (unused.go). Its features package is run by godog, listed and run
// through its itos-cc.yaml, and with ITOS_CC_TEST_COVERDIR set writes each
// scenario's coverage under <dir>/<ID>. Its go.mod and go.sum are written from
// itos-cc's own (gapsModule), so the godog it pins is the one the module
// cache already holds.
const (
	gapsAdult = `package gapfix

// Adult is whether an age is 18 or more.
func Adult[T int | float64](age T) bool { return age >= 18 }
`

	gapsMax = `package gapfix

// Max is the largest value of a list that holds at least one.
func Max[T int | float64](xs []T) T {
	best := xs[0]
	for i := 1; i < len(xs); i++ {
		if xs[i] > best {
			best = xs[i]
		}
	}
	return best
}
`

	gapsEven = `package gapfix

// Even is whether n divides by two.
func Even[T int](n T) bool { return n%2 == 0 }
`

	gapsUnused = `package gapfix

// Unused is a function no test calls.
func Unused[T int](n T) bool { return n > 2 }
`

	gapsMaxTest = `package gapfix

import "testing"

func TestMax(t *testing.T) {
	if got := Max([]int{3, 1, 2}); got != 3 {
		t.Fatalf("Max = %d, want 3", got)
	}
	if got := Max([]float64{0.5, 2.5}); got != 2.5 {
		t.Fatalf("Max = %v, want 2.5", got)
	}
}
`

	gapsEvenTest = `package gapfix

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// TestEven fails on every second run of it, as a counter file says, so its
// result differs between two runs with no change. The counter is under
// .metrics, which itos-cc leaves to the project's runs and git ignores.
func TestEven(t *testing.T) {
	counter := filepath.Join(".metrics", "even-runs")
	runs := 0
	if data, err := os.ReadFile(counter); err == nil {
		runs, _ = strconv.Atoi(string(data))
	}
	runs++
	if err := os.MkdirAll(filepath.Dir(counter), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(counter, []byte(strconv.Itoa(runs)), 0o644); err != nil {
		t.Fatal(err)
	}
	if !Even(4) || Even(3) {
		t.Fatal("Even is wrong")
	}
	if runs%2 == 0 {
		t.Fatal("this run is one of the failing ones")
	}
}
`
	gapsIgnore = ".metrics/\n"

	gapsHarness = `package features

import (
	"bytes"
	"errors"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/cucumber/godog"

	"example.com/gapfix"
)

var scenarios = flag.String("scenarios", "", "the IDs of the scenarios to run, comma-separated; all when empty")

var idTag = regexp.MustCompile("@(ID-[A-Z]+-[0-9]+)")

// ids are the scenario IDs of gapfix.feature, or those -scenarios names.
func ids(t *testing.T) []string {
	if *scenarios != "" {
		return strings.Split(*scenarios, ",")
	}
	text, err := os.ReadFile("gapfix.feature")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range idTag.FindAllStringSubmatch(string(text), -1) {
		out = append(out, m[1])
	}
	return out
}

// TestScenarios runs each scenario as a subtest named by its ID. With
// ITOS_CC_TEST_COVERDIR set and coverage on, each runs in a run of this test
// binary of its own, writing its coverage under <dir>/<ID>.
func TestScenarios(t *testing.T) {
	dir := os.Getenv("ITOS_CC_TEST_COVERDIR")
	for _, id := range ids(t) {
		t.Run(id, func(t *testing.T) {
			if dir != "" && testing.CoverMode() != "" {
				out := filepath.Join(dir, id)
				if err := os.MkdirAll(out, 0o755); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command(os.Args[0], "-test.run=^TestScenarios$", "-test.gocoverdir="+out, "-scenarios="+id)
				cmd.Env = append(os.Environ(), "ITOS_CC_TEST_COVERDIR=")
				var output bytes.Buffer
				cmd.Stdout, cmd.Stderr = &output, &output
				if err := cmd.Run(); err != nil {
					t.Errorf("%s: %v\n%s", id, err, output.Bytes())
				}
				return
			}
			suite := godog.TestSuite{
				ScenarioInitializer: steps,
				Options:             &godog.Options{Format: "progress", Output: io.Discard, Paths: []string{"gapfix.feature"}, Tags: "@" + id, TestingT: t, Strict: true},
			}
			if suite.Run() != 0 {
				t.Fatalf("%s failed", id)
			}
		})
	}
}

func steps(sc *godog.ScenarioContext) {
	var age int
	sc.Step("^a person aged (\\d+)$", func(n int) { age = n })
	sc.Step("^they are an adult$", func() error {
		if !gapfix.Adult(age) {
			return errors.New("they are not an adult")
		}
		return nil
	})
	sc.Step("^they are not an adult$", func() error {
		if gapfix.Adult(age) {
			return errors.New("they are an adult")
		}
		return nil
	})
}
`

	gapsFeature = `Feature: Adults

  @ID-FX-1
  Scenario: Eighteen is the first adult age
    Given a person aged 18
    Then they are an adult
    And a person aged 17
    And they are not an adult
`

	gapsLister = `// Command list prints each scenario's ID and feature file, a tab apart.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

func main() {
	files, _ := filepath.Glob("features/*.feature")
	tag := regexp.MustCompile("@(ID-[A-Z]+-[0-9]+)")
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		for _, m := range tag.FindAllStringSubmatch(string(text), -1) {
			fmt.Printf("%s\t%s\n", m[1], filepath.ToSlash(file))
		}
	}
}
`

	gapsConfig = `mutation:
  tests:
    list: go run ./tools/list
    run: go test -count=1 ./features -run TestScenarios -scenarios={pattern}
    ids_pattern: "{ids}"
    join: {each: "{id}", sep: ","}
    whole: go test -count=1 -cover ./features -run TestScenarios
`
)
