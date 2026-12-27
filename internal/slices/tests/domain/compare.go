package domain

import (
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/donvargax/itos-cc/internal/coverage"
)

// Comparison statuses, of the lines only example tests cover: complete, the
// one an empty list proves anything from; partial, some evidence missing;
// unavailable, nothing compared.
const (
	Complete    = "complete"
	Unavailable = "unavailable"
)

// FileLines is a source file, from the module's root, and lines of it.
type FileLines struct {
	File  string `json:"file"`
	Lines []int  `json:"lines"`
}

// ComparedPackage is a package's lines only example tests cover.
type ComparedPackage struct {
	Name   string      `json:"name"`
	Status string      `json:"status"`
	Files  []FileLines `json:"files"`
}

// Comparison is every package's lines only example tests cover.
type Comparison struct {
	Status   string            `json:"status"`
	Notes    []string          `json:"notes"`
	Packages []ComparedPackage `json:"packages"`
}

// Gaps are what a comparison lacks: Partial, why no package's is complete;
// Skipped, the packages in which an example test was skipped, whose alone are
// not.
type Gaps struct {
	Partial []string
	Skipped []string
}

// CompareOf is, for each package of module's statements, the lines an example
// test covers and no scenario or other test does: at file and line level, so
// a line another test covers any statement of is none. It is unavailable
// without the statements, the examples' profile and the other tests'.
func CompareOf(module string, p Profiles, gaps Gaps) Comparison {
	out := Comparison{Status: Unavailable, Notes: append([]string{}, gaps.Partial...), Packages: []ComparedPackage{}}
	if p.Statements == nil || p.Examples == nil || p.Others == nil {
		return out
	}
	lines := func(into map[string]map[int]bool, entries []coverage.Entry) {
		for _, e := range entries {
			file, ok := strings.CutPrefix(e.Path, module+"/")
			if !ok {
				continue
			}
			for _, s := range e.Segments {
				if s.Covered <= 0 {
					continue
				}
				if into[file] == nil {
					into[file] = map[int]bool{}
				}
				for line := s.Start; line <= s.End; line++ {
					into[file][line] = true
				}
			}
		}
	}
	examples, others := map[string]map[int]bool{}, map[string]map[int]bool{}
	lines(examples, p.Examples)
	lines(others, p.Scenarios)
	lines(others, p.Others)
	out.Status = Complete
	if len(gaps.Partial) > 0 {
		out.Status = MeasurePartial
	}
	for _, f := range TallyOf(module, p, nil).Packages {
		pkg := ComparedPackage{Name: f.Name, Status: out.Status, Files: []FileLines{}}
		for _, file := range slices.Sorted(maps.Keys(examples)) {
			if path.Dir(file) != f.Name {
				continue
			}
			var only []int
			for _, line := range slices.Sorted(maps.Keys(examples[file])) {
				if !others[file][line] {
					only = append(only, line)
				}
			}
			if len(only) > 0 {
				pkg.Files = append(pkg.Files, FileLines{File: file, Lines: only})
			}
		}
		if slices.Contains(gaps.Skipped, f.Name) {
			pkg.Status = MeasurePartial
			out.Status = MeasurePartial
		}
		out.Packages = append(out.Packages, pkg)
	}
	if len(gaps.Skipped) > 0 {
		out.Notes = append(out.Notes, "an example test was skipped in "+strings.Join(gaps.Skipped, ", ")+", so what it covers is unknown")
	}
	return out
}

// Partial is why a measurement of plan compares less than every test: a run
// narrowed, the scenarios' run not measured or a run failed. A project with no
// scenario harness has no scenarios to compare.
func Partial(plan CoveragePlan, scenarios, combined string) []string {
	var out []string
	if plan.Sample() {
		out = append(out, "the run was narrowed to a sample")
	}
	if (plan.Command != "" || plan.Driver != nil) && scenarios != MeasureOK {
		out = append(out, "the scenarios' run was not measured whole")
	}
	if combined != MeasureOK {
		out = append(out, "a test run failed")
	}
	return out
}
