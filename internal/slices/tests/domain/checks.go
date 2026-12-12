package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrChecks is a checks file that is not the checks format.
var ErrChecks = errors.New("the checks file is not checks")

// The kinds of a check.
const (
	CheckUnit     = "unit"
	CheckScenario = "scenario"
)

// TestCheck is a test that completed and passed: a unit test by its package and
// name, or a scenario by its ID tag.
type TestCheck struct {
	Kind    string `json:"kind"`
	Package string `json:"package,omitempty"`
	Name    string `json:"name,omitempty"`
	ID      string `json:"id,omitempty"`
}

// CheckSet is the checks file, schema 1: what tests report --passed writes and
// tests plan --prior-checks reads.
type CheckSet struct {
	Schema int         `json:"schema"`
	Checks []TestCheck `json:"checks"`
}

// ParseCheckSet reads the checks file's text.
func ParseCheckSet(text []byte) (CheckSet, error) {
	var c CheckSet
	if err := json.Unmarshal(text, &c); err != nil {
		return CheckSet{}, errors.Join(ErrChecks, err)
	}
	if c.Schema != 1 {
		return CheckSet{}, fmt.Errorf("%w: its schema is %d, not 1", ErrChecks, c.Schema)
	}
	for i, check := range c.Checks {
		switch {
		case check.Kind == CheckUnit && check.Package != "" && check.Name != "":
		case check.Kind == CheckScenario && check.ID != "":
			c.Checks[i].ID = Tag(check.ID)
		default:
			return CheckSet{}, fmt.Errorf("%w: check %d is no unit check with a package and a name, nor a scenario check with an id", ErrChecks, i+1)
		}
	}
	return c, nil
}

// Encode is the checks file's text.
func (c CheckSet) Encode() []byte {
	if c.Checks == nil {
		c.Checks = []TestCheck{}
	}
	out, _ := json.Marshal(c)
	return append(out, '\n')
}

// Units are the unit checks, by package and name.
func (c CheckSet) Units() map[TestRef]bool {
	out := map[TestRef]bool{}
	for _, check := range c.Checks {
		if check.Kind == CheckUnit {
			out[TestRef{Package: check.Package, Name: check.Name}] = true
		}
	}
	return out
}

// Scenarios are the scenario IDs of the checks, with their @.
func (c CheckSet) Scenarios() map[string]bool {
	out := map[string]bool{}
	for _, check := range c.Checks {
		if check.Kind == CheckScenario {
			out[check.ID] = true
		}
	}
	return out
}

// Passed are the checks the run completed and passed: a top-level Go test
// that ended in pass and that nothing else of the run says otherwise about,
// and a scenario ID whose every row in features, the checkout's feature
// files, passed. A subtest, a package, a skip, a failure and a test that never
// ended are none, and no scenario row is credited twice. Sorted, once each.
func (r Run) Passed(features []Feature) CheckSet {
	out := CheckSet{Schema: 1, Checks: []TestCheck{}}
	bad := map[TestRef]bool{}
	good := map[TestRef]bool{}
	rows := map[string]map[string]bool{}
	badIDs := map[string]bool{}
	for _, t := range r.Results {
		switch {
		case t.Scenario && t.ID != "":
			if t.Status != StatusPassed {
				badIDs[t.ID] = true
				continue
			}
			if rows[t.ID] == nil {
				rows[t.ID] = map[string]bool{}
			}
			rows[t.ID][t.Row] = true
		case t.Scenario || t.Sub() || t.Name == "":
		default:
			ref := TestRef{Package: t.Package, Name: t.Name}
			if t.Status == StatusPassed {
				good[ref] = true
			} else {
				bad[ref] = true
			}
		}
	}
	for ref := range good {
		if !bad[ref] && (ref.Package == "." || strings.HasPrefix(ref.Package, "./")) {
			out.Checks = append(out.Checks, TestCheck{Kind: CheckUnit, Package: ref.Package, Name: ref.Name})
		}
	}
	for id, passed := range rows {
		if !badIDs[id] && expectedRows(features, id) > 0 && len(passed) >= expectedRows(features, id) {
			out.Checks = append(out.Checks, TestCheck{Kind: CheckScenario, ID: id})
		}
	}
	slices.SortFunc(out.Checks, func(a, b TestCheck) int {
		return strings.Compare(a.Kind+" "+a.Package+" "+a.Name+" "+a.ID, b.Kind+" "+b.Package+" "+b.Name+" "+b.ID)
	})
	return out
}

// expectedRows is how many rows the live scenario id has in features, 0 when
// it is no live scenario there.
func expectedRows(features []Feature, id string) int {
	for _, f := range features {
		if s, ok := f.Find(id); ok && s.Live {
			return s.Rows
		}
	}
	return 0
}
