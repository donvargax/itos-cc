package domain

import (
	"path"
	"strings"
)

// Hunk is a run of lines of a changed file's new version, as git's -U0 diff
// gives it: Count lines from Start, or, when Count is 0, lines deleted after
// line Start.
type Hunk struct{ Start, Count int }

// Touches is whether the hunk changed a line from first to last, both
// included. A deletion touches them when it was made after one of them but
// the last; when closed is set, also after the line before the first and
// after the last, which a block of lines is read by.
func (h Hunk) Touches(first, last int, closed bool) bool {
	if h.Count == 0 {
		if closed {
			return h.Start >= first-1 && h.Start <= last
		}
		return h.Start >= first && h.Start < last
	}
	return h.Start <= last && h.Start+h.Count-1 >= first
}

// Change is a file FROM..TO changed, by its path from the project's root.
type Change struct {
	Path    string
	Deleted bool
	// Text is the file's text in TO, read for the files of the language and
	// feature files; nil for a deleted file.
	Text  []byte
	Hunks []Hunk
}

// Touches is whether any hunk changed a line from first to last.
func (c Change) Touches(first, last int, closed bool) bool {
	for _, h := range c.Hunks {
		if h.Touches(first, last, closed) {
			return true
		}
	}
	return false
}

// Impact is what a changed file of the language reaches: its Package, and
// for a test file the Tests (top-level test names) whose lines changed and
// whether lines outside any test did (Outside, true too for a deleted file).
// Source is whether it is a file of the package that is no test file.
type Impact struct {
	Package string
	Source  bool
	Tests   []string
	Outside bool
}

// workflows is the folder whose files, changed, plan the full suite.
const workflows = ".github/workflows/"

// diff adds what the changes of FROM..TO select.
func (c *collector) diff(in PlanInput) {
	for _, change := range in.Changes {
		source := "diff " + change.Path
		switch {
		case in.Language.Global(change.Path) || strings.HasPrefix(change.Path, workflows):
			c.reason("%s changed in the range", change.Path)
		case path.Ext(change.Path) == ".feature":
			c.featureChange(in, change, source)
		default:
			c.codeChange(in, change, source)
		}
	}
}

// featureChange selects the scenarios of a feature file whose lines changed,
// every live scenario of it when a line they all depend on did.
func (c *collector) featureChange(in PlanInput, change Change, source string) {
	name, inside := change.Path, true
	if in.FeaturesDir != "" {
		name, inside = strings.CutPrefix(change.Path, in.FeaturesDir+"/")
	}
	if change.Deleted || !inside {
		return
	}
	f := ParseFeature(name, change.Text)
	all := false
	for _, b := range f.Shared {
		all = all || change.Touches(b.From, b.To, true)
	}
	for _, s := range f.Scenarios {
		if s.Live && s.ID != "" && (all || change.Touches(s.Start, s.End, true)) {
			if _, ok := c.live[s.ID]; ok {
				c.scenario(s.ID, source)
			}
		}
	}
}

// codeChange selects the tests a changed file of the language reaches.
func (c *collector) codeChange(in PlanInput, change Change, source string) {
	impact := in.Language.Impact(change)
	switch {
	case impact.Package == "":
	case impact.Package == in.Suite:
		for id := range c.live {
			c.scenario(id, source)
		}
	case impact.Source && in.NoImporters:
		// a changed source file names no test by itself
	case impact.Source:
		c.importers(in, impact.Package, source)
	default:
		for _, name := range impact.Tests {
			c.test(TestRef{Package: impact.Package, Name: name}, source)
		}
		if impact.Outside {
			c.wholePackage(in, impact.Package, source)
		}
	}
}

// wholePackage selects the tests of a package that has tests, never the package
// the scenarios run from.
func (c *collector) wholePackage(in PlanInput, pkg, source string) {
	if pkg == in.Suite {
		return
	}
	for _, p := range in.Packages {
		if p.Name == pkg {
			c.test(TestRef{Package: pkg}, source)
		}
	}
}

// importers selects the tests of a package and of every package that imports
// it, directly or not.
func (c *collector) importers(in PlanInput, pkg, source string) {
	if c.imports == nil {
		imports, err := in.Importers()
		if err != nil {
			c.reason("%s changed, and the packages that import its package cannot be listed: %v", strings.TrimPrefix(source, "diff "), err)
			return
		}
		c.imports = imports
	}
	seen := map[string]bool{pkg: true}
	for pending := []string{pkg}; len(pending) > 0; {
		p := pending[0]
		pending = pending[1:]
		c.wholePackage(in, p, source)
		for _, importer := range c.imports[p] {
			if !seen[importer] {
				seen[importer] = true
				pending = append(pending, importer)
			}
		}
	}
}
