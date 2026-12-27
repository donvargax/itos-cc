package domain

// Checks is itos-cc.yaml's checks mapping: the rules a project declares,
// each command holding its own. A rule not declared is none, and the
// command only measures.
type Checks struct {
	// CrapThreshold is checks.crap_threshold, nil when not declared, which
	// differs from a threshold of 0.
	CrapThreshold *float64
	// Smoke and Fuzz are checks.smoke and checks.fuzz.
	Smoke, Fuzz bool
	Mutation    MutationChecks
}

// MutationChecks is checks.mutation.
type MutationChecks struct {
	Survivors, Flaky, Freshness, Sample bool
	// Uncovered is "functions", "lines" or, for no rule, "".
	Uncovered string
}

// The values of checks.mutation.uncovered and --fail-uncovered.
const (
	UncoveredFunctions = "functions"
	UncoveredLines     = "lines"
)

// UncoveredFor is what a run judges uncovered by: flag, the run's own
// --fail-uncovered, when given, else the declared rule, whose "lines" holds
// only for a run with --since, whose lines it judges; "" judges none.
func (c MutationChecks) UncoveredFor(flag string, since bool) string {
	switch {
	case flag != "":
		return flag
	case c.Uncovered == UncoveredLines && !since:
		return ""
	}
	return c.Uncovered
}
