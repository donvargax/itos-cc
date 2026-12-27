// Package mutation is the mutation command group, a slice named for it,
// the first that is a group. Kong owns parsing; run, list, check, sample,
// except and show own their application/UI here. Their handler reads settings
// through mutants' SettingsReader at each original admission point and
// returns refusals as the sealed Failure set, which Run's classifier words
// with the exit codes cmd gave them.
//
// Command declares the group to cmd, which assembles it into its one model
// (ADR-0051), and Ports are the ports its handler is built over, which
// cmd's adapters satisfy.
//
// Whether a finding fails is decided after the run, from itos-cc.yaml's
// checks (domain.Checks), by Presentation.judge, which marks the rest
// advisory; a run stopping early takes the same rules.
package mutation

import "github.com/donvargax/itos-cc/internal/cli"

// Command is the mutation group as cmd assembles it: its name, the line the
// top-level help lists it by, and a fresh command line for each parser,
// whose seven children kong reads from CLI's fields.
var Command = cli.Declaration{
	Name: "mutation",
	Help: "mutation testing: do the tests notice small changes?",
	New:  func() any { return &CLI{} },
}

// CLI is one invocation's mutation group and its seven child commands.
type CLI struct {
	Run    Run    `cmd:"" help:"mutate each function and run its tests: are the mutants killed?"`
	List   List   `cmd:"" help:"list the mutation sites without running tests"`
	Check  Check  `cmd:"" help:"check the cached mutation results without running tests"`
	Sample Sample `cmd:"" help:"run a sample of the cached mutants again: do their outcomes hold?"`
	Except Except `cmd:"" help:"except an equivalent mutant, a survivor no test can kill, with a reason"`
	Show   Show   `cmd:"" help:"print where a mutant is and what it changes, running nothing"`
	Gaps   Gaps   `cmd:"" help:"judge each Go mutant by the tests that own its function, and say what to do about each gap"`
}

// Contract is the group's existing description and examples.
func (CLI) Contract() cli.Contract {
	return cli.Contract{About: `
Mutation testing: would the tests notice if this code were wrong? mutation run
changes one operator, boolean, or 0/1 at a time inside each function and runs
the tests; mutation list lists those changes, the mutation sites, without
running any test; mutation check says whether the results mutation run
cached are there, fresh, and passing, without running any test either;
mutation sample runs a few of the cached mutants again and fails when an
outcome differs from the one recorded; mutation except excepts an
equivalent mutant, a survivor no test can kill, in itos-cc.yaml, with the
reason no test can; mutation show says where the mutant an identity
names is and what it changes, without running any test; and mutation gaps
judges the mutants of Go sources only by the tests that own each function,
never by the clock, and says what to do next about each it does not kill. The sources
itos-cc.yaml's exclude names, globs from the project root such as
**/porttest/**, are none of theirs, however they
are chosen; a test never is.`, Examples: []string{
		"itos-cc mutation run --changed",
		"itos-cc mutation list src/billing/invoice.ts",
		"itos-cc mutation check --since origin/main --fail-uncovered",
		"itos-cc mutation sample --count 20",
		"itos-cc mutation except src/board.ts:3:13 --reason 'c is set again before it is read'",
		"itos-cc mutation gaps internal/board/board.go",
	}}
}

// Gaps judges Go mutants by their owners and prints the gaps, report-only.
type Gaps struct {
	cli.Selection
	cli.NoPast
	JSON bool `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
}

// Run declares mutation run's flags in their original help order. Workers
// comes from the process boundary, supplied as a Kong variable.
type Run struct {
	cli.Selection
	cli.NoPast
	NoCoverage          bool        `name:"no-coverage" help:"skip coverage; complexity only"`
	NoCoverageCache     bool        `name:"no-coverage-cache" help:"measure coverage, the listed tests' and each file's own tests', never reusing or keeping it in .metrics/coverage/cache"`
	UseExistingCoverage bool        `help:"read reports already on disk instead of running tests"`
	AllTests            bool        `help:"run the whole test suite, integration and end-to-end tests included"`
	CoverageCommand     string      `placeholder:"CMD" help:"run this shell command instead of the per-language commands (with --coverage-report)"`
	CoverageReport      []string    `placeholder:"FILE" sep:"none" help:"read this LCOV, Go cover profile, or JaCoCo XML report"`
	Workers             int         `placeholder:"N" default:"${mutation_workers}" help:"mutants run at the same time"`
	MutateAll           bool        `help:"rerun killed mutants of unchanged functions too"`
	TimeoutFactor       float64     `placeholder:"N" default:"10" help:"a mutant times out after N times the baseline duration, plus 5s"`
	OutputFactor        float64     `placeholder:"N" default:"10" help:"a mutant is killed once its tests write more than N times the baseline's output, plus 16 MiB"`
	MemoryFactor        float64     `placeholder:"N" default:"4" help:"a mutant is killed once its tests hold more than N times the baseline's peak memory, plus 256 MiB; Linux"`
	TestCommand         string      `placeholder:"CMD" help:"shell command that runs the tests, instead of the per-language default"`
	NoAnnotate          bool        `name:"no-annotate" help:"do not write the summary comment into source files"`
	Since               string      `placeholder:"REF" help:"judge only the functions the commits since REF changed (git diff REF...HEAD)"`
	FailUncovered       *cli.Choice `enum:"functions,lines" help:"fail on uncovered mutants, executable Go coverage blocks and executable Python, TypeScript, Kotlin and Dart lines; =lines, with --since, only on the lines the range changed"`
	ReportOnly          bool        `help:"report every finding without failing on it, declared ones included"`
	FailFast            bool        `help:"stop at the first actionable failure, cancelling the work still running; Linux and macOS"`
	Count               int         `placeholder:"N" help:"judge at most N committed mutation sites freshly, drawn across the whole selection; Linux and macOS"`
	Seed                string      `placeholder:"TEXT" help:"with --count, seed the draw with TEXT instead of the HEAD commit's id"`
	Repeat              int         `placeholder:"N" default:"1" help:"with --count or --site, run each trial N times; outcomes not all alike are mutation.flaky"`
	Site                []string    `placeholder:"SITE" sep:"none" help:"judge only the mutants SITE names, freshly: <file>:<line>:<column>, or an identity as a counted run reports it; Linux and macOS"`
	OwnTests            bool        `name:"own-tests" help:"with --site, judge the named mutants by their own tests alone: no test mutation.tests lists runs, nor is its reach measured"`
	JSON                bool        `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
}

// List lists sites without running tests.
type List struct {
	cli.Selection
	cli.NoPast
	JSON bool `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
}

// Check reads cached judgments, optionally requiring coverage evidence.
type Check struct {
	cli.Selection
	cli.NoPast
	Since         *string     `placeholder:"REF" help:"check only the functions the commits since REF changed (git diff REF...HEAD)"`
	FailUncovered *cli.Choice `enum:"functions,lines" help:"fail on uncovered mutants, executable Go coverage blocks and executable Python, TypeScript, Kotlin and Dart lines; =lines, with --since, only on the lines the range changed"`
	ReportOnly    bool        `help:"report every finding without failing on it, declared ones included"`
	JSON          bool        `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
}

// Sample declares the recorded-result sampling command. Since and Seed are
// nil when omitted, so an explicit empty one stays distinct.
type Sample struct {
	cli.Selection
	cli.NoPast
	Since         *string `placeholder:"REF" help:"sample only the functions the commits since REF changed (git diff REF...HEAD)"`
	Count         int     `placeholder:"N" default:"20" help:"how many mutants to run, at least 1"`
	Seed          *string `placeholder:"TEXT" help:"seed the draw with TEXT instead of the HEAD commit's id"`
	Repeat        int     `placeholder:"N" default:"1" help:"run each sampled mutant N times; outcomes not all alike are mutation.flaky"`
	Workers       int     `placeholder:"N" default:"${mutation_workers}" help:"mutants run at the same time"`
	TimeoutFactor float64 `placeholder:"N" default:"10" help:"a mutant times out after N times the baseline duration, plus 5s"`
	OutputFactor  float64 `placeholder:"N" default:"10" help:"a mutant is killed once its tests write more than N times the baseline's output, plus 16 MiB"`
	MemoryFactor  float64 `placeholder:"N" default:"4" help:"a mutant is killed once its tests hold more than N times the baseline's peak memory, plus 256 MiB; Linux"`
	TestCommand   string  `placeholder:"CMD" help:"shell command that runs the tests for every mutant, instead of its recorded scope"`
	AllTests      bool    `help:"run the whole test suite for every mutant, instead of its recorded scope"`
	ReportOnly    bool    `help:"report mismatches and flaky outcomes without failing on them"`
	JSON          bool    `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
}

// Except accepts a site or renews the current exception entries. Reason is
// nil when omitted, so an explicit empty one stays distinct.
type Except struct {
	Reason *string  `placeholder:"TEXT" help:"why no test can kill the mutant; required, but for a site that re-points a stale entry, which keeps its reason, and with --renew, --prune or --rehash"`
	Renew  bool     `help:"renew each stale entry whose mutant is unchanged, after mutation run, keeping its reason"`
	Prune  bool     `help:"remove each entry stale as gone, killed or excluded, after mutation run"`
	Rehash bool     `help:"carry each entry written under itos-cc's previous hash over to its hash now, running nothing"`
	JSON   bool     `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
	Site   []string `arg:"" optional:"" name:"site" help:"the recorded survivor’s file, line and column, or its identity as mutation run --count reports it"`
}

// Synopsis retains except's two alternative invocation forms.
func (Except) Synopsis() string {
	return "<file>:<line>:<column>|<identity> --reason TEXT [options] | --renew [options] | --prune [options] | --rehash [options]"
}

// Show says where the mutant an identity names is. Identity holds what the
// line gave, so the slice words a missing or a second one itself, as Except
// does its Site.
type Show struct {
	JSON     bool     `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
	Identity []string `arg:"" optional:"" name:"identity" help:"the mutant's identity as mutation run --count reports it"`
}

// Synopsis names the one identity Show takes.
func (Show) Synopsis() string { return "<identity> [options]" }
