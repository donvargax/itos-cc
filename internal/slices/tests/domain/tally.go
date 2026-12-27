package domain

import (
	"path"
	"slices"
	"strings"

	"github.com/donvargax/itos-cc/internal/coverage"
)

// Figure is one package's statements and those covered, by the scenarios
// alone and by every test; nil where nothing was measured.
type Figure struct {
	Name            string   `json:"name"`
	Statements      int      `json:"statements"`
	ScenarioCovered *int     `json:"scenario_covered"`
	ScenarioPercent *float64 `json:"scenario_percent"`
	CombinedCovered *int     `json:"combined_covered"`
	CombinedPercent *float64 `json:"combined_percent"`
	Domain          bool     `json:"domain"`
}

// Tally is each package's figure and the total.
type Tally struct {
	Packages []Figure `json:"packages"`
	Total    Figure   `json:"total"`
}

// Profiles are Go statement profiles of one module: every statement of it,
// what the scenarios' program ran, what the example tests ran and what every
// other test ran, the in-process scenarios among them. A nil one of the three
// was not measured.
type Profiles struct {
	Statements, Scenarios, Examples, Others []coverage.Entry
}

// TallyOf counts each package of module's statements once, however many
// profiles name a statement, and those covered by the scenarios and by the
// scenarios or the others. A package's name is its folder from the module.
func TallyOf(module string, p Profiles, domain []string) Tally {
	type block struct{ pkg, at string }
	total := map[block]int{}
	name := func(file string) (string, bool) {
		rest, ok := strings.CutPrefix(file, module+"/")
		if !ok {
			return "", false
		}
		return path.Dir(rest), true
	}
	ran := func(entries []coverage.Entry) map[block]bool {
		out := map[block]bool{}
		for _, e := range entries {
			pkg, ok := name(e.Path)
			if !ok {
				continue
			}
			for _, s := range e.Segments {
				b := block{pkg, e.Path + ":" + s.Key}
				total[b] = int(s.Total)
				if s.Covered > 0 {
					out[b] = true
				}
			}
		}
		return out
	}
	ran(p.Statements)
	scenarios, examples, others := ran(p.Scenarios), ran(p.Examples), ran(p.Others)
	figures := map[string]*[3]int{}
	for b, statements := range total {
		f := figures[b.pkg]
		if f == nil {
			f = &[3]int{}
			figures[b.pkg] = f
		}
		f[0] += statements
		if scenarios[b] {
			f[1] += statements
		}
		if scenarios[b] || examples[b] || others[b] {
			f[2] += statements
		}
	}
	figure := func(name string, f [3]int) Figure {
		out := Figure{Name: name, Statements: f[0], Domain: slices.Contains(domain, name)}
		if p.Scenarios != nil {
			out.ScenarioCovered, out.ScenarioPercent = &f[1], percent(f[1], f[0])
		}
		if p.Scenarios != nil || p.Examples != nil || p.Others != nil {
			out.CombinedCovered, out.CombinedPercent = &f[2], percent(f[2], f[0])
		}
		return out
	}
	t := Tally{Packages: []Figure{}}
	var sum [3]int
	for pkg, f := range figures {
		if f[0] == 0 {
			continue
		}
		t.Packages = append(t.Packages, figure(pkg, *f))
		for i := range sum {
			sum[i] += f[i]
		}
	}
	slices.SortFunc(t.Packages, func(a, b Figure) int { return strings.Compare(a.Name, b.Name) })
	t.Total = figure("total", sum)
	return t
}

// percent is covered of total to one decimal, nil for no statement.
func percent(covered, total int) *float64 {
	if total == 0 {
		return nil
	}
	p := float64((covered*2000+total)/(2*total)) / 10
	return &p
}
