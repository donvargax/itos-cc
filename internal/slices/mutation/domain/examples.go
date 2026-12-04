package domain

import (
	"math/big"
	"regexp"
	"strings"
)

// ExampleCell is one site of a feature file: a non-empty cell of a body row
// of an Examples table under a Scenario Outline, its content at bytes Start
// to End of the file and its place at Line and Column, both from 1.
type ExampleCell struct {
	Start, End  uint
	Line        int
	Column      int
	Original    string
	Replacement string
}

// ExampleOutline is a Scenario Outline with the cells of its Examples tables
// that have a mutant: Function is its @ID tag, without the @, or its name
// when it has none. Start and End are the lines it spans, Text what they
// hold.
type ExampleOutline struct {
	Function   string
	Start, End int
	Text       string
	Cells      []ExampleCell
}

var exampleID = regexp.MustCompile(`^@(ID-[A-Za-z0-9]+-[0-9]+)$`)

// ExampleOutlines are the Scenario Outlines of the feature file src that
// have an Examples cell to mutate, in file order. The header row of a table
// is never mutated, nor is any text outside the cells of a body row.
func ExampleOutlines(src []byte) []ExampleOutline {
	var out []ExampleOutline
	var tags []string
	var outline *ExampleOutline
	table, header, fenced := false, false, false
	offset := 0
	for n, raw := range strings.SplitAfter(string(src), "\n") {
		line, at := raw, offset
		offset += len(raw)
		text := strings.TrimSpace(line)
		if strings.HasPrefix(text, `"""`) || strings.HasPrefix(text, "```") {
			fenced = !fenced
			continue
		}
		if fenced || text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		if strings.HasPrefix(text, "|") {
			if !table {
				continue
			}
			if header {
				header = false
				continue
			}
			if outline != nil {
				outline.Cells = append(outline.Cells, rowCells(line, at, n+1)...)
				outline.End = n + 1
			}
			continue
		}
		table = false
		switch {
		case strings.HasPrefix(text, "@"):
			tags = append(tags, strings.Fields(text)...)
			continue
		case strings.HasPrefix(text, "Scenario Outline:"), strings.HasPrefix(text, "Scenario Template:"):
			out = keepOutline(out, outline)
			name := strings.TrimSpace(text[strings.Index(text, ":")+1:])
			outline = &ExampleOutline{Function: name, Start: n + 1, End: n + 1}
			for _, tag := range tags {
				if m := exampleID.FindStringSubmatch(tag); m != nil {
					outline.Function = m[1]
					break
				}
			}
		case strings.HasPrefix(text, "Examples:"), strings.HasPrefix(text, "Scenarios:"):
			table, header = outline != nil, true
		case strings.HasPrefix(text, "Scenario:"), strings.HasPrefix(text, "Example:"),
			strings.HasPrefix(text, "Rule:"), strings.HasPrefix(text, "Feature:"), strings.HasPrefix(text, "Background:"):
			out = keepOutline(out, outline)
			outline = nil
		}
		tags = nil
	}
	out = keepOutline(out, outline)
	lines := strings.SplitAfter(string(src), "\n")
	for i := range out {
		out[i].Text = strings.Join(lines[out[i].Start-1:out[i].End], "")
	}
	return out
}

// keepOutline adds outline to out when it has a cell.
func keepOutline(out []ExampleOutline, outline *ExampleOutline) []ExampleOutline {
	if outline != nil && len(outline.Cells) > 0 {
		out = append(out, *outline)
	}
	return out
}

// rowCells are the cells of the table row line, which starts at byte at of
// the file and is line number n, whose content is not empty and has a
// mutant. A \| is no separator.
func rowCells(line string, at, n int) []ExampleCell {
	var cells []ExampleCell
	start := -1
	for i := 0; i <= len(line); i++ {
		switch {
		case i < len(line) && line[i] == '\\':
			i++
		case i == len(line) || line[i] == '|':
			if start >= 0 {
				if cell, ok := trimmedCell(line, start, i, at, n); ok {
					cells = append(cells, cell)
				}
			}
			start = i + 1
		}
	}
	return cells
}

func trimmedCell(line string, from, to, at, n int) (ExampleCell, bool) {
	content := line[from:to]
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return ExampleCell{}, false
	}
	first := from + strings.Index(content, trimmed)
	to = first + len(trimmed)
	if to > len(strings.TrimRight(line, "\r\n")) {
		return ExampleCell{}, false
	}
	replacement := MutateValue(trimmed)
	if replacement == trimmed {
		return ExampleCell{}, false
	}
	return ExampleCell{Start: uint(at + first), End: uint(at + to), Line: n, Column: first + 1, Original: trimmed, Replacement: replacement}, true
}

var (
	exampleInteger = regexp.MustCompile(`^[+-]?[0-9]+$`)
	exampleDecimal = regexp.MustCompile(`^[+-]?[0-9]*\.[0-9]+$`)
)

// MutateValue is value changed one way, the same way each time: a comma
// list changes its first item; true and false, yes and no flip, in the
// case they are written; an integer becomes n+1, a decimal n+1 with its
// decimals; anything else, null, nil and none included, has its last
// character changed. Unlike upstream's, which draws its changes at random,
// it is stable, since a site is known by its replacement.
func MutateValue(value string) string {
	if strings.Contains(value, ",") {
		first, rest, _ := strings.Cut(value, ",")
		lead := first[:len(first)-len(strings.TrimLeft(first, " "))]
		item := strings.TrimSpace(first)
		if item == "" {
			return first + "x," + rest
		}
		return lead + MutateValue(item) + first[len(lead)+len(item):] + "," + rest
	}
	switch strings.ToLower(value) {
	case "true":
		return matchCase(value, "false")
	case "false":
		return matchCase(value, "true")
	case "yes":
		return matchCase(value, "no")
	case "no":
		return matchCase(value, "yes")
	}
	switch {
	case exampleInteger.MatchString(value):
		n, _ := new(big.Int).SetString(strings.TrimPrefix(value, "+"), 10)
		return n.Add(n, big.NewInt(1)).String()
	case exampleDecimal.MatchString(value):
		r, _ := new(big.Rat).SetString(strings.TrimPrefix(value, "+"))
		decimals := len(value) - strings.Index(value, ".") - 1
		return r.Add(r, big.NewRat(1, 1)).FloatString(decimals)
	}
	return dither(value)
}

// matchCase is word written in the case of like: all capitals, a first
// capital, or lower case.
func matchCase(like, word string) string {
	switch {
	case like == strings.ToUpper(like):
		return strings.ToUpper(word)
	case like[:1] == strings.ToUpper(like[:1]):
		return strings.ToUpper(word[:1]) + word[1:]
	}
	return word
}

// dither is value with its last character changed: a letter to the next,
// a digit to the next, any other to ? or !.
func dither(value string) string {
	runes := []rune(value)
	last := len(runes) - 1
	switch c := runes[last]; {
	case c == 'z':
		runes[last] = 'a'
	case c == 'Z':
		runes[last] = 'A'
	case c == '9':
		runes[last] = '0'
	case c >= 'a' && c < 'z', c >= 'A' && c < 'Z', c >= '0' && c < '9':
		runes[last] = c + 1
	case c == '?':
		runes[last] = '!'
	default:
		runes[last] = '?'
	}
	return string(runes)
}
