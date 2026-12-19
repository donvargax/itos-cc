package domain

import (
	"bytes"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	gherkin "github.com/cucumber/gherkin/go/v42"
	messages "github.com/cucumber/messages/go/v35"
)

// MinRun is the fewest consecutive steps that make a repeated sequence.
const MinRun = 3

// FeatureText is one feature file: its name as its caller gives it, and
// what it holds.
type FeatureText struct {
	File string
	Text []byte
}

// StepUse is one place a step is written.
type StepUse struct {
	File string `json:"file"`
	Line int    `json:"line"`
	// Text is the step as written, without its keyword.
	Text string `json:"text"`
}

// StepText is one step text, after quoted values, numbers and <names>
// become <_>, and every place it is used.
type StepText struct {
	Text string    `json:"text"`
	Uses []StepUse `json:"uses"`
}

// SimilarSteps are step texts linked by a similarity at or above the
// threshold: each is similar to at least one other. MinScore and MaxScore
// bound the pairs that link them.
type SimilarSteps struct {
	MinScore float64    `json:"min_score"`
	MaxScore float64    `json:"max_score"`
	Texts    []StepText `json:"texts"`
}

// Place is where a repeated sequence starts: its file, the line of its
// scenario and the lines of its first and last step.
type Place struct {
	File      string `json:"file"`
	Scenario  int    `json:"scenario"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
}

// StepSequence is consecutive steps written alike in two or more
// scenarios: a candidate for a Background or one higher-level step.
type StepSequence struct {
	Steps  []string `json:"steps"`
	Places []Place  `json:"places"`
	// Background is whether every scenario of one feature file starts with
	// the sequence, so that file could hold it as a Background.
	Background bool `json:"background"`
}

// Unparsed is a feature file the Gherkin parser refuses, with its message.
type Unparsed struct {
	File    string `json:"file"`
	Message string `json:"message"`
}

// Steps is what dry finds in the step text of feature files.
type Steps struct {
	Similar   []SimilarSteps `json:"similar"`
	Sequences []StepSequence `json:"sequences"`
	// Unparsed are the feature files that were not read; dry reports each
	// as a problem, not as part of the steps it prints.
	Unparsed []Unparsed `json:"unparsed,omitempty"`
}

// Renamed is s with each file named by name.
func (s Steps) Renamed(name func(file string) string) Steps {
	out := Steps{Similar: []SimilarSteps{}, Sequences: []StepSequence{}}
	for _, u := range s.Unparsed {
		u.File = name(u.File)
		out.Unparsed = append(out.Unparsed, u)
	}
	for _, g := range s.Similar {
		texts := make([]StepText, 0, len(g.Texts))
		for _, t := range g.Texts {
			uses := make([]StepUse, 0, len(t.Uses))
			for _, u := range t.Uses {
				u.File = name(u.File)
				uses = append(uses, u)
			}
			t.Uses = uses
			texts = append(texts, t)
		}
		g.Texts = texts
		out.Similar = append(out.Similar, g)
	}
	for _, q := range s.Sequences {
		places := make([]Place, 0, len(q.Places))
		for _, p := range q.Places {
			p.File = name(p.File)
			places = append(places, p)
		}
		q.Places = places
		out.Sequences = append(out.Sequences, q)
	}
	return out
}

var (
	quoted      = regexp.MustCompile(`"[^"]*"|'[^']*'`)
	placeholder = regexp.MustCompile(`<[^<>\s]+>`)
	number      = regexp.MustCompile(`\b\d+(?:[.,]\d+)*\b`)
	word        = regexp.MustCompile(`[\p{L}\p{N}]+`)
)

// stop are the small words that do not tell one step from another.
var stop = map[string]bool{"a": true, "an": true, "the": true, "is": true, "are": true, "was": true, "were": true, "be": true, "to": true, "of": true}

// Normalize is text with every quoted value, <name> and number written
// <_>, and its space made single.
func Normalize(text string) string {
	text = quoted.ReplaceAllString(text, "<_>")
	text = placeholder.ReplaceAllString(text, "<_>")
	text = number.ReplaceAllString(text, "<_>")
	return strings.Join(strings.Fields(text), " ")
}

// tokens are the sorted, distinct words of a normalized step text, without
// its placeholders, lower case, the small words, and a plural's s.
func tokens(normalized string) []string {
	var out []string
	for _, w := range word.FindAllString(strings.ReplaceAll(normalized, "<_>", " "), -1) {
		w = strings.ToLower(w)
		if stop[w] {
			continue
		}
		if len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = w[:len(w)-1]
		}
		out = append(out, w)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// jaccard is the share of the words of a and b, sorted and distinct, that
// both hold.
func jaccard(a, b []string) float64 {
	shared := 0
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch {
		case a[i] == b[j]:
			shared++
			i++
			j++
		case a[i] < b[j]:
			i++
		default:
			j++
		}
	}
	return float64(shared) / float64(len(a)+len(b)-shared)
}

// scenario is the steps of one scenario, each as its normalized text.
type scenario struct {
	file  string
	line  int
	steps []StepUse
	norm  []string
}

// read is the steps of the feature files, as they were read.
type read struct {
	uses      []StepUse
	scenarios []scenario
	unparsed  []Unparsed
}

// readSteps parses the feature files and lists every step with the
// scenarios, background steps counted as uses but never as a scenario's.
// A file the Gherkin parser refuses holds no step, and is listed as unparsed.
func readSteps(features []FeatureText) read {
	var r read
	for _, f := range features {
		doc, err := gherkin.ParseGherkinDocument(bytes.NewReader(f.Text), (&messages.Incrementing{}).NewId)
		if err != nil {
			r.unparsed = append(r.unparsed, Unparsed{File: f.File, Message: err.Error()})
			continue
		}
		if doc.Feature == nil {
			continue
		}
		for _, child := range doc.Feature.Children {
			r.child(f.File, child)
		}
	}
	return r
}

func (r *read) child(file string, c *messages.FeatureChild) {
	switch {
	case c.Background != nil:
		r.add(file, 0, c.Background.Steps, false)
	case c.Scenario != nil:
		r.add(file, int(c.Scenario.Location.Line), c.Scenario.Steps, true)
	case c.Rule != nil:
		for _, rc := range c.Rule.Children {
			switch {
			case rc.Background != nil:
				r.add(file, 0, rc.Background.Steps, false)
			case rc.Scenario != nil:
				r.add(file, int(rc.Scenario.Location.Line), rc.Scenario.Steps, true)
			}
		}
	}
}

func (r *read) add(file string, line int, steps []*messages.Step, isScenario bool) {
	s := scenario{file: file, line: line}
	for _, st := range steps {
		use := StepUse{File: file, Line: int(st.Location.Line), Text: strings.TrimSpace(st.Text)}
		r.uses = append(r.uses, use)
		s.steps = append(s.steps, use)
		s.norm = append(s.norm, Normalize(use.Text))
	}
	if isScenario {
		r.scenarios = append(r.scenarios, s)
	}
}

// FindSteps reports the near-duplicate step texts of features, those
// scoring at least threshold, and the sequences of at least MinRun steps
// two or more of their scenarios repeat. When focus is not empty only what
// has a use in a focus file is reported, so a change is checked against
// every feature file. Identical text used again is never reported.
func FindSteps(features []FeatureText, focus map[string]bool, threshold float64) Steps {
	r := readSteps(features)
	steps := Steps{
		Similar:   similarSteps(r.uses, focus, threshold),
		Sequences: sequences(r.scenarios, focus),
	}
	for _, u := range r.unparsed {
		if inFocus(focus, u.File) {
			steps.Unparsed = append(steps.Unparsed, u)
		}
	}
	return steps
}

func inFocus(focus map[string]bool, file string) bool { return len(focus) == 0 || focus[file] }

// similarSteps groups the distinct normalized texts that score at least
// threshold, best first.
func similarSteps(uses []StepUse, focus map[string]bool, threshold float64) []SimilarSteps {
	byText := map[string][]StepUse{}
	var texts []string
	for _, u := range uses {
		n := Normalize(u.Text)
		if _, ok := byText[n]; !ok {
			texts = append(texts, n)
		}
		byText[n] = append(byText[n], u)
	}
	sort.Strings(texts)
	words := make([][]string, len(texts))
	for i, t := range texts {
		words[i] = tokens(t)
	}
	parent := make([]int, len(texts))
	for i := range parent {
		parent[i] = i
	}
	var find func(i int) int
	find = func(i int) int {
		if parent[i] != i {
			parent[i] = find(parent[i])
		}
		return parent[i]
	}
	type link struct {
		a, b  int
		score float64
	}
	var links []link
	for i := range texts {
		for j := i + 1; j < len(texts); j++ {
			if len(words[i]) == 0 || len(words[j]) == 0 {
				continue
			}
			if s := jaccard(words[i], words[j]); s >= threshold {
				links = append(links, link{i, j, float64(int(s*1000+0.5)) / 1000})
				parent[find(i)] = find(j)
			}
		}
	}
	groups := map[int]*SimilarSteps{}
	var order []int
	for _, l := range links {
		root := find(l.a)
		g, ok := groups[root]
		if !ok {
			g = &SimilarSteps{MinScore: l.score, MaxScore: l.score}
			groups[root] = g
			order = append(order, root)
		}
		g.MinScore, g.MaxScore = min(g.MinScore, l.score), max(g.MaxScore, l.score)
	}
	out := []SimilarSteps{}
	for _, root := range order {
		g := groups[root]
		reported := len(focus) == 0
		for i, t := range texts {
			if find(i) != root {
				continue
			}
			g.Texts = append(g.Texts, StepText{Text: t, Uses: byText[t]})
			for _, u := range byText[t] {
				reported = reported || focus[u.File]
			}
		}
		if reported {
			out = append(out, *g)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.MaxScore != b.MaxScore {
			return a.MaxScore > b.MaxScore
		}
		if len(a.Texts) != len(b.Texts) {
			return len(a.Texts) > len(b.Texts)
		}
		return a.Texts[0].Text < b.Texts[0].Text
	})
	return out
}

// window is where a run starts: a scenario's index and its first step's.
type window struct{ scenario, start int }

// grams are the n-grams of step IDs a scenario list holds, each with every
// window it starts at, and how many scenarios hold it.
type grams map[string][]window

func (g grams) scenarios(key string) int {
	count, last := 0, -1
	for _, w := range g[key] {
		if w.scenario != last {
			count++
			last = w.scenario
		}
	}
	return count
}

func gramKey(ids []int) string {
	var b strings.Builder
	for _, id := range ids {
		b.WriteString(strconv.Itoa(id))
		b.WriteByte(',')
	}
	return b.String()
}

// sequences are the closed repeats: the runs of MinRun or more consecutive
// steps, written alike in two or more scenarios, unless a run one step
// longer, to its left or right, is in as many scenarios. Each step text,
// normalized, is an ID; every n-gram of IDs of a scenario is counted, from
// MinRun up to the longest repeat. Longest first.
func sequences(scenarios []scenario, focus map[string]bool) []StepSequence {
	ids := map[string]int{}
	list := make([][]int, len(scenarios))
	for i, s := range scenarios {
		for _, n := range s.norm {
			id, ok := ids[n]
			if !ok {
				id = len(ids)
				ids[n] = id
			}
			list[i] = append(list[i], id)
		}
	}
	byLength := map[int]grams{}
	longest := 0
	for n := MinRun; ; n++ {
		g := grams{}
		for i, steps := range list {
			for start := 0; start+n <= len(steps); start++ {
				k := gramKey(steps[start : start+n])
				g[k] = append(g[k], window{i, start})
			}
		}
		repeated := false
		for k := range g {
			repeated = repeated || g.scenarios(k) >= 2
		}
		if !repeated {
			break
		}
		byLength[n], longest = g, n
	}
	out := []StepSequence{}
	for n := longest; n >= MinRun; n-- {
		g := byLength[n]
		keys := make([]string, 0, len(g))
		for k := range g {
			if g.scenarios(k) >= 2 && !extended(g, byLength[n+1], list, k, n) {
				keys = append(keys, k)
			}
		}
		var found []StepSequence
		for _, k := range keys {
			if q, ok := repeat(scenarios, g[k], n, focus); ok {
				found = append(found, q)
			}
		}
		sort.SliceStable(found, func(i, j int) bool {
			return strings.Join(found[i].Steps, "\x00") < strings.Join(found[j].Steps, "\x00")
		})
		out = append(out, found...)
	}
	return out
}

// extended is whether the n-gram k has an extension of one step, to its
// left or right, held by as many scenarios as hold k.
func extended(g, longer grams, list [][]int, k string, n int) bool {
	want := g.scenarios(k)
	for _, w := range g[k] {
		steps := list[w.scenario]
		if w.start > 0 && longer.scenarios(gramKey(steps[w.start-1:w.start+n])) == want {
			return true
		}
		if w.start+n < len(steps) && longer.scenarios(gramKey(steps[w.start:w.start+n+1])) == want {
			return true
		}
	}
	return false
}

// repeat is the sequence the windows of an n-gram hold, its first window in
// each scenario, when one is in a focus file.
func repeat(scenarios []scenario, found []window, n int, focus map[string]bool) (StepSequence, bool) {
	var chosen []window
	for _, w := range found {
		if len(chosen) == 0 || chosen[len(chosen)-1].scenario != w.scenario {
			chosen = append(chosen, w)
		}
	}
	var q StepSequence
	first := scenarios[chosen[0].scenario]
	for _, u := range first.steps[chosen[0].start : chosen[0].start+n] {
		q.Steps = append(q.Steps, Normalize(u.Text))
	}
	reported := false
	starting := map[string]int{}
	for _, w := range chosen {
		s := scenarios[w.scenario]
		q.Places = append(q.Places, Place{File: s.file, Scenario: s.line, StartLine: s.steps[w.start].Line, EndLine: s.steps[w.start+n-1].Line})
		reported = reported || inFocus(focus, s.file)
		if w.start == 0 {
			starting[s.file]++
		}
	}
	perFile := map[string]int{}
	for _, s := range scenarios {
		perFile[s.file]++
	}
	for file, count := range starting {
		q.Background = q.Background || (count > 1 && count == perFile[file])
	}
	sort.Slice(q.Places, func(i, j int) bool {
		a, b := q.Places[i], q.Places[j]
		if a.File != b.File {
			return a.File < b.File
		}
		return a.StartLine < b.StartLine
	})
	return q, reported
}
