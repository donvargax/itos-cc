package porttest

import (
	"context"
	"io"
	"slices"
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// Coverage is the fake domain.Coverage: what a module's tools would measure,
// as profiles, tallied as the plan asks. A Scenarios of nil with a driver
// planned is a run that wrote nothing, ScenarioFails one that failed.
type Coverage struct {
	Profiles      domain.Profiles
	ScenarioFails bool
}

var _ domain.Coverage = Coverage{}

// Measure tallies the declared profiles under plan's statuses.
func (c Coverage) Measure(ctx context.Context, plan domain.CoveragePlan, _ io.Writer) (domain.Measurement, error) {
	out := domain.Measurement{ScenarioStatus: domain.MeasureMissing, CombinedStatus: domain.MeasureOK}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if c.Profiles.Statements == nil {
		out.ScenarioStatus, out.CombinedStatus = domain.MeasureMissing, domain.MeasureFailed
		out.ExampleOnly = domain.CompareOf(plan.Module, domain.Profiles{}, domain.Gaps{})
		return out, nil
	}
	p := domain.Profiles{Statements: c.Profiles.Statements, Examples: c.Profiles.Examples, Others: c.Profiles.Others}
	if plan.Command != "" || plan.Driver != nil {
		out.Command = plan.Command
		if out.Command == "" {
			out.Command = "go test -run ^" + plan.Driver.Name + "$ " + plan.Driver.Package
		}
		switch {
		case c.ScenarioFails:
			out.ScenarioStatus, out.CombinedStatus = domain.MeasureFailed, domain.MeasurePartial
		case c.Profiles.Scenarios != nil:
			out.ScenarioStatus, p.Scenarios = domain.MeasureOK, c.Profiles.Scenarios
		}
	}
	out.Tally = domain.TallyOf(plan.Module, p, nil)
	out.ExampleOnly = domain.CompareOf(plan.Module, p, domain.Gaps{Partial: domain.Partial(plan, out.ScenarioStatus, out.CombinedStatus)})
	return out, nil
}

// CoverageModule is the module a CoverageContract fixture measures: package
// pure has two statements, one a test of its own runs and one no test runs,
// and no scenario.
var CoverageModule = map[string]string{
	"go.mod":            "module example.com/contract\n\ngo 1.22\n",
	"pure/pure.go":      "package pure\n\nfunc Ran() int { return 1 }\n\nfunc Never() int { return 0 }\n",
	"pure/pure_test.go": "package pure\n\nimport \"testing\"\n\nfunc TestRan(t *testing.T) { Ran() }\n",
}

// CoverageContract holds a Coverage of CoverageModule to the port's
// contract: without scenarios their figures are missing, never zero, and a
// failed scenario command is failed and leaves every figure partial.
func CoverageContract(t *testing.T, open func(t *testing.T) domain.Coverage) {
	t.Helper()
	for name, c := range map[string]struct {
		command            string
		scenario, combined string
	}{
		"no scenarios": {"", domain.MeasureMissing, domain.MeasureOK},
		"a failed run": {"exit 1", domain.MeasureFailed, domain.MeasurePartial},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := open(t).Measure(t.Context(), domain.CoveragePlan{Module: "example.com/contract", Command: c.command,
				Tests: []domain.Test{{Package: "pure", Name: "TestRan", Kind: domain.ExampleTest}}}, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			if got.ScenarioStatus != c.scenario || got.CombinedStatus != c.combined {
				t.Fatalf("statuses %q and %q, want %q and %q", got.ScenarioStatus, got.CombinedStatus, c.scenario, c.combined)
			}
			total := got.Tally.Total
			if total.Statements != 2 || total.ScenarioCovered != nil || total.CombinedCovered == nil || *total.CombinedCovered != 1 {
				t.Fatalf("total %+v", total)
			}
			only := got.ExampleOnly
			want := domain.Complete
			if c.command != "" {
				want = domain.MeasurePartial
			}
			if only.Status != want || len(only.Packages) != 1 || len(only.Packages[0].Files) != 1 || !slices.Equal(only.Packages[0].Files[0].Lines, []int{3}) {
				t.Fatalf("example only %+v", only)
			}
		})
	}
}
