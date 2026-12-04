package domain

import "testing"

func TestMutateValue(t *testing.T) {
	for value, want := range map[string]string{
		"2":          "3",
		"-1":         "0",
		"+9":         "10",
		"2.50":       "3.50",
		".5":         "1.5",
		"true":       "false",
		"False":      "True",
		"YES":        "NO",
		"no":         "yes",
		"first":      "firsu",
		"null":       "nulm",
		"az":         "aa",
		"a, 4, c":    "b, 4, c",
		"3, x":       "4, x",
		"2026-12-03": "2026-12-04",
		"?":          "!",
		"-":          "?",
	} {
		if got := MutateValue(value); got != want {
			t.Errorf("MutateValue(%q) = %q, want %q", value, got, want)
		}
	}
}

const examplesFeature = `Feature: Cart

  @ID-CART-01
  Scenario Outline: Total
    Given <qty> items at <price>
    Examples:
      | qty | price |
      | 2   |       |
      | a\|b | 7    |

  Scenario Outline: Named
    Then <x>
    Examples:
      | x |
      | 1 |

  Scenario: Plain
    Given a table
      | a | b |
      | 1 | 2 |
`

func TestExampleOutlines(t *testing.T) {
	got := ExampleOutlines([]byte(examplesFeature))
	if len(got) != 2 {
		t.Fatalf("got %d outlines, want 2: %v", len(got), got)
	}
	if got[0].Function != "ID-CART-01" || got[1].Function != "Named" {
		t.Errorf("functions %q and %q", got[0].Function, got[1].Function)
	}
	cells := got[0].Cells
	if len(cells) != 3 {
		t.Fatalf("the first outline has %d cells, want 3 (no header, no empty cell): %v", len(cells), cells)
	}
	for i, want := range []struct {
		original, replacement string
		line, column          int
	}{{"2", "3", 8, 9}, {`a\|b`, `a\|c`, 9, 9}, {"7", "8", 9, 16}} {
		c := cells[i]
		if c.Original != want.original || c.Replacement != want.replacement || c.Line != want.line || c.Column != want.column {
			t.Errorf("cell %d is %+v, want %+v", i, c, want)
		}
		if got := examplesFeature[c.Start:c.End]; got != want.original {
			t.Errorf("cell %d spans %q, want %q", i, got, want.original)
		}
	}
	if got[0].Start != 4 || got[0].End != 9 {
		t.Errorf("the first outline spans lines %d to %d", got[0].Start, got[0].End)
	}
}
