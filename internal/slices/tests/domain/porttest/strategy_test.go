package porttest

import (
	"strconv"
	"testing"

	"github.com/donvargax/itos-cc/internal/coverage"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

func TestMemoryCoverageContract(t *testing.T) {
	CoverageContract(t, func(*testing.T) domain.Coverage {
		block := func(line int, covered float64) coverage.Entry {
			at := strconv.Itoa(line)
			return coverage.Entry{Path: "example.com/contract/pure/pure.go", Segments: []coverage.Segment{{Start: line, End: line, Key: at, Total: 1, Covered: covered}}}
		}
		return Coverage{ScenarioFails: true, Profiles: domain.Profiles{
			Statements: []coverage.Entry{block(3, 0), block(5, 0)},
			Examples:   []coverage.Entry{block(3, 1)},
			Others:     []coverage.Entry{},
		}}
	})
}
