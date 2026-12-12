package domain_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

func TestParseCheckSetRefusesWhatIsNotSchemaOneChecks(t *testing.T) {
	for name, text := range map[string]string{
		"not JSON":              `nope`,
		"another schema":        `{"schema":2,"checks":[]}`,
		"a unit with no name":   `{"schema":1,"checks":[{"kind":"unit","package":"./a"}]}`,
		"a scenario with no id": `{"schema":1,"checks":[{"kind":"scenario"}]}`,
		"an unknown kind":       `{"schema":1,"checks":[{"kind":"static","name":"x"}]}`,
	} {
		if _, err := domain.ParseCheckSet([]byte(text)); !errors.Is(err, domain.ErrChecks) {
			t.Errorf("%s: %v, want ErrChecks", name, err)
		}
	}
	got, err := domain.ParseCheckSet([]byte(`{"schema":1,"checks":[{"kind":"scenario","id":"ID-A-01"}]}`))
	if err != nil || !got.Scenarios()["@ID-A-01"] {
		t.Errorf("got %+v, %v: an ID with no @ is read with it", got, err)
	}
}

func TestPassedCountsOnlyACompletedTopLevelGoTestNoOtherEventOfTheRunContradicts(t *testing.T) {
	run, err := domain.ReadReport([]byte(
		`{"Action":"pass","Package":"m/a","Test":"TestTwice"}`+"\n"+
			`{"Action":"fail","Package":"m/a","Test":"TestTwice"}`+"\n"+
			`{"Action":"pass","Package":"m/a","Test":"TestOnce"}`+"\n"+
			`{"Action":"pass","Package":"m/a","Test":"TestOnce/sub"}`+"\n"+
			`{"Action":"pass","Package":"m/a"}`+"\n"+
			`{"Action":"pass","Package":"other/b","Test":"TestOutside"}`+"\n"), "", "m")
	if err != nil {
		t.Fatal(err)
	}
	got := run.Passed(nil).Checks
	if want := []domain.TestCheck{{Kind: "unit", Package: "./a", Name: "TestOnce"}}; !slices.Equal(got, want) {
		t.Errorf("checks = %+v, want %+v", got, want)
	}
}

func TestPassedCreditsAnOutlineOnlyWhenEveryRowOfItPassed(t *testing.T) {
	features := []domain.Feature{domain.ParseFeature("a.feature", []byte("Feature: A\n\n  @ID-A-01\n  Scenario Outline: o\n    Given <n>\n\n    Examples:\n      | n |\n      | 1 |\n      | 2 |\n\n  @ID-A-02 @wip\n  Scenario: held back\n"))}
	row := func(line int, status string) string {
		return `{"id":"a;o","name":"o","type":"scenario","line":` + itoa(line) + `,"tags":[{"name":"@ID-A-01"}],"steps":[{"keyword":"Given ","name":"x","result":{"status":"` + status + `"}}]}`
	}
	report := func(rows ...string) domain.Run {
		text := `[{"uri":"features/a.feature","name":"A","elements":[`
		for i, r := range rows {
			if i > 0 {
				text += ","
			}
			text += r
		}
		run, err := domain.ReadReport([]byte(text+`]}]`), "", "")
		if err != nil {
			t.Fatal(err)
		}
		return run
	}
	for name, tc := range map[string]struct {
		run  domain.Run
		want int
	}{
		"both rows":         {report(row(8, "passed"), row(9, "passed")), 1},
		"one row twice":     {report(row(8, "passed"), row(8, "passed")), 0},
		"one row only":      {report(row(8, "passed")), 0},
		"a failed row":      {report(row(8, "passed"), row(9, "failed")), 0},
		"a skipped row":     {report(row(8, "passed"), row(9, "skipped")), 0},
		"a failed copy too": {report(row(8, "passed"), row(9, "passed"), row(9, "failed")), 0},
	} {
		if got := len(tc.run.Passed(features).Checks); got != tc.want {
			t.Errorf("%s: %d checks, want %d", name, got, tc.want)
		}
	}
}

func itoa(n int) string { return string(rune('0' + n)) }

func TestParseFeatureCountsAnOutlinesExampleRows(t *testing.T) {
	f := domain.ParseFeature("a.feature", []byte("Feature: A\n\n  @ID-A-01\n  Scenario: plain\n    Given a table:\n      | x |\n      | 1 |\n\n  @ID-A-02\n  Scenario Outline: o\n    Given <n>\n\n    Examples: one\n      | n |\n      | 1 |\n\n    @late\n    Examples: two\n      | n |\n      | 2 |\n      | 3 |\n"))
	var rows []int
	for _, s := range f.Scenarios {
		rows = append(rows, s.Rows)
	}
	if !slices.Equal(rows, []int{1, 3}) {
		t.Errorf("rows = %v, want [1 3]", rows)
	}
}
