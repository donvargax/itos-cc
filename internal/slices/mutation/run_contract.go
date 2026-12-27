package mutation

import "github.com/donvargax/itos-cc/internal/cli"

// Contract preserves the run command’s existing help contract.
func (Run) Contract() cli.Contract {
	return cli.Contract{
		About: runAbout,
		JSON: `"files": [{"file", "killed", "survived", "excepted", "uncovered", "ran",
   "reused", "baseline": "passed"|"failed"|"not-run", whether this run
   ran the file's own tests without any mutant: "passed" only when they
   ran and passed in this run, for it or for another file sharing its
   command, as a Go package's files do; "not-run" when none ran, as for a
   file whose mutants were all reused, which said "passed" before, or a
   Python, Kotlin or Dart file no test reaches (a script that checked for
   "passed" should accept "not-run", or check for "failed"), "mutants": [{"line", "column",
   "function", "original", "replacement",
   "outcome": "killed"|"survived"|"timeout"|"over-limit"|"uncovered",
   with "over-limit" "limit": "output"|"memory", "reused",
   "scope": "own"|"all-tests"|"listed"|"<test command>", for an
   excepted survivor "excepted": "its reason", where this run's coverage
   executed its line "coverage": ["in-process", "integration"], either or
   both, with scope "listed" "tests": ["<test ID>"], and for a flaky
   mutant "flaky": true and "outcomes": ["<outcome>", ...]}], when it has
   any "flaky", how many, in neither "killed" nor "survived", and with
   --since
   "judged": ["namespace#name"], and with --fail-fast "state":
   "completed"|"stopped"|"unattempted"|"blocked", "work",
   "cache": "complete"|"incomplete", every
   mutant "state":
   "completed"|"cancelled"|"unattempted"|"blocked", and "outcome" and
   "scope" for completed ones only}]; with --fail-fast, "stop":
   {"stopped", "rule", "subject"}, the problem's rule and subject keys, and
   "work": {"completed", "cancelled", "unattempted", "blocked"};
   when it removed any, "orphans": [{"file", "snapshot", "why"}], each
   snapshot whose source file was gone or excluded, "snapshot" its path
   from the project root, "why" "gone"|"excluded"; when it left any out,
   "not_built": [{"file", "platform": "<goos>/<goarch>"}], each Go file
   only another system builds, with --count too, its "file" from the
   repository's top; with
   --count, instead of "files" and "orphans":
   "sampling": {"budget", "eligible", "selected", "executed", "omitted",
   "seed" (none with --site), "algorithm" ("named" with --site), "commit",
   "since", "since_base",
   "assurance": "sampled"|"not-applicable",
   "completion": "completed"|"stopped"|"interrupted"|"not-applicable",
   "stop", "bounds", "uncommitted": ["<path>"]},
   "selected": [{"identity", "file", "line", "column", "function",
   "original", "replacement",
   "state": "judged"|"uncovered"|"blocked"|"failed"|"cancelled"|"unattempted",
   "outcome" (judged and uncovered sites only), with "over-limit"
   "limit": "output"|"memory", "scope", with scope
   "listed" "tests": ["<test ID>"], for an excepted survivor "excepted":
   "its reason", "reason", and the stages its trial ran, "stages":
   [{"name": "own"|"listed-baseline"|"listed",
   "state": "complete"|"failed"|"aborted", "outcome", "tests", "error"}],
   and for a site judged more than once (--repeat) "outcomes":
   ["<outcome>", ...], with "flaky": true when they are not all alike}],
   "subjects": {"judged": [{"file", "function"}], "omitted": [...]},
   "stages": [{"name", "state": "complete"|"failed"|"skipped"|"aborted", "error"}],
   and with --site "named": [{"argument", "identities": ["<identity>"]}],
   each argument in the order given with the mutants it named, and with
   --own-tests "own_tests": true; and when "ok" is true, "itos_proof":
   {"version": 1, "judged", "unit": "mutant", "files", "killed", "survived",
   "excepted", "uncovered"}, the summary itos's code proof logs: judged is
   every mutant with an outcome, uncovered and reused included, and with
   nothing judged every member but "version" is null, never a zero`,
		Rules: []string{
			"mutation.survived         a mutant survived: file, line, column, function, original, replacement; with --count or --site identity, which the message names and the fix's mutation except takes",
			"mutation.uncovered        with --fail-uncovered, or a mutant --site names, no test executes a mutant: file, line, column, function, original, replacement",
			"site.unmatched            a --site argument names no mutant of the commit, so nothing runs: argument, why: no-site|gone|changed (with hash)|excluded|not-built (with platform, exit 82)",
			"mutation.flaky            a mutant's runs differ from the outcome recorded, then agree, or those of one recorded flaky differ: file, line, column, function, original, replacement, recorded, outcome, outcomes, scope; with --count --repeat a site's runs are not all alike: file, line, column, function, original, replacement, identity, outcome, outcomes",
			"mutation.uncovered-statement with --fail-uncovered, a measured executable Go coverage block or Python, TypeScript, Kotlin or Dart line is uncovered: file, function, line",
			"mutation.coverage-missing  with --fail-uncovered, a Go, Python, TypeScript, Kotlin or Dart function lacks complete measured coverage evidence: file, function, line",
			"mutation.coverage-unsupported with --fail-uncovered, strict coverage reaches beyond the inventoried root: a Go workspace or outside replacement, an npm or yarn workspace, a pnpm workspace root package or a member depending on another, or a local dependency, pnpm override, includeBuild, Maven module or pub path dependency or override outside it: file, function, line",
			"coverage.tool-missing     with --fail-uncovered, a language's coverage tool, or its collector of the processes tests start (a coverage.py that does not start in them, no c8, no jacococli for the .exec files a JVM wrote), is missing where it has mutants to judge: language, dir",
			"coverage.measured-nothing with --fail-uncovered, a language's coverage command failed or wrote no report where it has mutants to judge: language, dir",
			"mutation.exception-stale  an exception in itos-cc.yaml no longer holds: file, function, line (none when the function or its file is gone, or its file excluded), column, original, replacement, why: killed|changed|gone|moved|excluded, with moved new_file, and with changed identity when one site is its mutant",
			"mutation.baseline-failed  the tests fail before any mutant: file, output, the head and tail of what they printed",
			"config.invalid            itos-cc.yaml cannot be read: file, and key for an exclude glob",
			"tests.list-failed         the list command of mutation.tests failed: command, exit_code",
			"tests.coverage-failed     the listed tests' coverage run failed without any mutant: command, exit_code",
			"tests.reach-failed        blood cannot list the tests that reach a Blood definition: command",
			"tests.selection-failed    a selection of listed tests fails without any mutant: ids, command, exit_code",
			"since.bad-ref             --since names no commit: ref",
			"since.no-git              --since outside a git repository",
			"flags.conflict            --since with --changed: flag",
			"flags.conflict            --fail-uncovered with --no-coverage, or strict Go, Python, TypeScript, Kotlin or Dart coverage with raw coverage flags: flag",
			"flags.conflict            --fail-uncovered=lines without --since: flag",
			"flags.conflict            --no-coverage-cache with --no-coverage, --use-existing-coverage, --coverage-command or --coverage-report: flag",
			"flags.conflict            --seed or --repeat without --count, or --count with a flag it refuses, --fail-fast included, or --site with one of those or --count, --seed or --since, or --own-tests without --site or with --all-tests: flag",
			"args.unexpected           a path beside --site: argument",
			"count.platform            --count or --site on a platform other than Linux and macOS, that is Windows (#29): platform",
			"fail-fast.platform        --fail-fast on a platform other than Linux and macOS, that is Windows (#29), before any command runs: platform",
			"count.no-git              --count outside a Git repository, or before its first commit",
			"count.unsupported-scope   --count over committed content it cannot judge, such as a symlink or a submodule",
			"count.preparation-failed  with --count, a runtime Git, tool, listing, coverage, conversion or baseline step failed before any mutant, or the private scratch directory is unusable (stage scratch): stage",
			"count.trial-failed        with --count, a selected mutant's trial could not run: file, line, column, function, original, replacement, identity",
			"mutation.cleanup-failed   an owned process group's cleanup did not finish by its deadline, its judgment left with no outcome: process_group, command",
			"interrupted               SIGINT or SIGTERM stopped the run, whose report keeps what it finished",
		},
		Exits: []cli.Exit{
			{Code: 0, Meaning: "the run completed with no finding under a declared rule, or with --report-only"},
			{Code: 1, Meaning: "under a declared rule and without --report-only, a mutant survived or is flaky, or is uncovered; coverage measured nothing where it has mutants to judge, an exception is stale, a file's tests fail before any mutant, the list command of mutation.tests failed, a selection of listed tests fails without any mutant, or with --count or --site a preparation step failed or a selected mutant is not judged"},
			{Code: cli.CodeUsage, Meaning: "a usage or config error: a bad flag or path, a --since ref that is no commit, --since with --changed, --fail-uncovered=lines without --since, a --count or --repeat below 1, --seed or --repeat without --count or --site, committed content --count cannot judge, a --site that names no mutant, or an itos-cc.yaml that cannot be read"},
			{Code: cli.CodeEnvironment, Meaning: "--changed or --since outside a git repository; with --fail-uncovered, a coverage tool missing where it has mutants to judge; --count or --site outside a Git repository with a commit, on Windows, or with a required tool missing; a --site in a file only another system builds; --fail-fast on Windows"},
		},
		Examples: []string{
			"itos-cc mutation run --changed",
			"itos-cc mutation run --since origin/main --fail-uncovered  # a branch's own commits, as a gate",
			"itos-cc mutation run --since origin/main --fail-uncovered=lines  # coverage of the changed lines alone",
			"itos-cc mutation run --all-tests --json                    # nightly",
			"itos-cc mutation run --count 20 --since origin/main        # a bounded fresh check of committed work (Linux and macOS)",
			"itos-cc mutation run --site board/board.go:5:11            # one mutant a report named, judged alone (Linux and macOS)",
			"itos-cc mutation run --changed --fail-fast                 # stop at the first survivor while fixing (Linux and macOS)",
		},
	}
}
