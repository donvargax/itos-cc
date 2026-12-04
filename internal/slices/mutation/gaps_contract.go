package mutation

import "github.com/donvargax/itos-cc/internal/cli"

// Contract is mutation gaps' help.
func (Gaps) Contract() cli.Contract {
	return cli.Contract{
		About: `
Judges each mutation site of the Go sources chosen, the changes mutation run
makes one at a time, only by the tests that own its function, and says what to
do next about each one that no test notices. It never judges by the clock, and
it is report-only: it exits 0 whatever the verdicts. Only killed is a kill.

An owner is a test that runs the function, found at baseline with its blocks
counted: a Gherkin scenario first, by the coverage ITOS_CC_TEST_COVERDIR makes
mutation.tests' scenarios write under their IDs, then a Go unit test of the
same package, run alone with -run. A mutant is applied with go test -overlay,
so the checkout is never written, and runs only its owners, twice with no
mutant first. The work of a run is the sum of the counters of its count-mode
cover profile. A line a mutant, as "file:line:column verdict ` + "`original` → `replacement`" + ` in
namespace#name; owners: ...; next: ...", then one that counts each verdict:

  killed         an owning test fails
  survived       every owning test passes, with work within the budget
  extra-work     every owning test passes, but their work is above the budget,
                 which is their baseline work: nothing they observe changed,
                 and they did more
  blocked        an owning test fails with no mutant, so it judges nothing
  crashed        the code panicked where no test judged it
  indeterminate  Go's own time limit cut the run, the mutant does not build, an
                 owner is flaky (its result differs between two baseline runs),
                 or the mutant's result differs when it runs again
  timeout        the backstop of 30 minutes cut a run that never ended
  uncovered      no test owns the function; nothing ran

Only Go is judged; a selection with no Go source is refused. The sources
itos-cc.yaml's exclude names are left out. The design and the wording of the
next steps are borrowed from oracle-gaps in TanStack Oracles (MIT).`,
		JSON: `"mutants": [{"verdict", "file", "line", "column", "original", "replacement", "function", "owning_tests", "work_baseline", "work_mutant", "next_step"}], "summary": {"killed", "survived", "extra-work", "blocked", "crashed", "indeterminate", "timeout", "uncovered"}`,
		Rules: []string{
			"gaps.go-only  the selection holds no Go source: argument",
			"config.invalid  itos-cc.yaml cannot be read: file, and key for an exclude glob",
			"tests.list-failed  the list command of mutation.tests failed: command, exit_code",
		},
		Exits: []cli.Exit{
			{Code: 0, Meaning: "success, whatever the verdicts"},
			{Code: cli.CodeUsage, Meaning: "a usage or config error: a bad flag or path, a source that is not Go, or an itos-cc.yaml that cannot be read"},
			{Code: cli.CodeEnvironment, Meaning: "--changed outside a git repository"},
		},
		Examples: []string{
			"itos-cc mutation gaps internal/board/board.go",
			"itos-cc mutation gaps --changed --json",
		},
	}
}
