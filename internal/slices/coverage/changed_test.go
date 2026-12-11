package coverage

import (
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/coverage/domain"
)

func TestAnnotationIsAWorkflowWarningWithEscapedProperties(t *testing.T) {
	for _, c := range []struct {
		r    domain.Range
		want string
	}{
		{domain.Range{File: "calc/calc.go", Start: 13, End: 14, Lines: 2},
			"::warning file=calc/calc.go,line=13,endLine=14,title=Uncovered changed lines::No test covers these 2 changed lines"},
		{domain.Range{File: "a,b:c%.go", Start: 4, End: 4, Lines: 1},
			"::warning file=a%2Cb%3Ac%25.go,line=4,endLine=4,title=Uncovered changed lines::No test covers this changed line"},
	} {
		if got := annotation(c.r); got != c.want {
			t.Errorf("annotation = %q, want %q", got, c.want)
		}
	}
}

func TestSummaryTableListsEveryRangeAndTextNamesTheLines(t *testing.T) {
	ranges := []domain.Range{{File: "a.go", Start: 3, End: 5, Lines: 3}, {File: "b.go", Start: 9, End: 9, Lines: 1}}
	want := "### Uncovered changed lines\n\n2 ranges of changed lines that no test covers (4 lines) in 2 files, worst first.\n\n" +
		"| File | Lines | Count |\n| --- | --- | --- |\n| `a.go` | 3-5 | 3 |\n| `b.go` | 9 | 1 |\n\n"
	if got := summaryTable(ranges, tally(ranges)); got != want {
		t.Errorf("summaryTable = %q, want %q", got, want)
	}
	if got, want := textLine(ranges[1]), "b.go:9: 1 changed line no test covers"; got != want {
		t.Errorf("textLine = %q, want %q", got, want)
	}
}
