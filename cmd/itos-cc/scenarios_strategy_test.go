package main

import (
	"context"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/donvargax/itos-cc/features"
	"github.com/donvargax/itos-cc/internal/coverage"
	"github.com/donvargax/itos-cc/internal/slices/tests/adapters/gostrategy"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
	testsporttest "github.com/donvargax/itos-cc/internal/slices/tests/domain/porttest"
)

// strategyInspector is tests strategy's Inspector, the real one, which reads
// through the Files the memory holds.
var strategyInspector = gostrategy.Inspector{}

// strategyCoverage is tests strategy's fake Coverage over what the scenario
// declared the tools measure in dir, read when it measures, as every run of
// any command is given one: the report is the other tests', the example
// report the examples' and the integration report the scenarios', every
// block of the first two a statement; a declared failure is the scenario
// run's, and nothing declared a module that does not build.
func (m *memory) strategyCoverage(dir string) domain.Coverage {
	return memoryStrategyCoverage{m, m.coverage[filepath.Clean(dir)]}
}

type memoryStrategyCoverage struct {
	memory   *memory
	declared features.Coverage
}

func (s memoryStrategyCoverage) Measure(ctx context.Context, plan domain.CoveragePlan, log io.Writer) (domain.Measurement, error) {
	c := s.declared
	parse := func(text string) []coverage.Entry {
		if strings.TrimSpace(text) == "" {
			return nil
		}
		entries, err := coverage.ParseGo(strings.NewReader(text))
		if err != nil {
			s.memory.t.Error(err)
		}
		return entries
	}
	others, examples, scenarios := parse(c.Report), parse(c.ExampleReport), parse(c.IntegrationReport)
	return testsporttest.Coverage{ScenarioFails: c.CommandExit != 0, Profiles: domain.Profiles{
		Statements: append(slices.Clone(others), examples...), Others: others, Examples: examples, Scenarios: scenarios,
	}}.Measure(ctx, plan, log)
}
