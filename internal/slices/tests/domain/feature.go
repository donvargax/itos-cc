package domain

import (
	"regexp"
	"slices"
	"strings"
)

// Scenario is a scenario of a feature file.
type Scenario struct {
	// ID is the tag, with its @, such as @ID-CART-01, "" when it has none.
	ID string
	// Line is the line of the scenario's keyword, from 1.
	Line int
	// Live is false for a scenario tagged @wip, itself or by its feature or
	// rule.
	Live bool
	// Start and End are its first and last line, from 1: its tags to its
	// last step or table.
	Start, End int
	// Rows is how many scenarios of a run stand for it: 1, or for an outline
	// the rows of its Examples tables.
	Rows int
	// Tags are all its tags, its own, its rule's and its feature's, in that
	// order of reading, with their @.
	Tags []string
}

// Feature is a feature file: its name from the feature folder and its
// scenarios.
type Feature struct {
	File      string
	Scenarios []Scenario
	// Shared are the blocks of lines every scenario of the file depends on:
	// the Feature line and its tags, each Rule line and its tags, and the
	// Background.
	Shared []Block
}

// Block is the lines From to To of a file, from 1, both included.
type Block struct{ From, To int }

// Live is whether the file has a live scenario.
func (f Feature) Live() bool {
	for _, s := range f.Scenarios {
		if s.Live {
			return true
		}
	}
	return false
}

// Has is whether the scenario carries the tag, written with or without its @.
func (s Scenario) Has(tag string) bool {
	return slices.Contains(s.Tags, Tag(tag))
}

// Find is the scenario with the ID id, written with or without its @.
func (f Feature) Find(id string) (Scenario, bool) {
	id = Tag(id)
	for _, s := range f.Scenarios {
		if s.ID == id {
			return s, true
		}
	}
	return Scenario{}, false
}

// Tag is a tag written with its @.
func Tag(id string) string {
	id = strings.TrimSpace(id)
	if !strings.HasPrefix(id, "@") {
		return "@" + id
	}
	return id
}

var idTag = regexp.MustCompile(`^@ID-[A-Za-z0-9]+-[0-9]+$`)

// keywords begin a line of a feature file's structure.
const (
	featureKeyword    = "Feature:"
	ruleKeyword       = "Rule:"
	backgroundKeyword = "Background:"
	wip               = "@wip"
)

// ParseFeature reads the feature file file from its text: each scenario's
// tags are its own, its rule's and its feature's, and lines inside a
// docstring are never read as structure.
func ParseFeature(file string, text []byte) Feature {
	f := Feature{File: file}
	var pending, featureTags, ruleTags []string
	pendingStart := 0
	fence := ""
	// examples is whether the lines are an Examples table, header the
	// seen header row of it, outline whether the last scenario is one.
	var examples, header bool
	lines := strings.Split(string(text), "\n")
	// starts are the first lines of what a scenario's lines end before: each
	// scenario, Rule and Background.
	var starts []int
	var backgrounds []int
	for n, line := range lines {
		line = strings.TrimSpace(line)
		lines[n] = line
		if fence != "" {
			if line == fence {
				fence = ""
			}
			continue
		}
		first := n + 1
		if len(pending) > 0 {
			first = pendingStart
		}
		switch {
		case strings.HasPrefix(line, `"""`):
			fence = `"""`
		case strings.HasPrefix(line, "```"):
			fence = "```"
		case strings.HasPrefix(line, "@"):
			if len(pending) == 0 {
				pendingStart = n + 1
			}
			pending = append(pending, tagsOf(line)...)
		case strings.HasPrefix(line, featureKeyword):
			featureTags, ruleTags, pending = pending, nil, nil
			f.Shared = append(f.Shared, Block{first, n + 1})
		case strings.HasPrefix(line, ruleKeyword):
			ruleTags, pending = pending, nil
			f.Shared = append(f.Shared, Block{first, n + 1})
			starts = append(starts, first)
		case strings.HasPrefix(line, backgroundKeyword):
			pending = nil
			backgrounds = append(backgrounds, len(f.Shared))
			f.Shared = append(f.Shared, Block{n + 1, n + 1})
			starts = append(starts, n+1)
		case isScenario(line):
			f.add(first, n+1, pending, featureTags, ruleTags)
			examples = false
			if isOutline(line) {
				f.Scenarios[len(f.Scenarios)-1].Rows = 0
			}
			starts = append(starts, first)
			pending = nil
		case strings.HasPrefix(line, "Examples:") || strings.HasPrefix(line, "Scenarios:"):
			examples, header, pending = true, false, nil
		case examples && strings.HasPrefix(line, "|"):
			if !header {
				header = true
			} else if len(f.Scenarios) > 0 {
				f.Scenarios[len(f.Scenarios)-1].Rows++
			}
		case line != "" && !strings.HasPrefix(line, "#"):
			examples = false
			// A step, a table, Examples: tags before one belong to no
			// scenario.
			pending = nil
		}
	}
	// Each scenario, and the Background, runs to the line before what comes
	// next, less the blank and comment lines at its end.
	end := func(from int) int {
		last := len(lines)
		for _, s := range starts {
			if s > from {
				last = s - 1
				break
			}
		}
		for last > from && (lines[last-1] == "" || strings.HasPrefix(lines[last-1], "#")) {
			last--
		}
		return last
	}
	for i := range f.Scenarios {
		f.Scenarios[i].End = end(f.Scenarios[i].Start)
	}
	for _, b := range backgrounds {
		f.Shared[b].To = end(f.Shared[b].From)
	}
	return f
}

func (f *Feature) add(start, line int, own, feature, rule []string) {
	all := append(append(append([]string{}, feature...), rule...), own...)
	scenario := Scenario{Start: start, Line: line, Live: true, Rows: 1, Tags: all}
	for _, tag := range all {
		if tag == wip {
			scenario.Live = false
		}
		if scenario.ID == "" && idTag.MatchString(tag) {
			scenario.ID = tag
		}
	}
	f.Scenarios = append(f.Scenarios, scenario)
}

// isScenario is whether line starts a scenario: Scenario:, Scenario Outline:,
// Scenario Template: or Example:, never Examples:.
func isScenario(line string) bool {
	for _, keyword := range []string{"Scenario:", "Scenario Outline:", "Scenario Template:", "Example:"} {
		if strings.HasPrefix(line, keyword) {
			return true
		}
	}
	return false
}

// tagsOf are the tags of a tag line, up to a comment.
func tagsOf(line string) []string {
	if i := strings.Index(line, " #"); i >= 0 {
		line = line[:i]
	}
	var tags []string
	for _, word := range strings.Fields(line) {
		if strings.HasPrefix(word, "@") {
			tags = append(tags, word)
		}
	}
	return tags
}

// isOutline is whether line starts a scenario outline.
func isOutline(line string) bool {
	return strings.HasPrefix(line, "Scenario Outline:") || strings.HasPrefix(line, "Scenario Template:")
}
