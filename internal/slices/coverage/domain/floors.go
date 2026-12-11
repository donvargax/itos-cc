// Package domain is the coverage floors command's rules: what a Go cover
// profile says of each package, the profile of the scenarios, and each
// package held to its floor.
// It reads no file and runs nothing: the Toolchain port does.
package domain

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"sort"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/donvargax/itos-cc/internal/coverage"
)

// Request is what to measure: the scenario command, when scenarios count,
// whether the unit tests count too, and the go package patterns whose main
// packages the command runs.
type Request struct {
	ScenarioCommand string
	// Units adds the module's unit tests, run and counted; without it no
	// unit test runs.
	Units    bool
	Binaries []string
}

// Measured is what a Measurer measured: the project's root, an absolute
// folder, and its coverage as the coverage domain's Report, absolute source
// paths each with the pieces the scenarios covered.
type Measured struct {
	Root   string
	Report *coverage.Report
}

// Measurer runs what measures a project's coverage and merges it. How a
// language measures, its tools, its profile format and the directory its
// binaries write to, is the Measurer's alone: this domain, and the command
// over it, read a Report, and never a language's coverage file. A Go project
// is measured with go test and go tool covdata, in the gotool adapter; a
// collector of another language is a Measurer of its own (issue 95).
type Measurer interface {
	// Measure runs the scenario command of req, when it names one, against
	// the project's binaries built with coverage, and the unit tests only
	// when req.Units says so. Output that says why a failed run failed goes
	// to log. A failed run is TestsFailed, BuildFailed, ScenarioFailed or
	// NoScenarioCounters.
	Measure(ctx context.Context, req Request, log io.Writer) (Measured, error)
}

// TestsFailed is a unit test run that failed, or could not build.
type TestsFailed struct{ Err error }

func (e TestsFailed) Error() string { return "the unit tests failed: " + e.Err.Error() }
func (e TestsFailed) Unwrap() error { return e.Err }

// ScenarioFailed is a scenario command that failed.
type ScenarioFailed struct {
	Command string
	Err     error
}

func (e ScenarioFailed) Error() string {
	return fmt.Sprintf("the scenario command %q failed: %v", e.Command, e.Err)
}
func (e ScenarioFailed) Unwrap() error { return e.Err }

// NoScenarioCounters is a scenario command that passed and left no coverage
// data in the folder its binaries write to.
type NoScenarioCounters struct{ Command string }

func (e NoScenarioCounters) Error() string {
	return fmt.Sprintf("the scenario command %q ran and no binary wrote coverage data", e.Command)
}

// BuildFailed is the build of the binaries a scenario command runs, which failed.
type BuildFailed struct{ Err error }

func (e BuildFailed) Error() string {
	return "building the binaries with coverage failed: " + e.Err.Error()
}
func (e BuildFailed) Unwrap() error { return e.Err }

// Floor holds the packages whose folders match Paths to Percent.
type Floor struct {
	Paths   []string
	Percent float64
}

// Settings are itos-cc.yaml's coverage key, as flags may override it.
type Settings struct {
	ScenarioCommand string
	// Units counts the unit tests too (--count units); false, no unit test
	// runs.
	Units bool
	// Binaries are the go package patterns whose main packages are built
	// with coverage for the scenario command; "./..." when none.
	Binaries []string
	Default  *float64
	Floors   []Floor
}

// Statuses of a package.
const (
	OK    = "ok"
	Below = "below"
	// NoFloor is a package under no floor.
	NoFloor = "no-floor"
)

// Package is one package's merged figures and its floor.
type Package struct {
	Name       string   `json:"name"`
	Statements int      `json:"statements"`
	Covered    int      `json:"covered"`
	Percent    float64  `json:"percent"`
	Floor      *float64 `json:"floor"`
	Status     string   `json:"status"`
}

// Packages is each package of m that holds a statement, named by its folder
// from m's root, "." for the root itself, sorted by name. A package's
// figures are the sums of its pieces' weights, every piece of every one of
// its files counted once, as the Report merged them.
func Packages(m Measured) []Package {
	totals := map[string]*Package{}
	for _, file := range m.Report.Files() {
		name := packageOf(m.Root, file)
		p := totals[name]
		if p == nil {
			p = &Package{Name: name}
			totals[name] = p
		}
		for _, piece := range m.Report.Pieces(file) {
			if piece.Branch {
				continue
			}
			p.Statements += int(piece.Total)
			p.Covered += int(piece.Covered)
		}
	}
	var out []Package
	for _, p := range totals {
		if p.Statements == 0 {
			continue
		}
		p.Percent = Round(float64(p.Covered) * 100 / float64(p.Statements))
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// packageOf is the folder of file from root, slash separated.
func packageOf(root, file string) string {
	rel, err := filepath.Rel(root, filepath.Dir(file))
	if err != nil {
		return filepath.ToSlash(filepath.Dir(file))
	}
	return filepath.ToSlash(rel)
}

// Round is percent to one decimal, as figures are compared: 79.96 is 80.
func Round(percent float64) float64 { return math.Round(percent*10) / 10 }

// Hold gives each package its floor and status under s, whose Default
// override replaces when it is not nil: the first of s.Floors with a path
// that matches the package's folder, else the default, else none. A package
// is Below when its figure is under its floor. It returns the packages and
// those below.
func Hold(packages []Package, s Settings, override *float64) ([]Package, []Package) {
	def := s.Default
	if override != nil {
		def = override
	}
	var below []Package
	out := make([]Package, len(packages))
	for i, p := range packages {
		p.Floor, p.Status = floorOf(p.Name, s.Floors, def), NoFloor
		if p.Floor != nil {
			p.Status = OK
			if p.Percent < *p.Floor {
				p.Status = Below
				below = append(below, p)
			}
		}
		out[i] = p
	}
	return out, below
}

func floorOf(name string, floors []Floor, def *float64) *float64 {
	for _, f := range floors {
		for _, glob := range f.Paths {
			if ok, _ := doublestar.Match(glob, name); ok {
				v := f.Percent
				return &v
			}
		}
	}
	return def
}

// Run measures the project through m and returns its packages, merged. A
// failed run is returned as m gave it.
func Run(ctx context.Context, m Measurer, s Settings, log io.Writer) ([]Package, error) {
	req := Request{ScenarioCommand: s.ScenarioCommand, Units: s.Units, Binaries: s.Binaries}
	measured, err := m.Measure(ctx, req, log)
	if err != nil {
		return nil, err
	}
	return Packages(measured), nil
}

// ErrNoModule is a folder that is no Go module.
var ErrNoModule = errors.New("no Go module here")
