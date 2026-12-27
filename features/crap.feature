Feature: CRAP scores
  "Which functions are complex and under-tested?" Each function scores
  CRAP = CC² × (1 − coverage)³ + CC. 1–5 is low risk, 5–30 is worth a look,
  and above 30 is complex and under-tested.

  # smoke: the CRAP formula itself, the file's point, scored without running tests
  @ID-CRAP-01 @smoke
  Scenario Outline: The CRAP formula
    Given a function with complexity <cc> and <coverage>% coverage
    When it is scored
    Then its CRAP score is <crap>

    Examples:
      | cc | coverage | crap  |
      | 1  | 0        | 2.0   |
      | 5  | 100      | 5.0   |
      | 5  | 0        | 30.0  |
      | 10 | 50       | 22.5  |
      | 10 | 0        | 110.0 |

  # Binary-only for good: which commands the runner picks and where their
  # output goes are the coverage tools' adapter's, held against the real tools.
  @ID-CRAP-02 @binary-only
  Scenario: Scoring a project runs its tests with coverage first
    Given a project with tests
    When I run "itos-cc crap"
    Then each language's coverage command runs, with its output on stderr
    And stdout is a table with the columns CRAP, CC, and COV%
    And each row names the function as "namespace#name  file:line"
    And rows are sorted from the highest CRAP score down

  @ID-CRAP-03
  Scenario: Functions without coverage are listed last
    Given a function that no coverage report applies to
    When I run "itos-cc crap"
    Then its CRAP and COV% are shown as "N/A"
    And it is listed after every scored function, by complexity

  @ID-CRAP-04 @language-tools
  Scenario: A file the tests never load counts as uncovered
    Given coverage measured other Python files in the project
    And the report never mentions src/unused.py
    When I run "itos-cc crap"
    Then the functions of src/unused.py have 0% coverage

  # crap-unloaded-measured: coverage counted a plan as measured-nothing
  # whenever its report named none of the plan's files, so crap --threshold
  # over a file no test loads, alone, failed as coverage.measured-nothing,
  # "Run the tests and fix them", though the run succeeded; read from the
  # code while building unloaded-file-uncovered, not yet reproduced:
  # reproduce it first. Decided by the coordinator on 2026-10-07, as
  # unloaded-file-uncovered decided for mutation run (ID-MUT-105): a coverage
  # command that ran for the file's language (every command exited 0 and
  # wrote its report, Report.Measures) measured that language, so its files
  # the report never names are untested, at 0%, as ID-CRAP-04 scores them
  # when other files are measured. A command that failed still measures
  # nothing (ID-CRAP-11).
  @crap-unloaded-measured @ID-CRAP-14 @language-tools
  Scenario: A file no test loads, scored alone, is untested, not unmeasured
    Given a TypeScript project whose tests import src/board.ts but never src/unused.ts, whose functions are simple
    When I run "itos-cc crap --threshold 30 src/unused.ts"
    Then the functions of src/unused.ts have 0% coverage
    And no "coverage.measured-nothing" problem is reported
    And the exit code is 0
    # with no branch, a function at 0% scores 2, under the threshold

  @ID-CRAP-05
  Scenario: A language the tests did not measure is unknown, not uncovered
    Given the coverage report mentions no Kotlin file
    When I run "itos-cc crap"
    Then the Kotlin functions have no CRAP score

  @ID-CRAP-06
  Scenario: Only the worst functions
    When I run "itos-cc crap --top 20"
    Then only the 20 highest-scoring functions are printed
    But .metrics/crap.json still records every function

  @ID-CRAP-07
  Scenario: JSON output
    When I run "itos-cc crap --json"
    Then stdout is one object with "schema": 1, "ok", "entries", and "unmeasured"
    And each entry has namespace, name, language, file, start_line, end_line, complexity, coverage, and crap
    And each unmeasured build root has dir, language, cause, and reason

  @ID-CRAP-08
  Scenario: Every run writes a snapshot
    When I run "itos-cc crap"
    Then .metrics/crap.json holds every scored function

  @ID-CRAP-09
  Scenario: Failing a build on a threshold
    Given a function scores 42.0
    When I run "itos-cc crap --threshold 30"
    Then stderr says "itos-cc: board#place scores 42.0, above the threshold 30.0. Cover it with tests or split it."
    And it says so for every function above the threshold, each a "crap.threshold" problem with file, line, function, crap, and threshold
    And the exit code is 1

  @ID-CRAP-10
  Scenario: Staying under the threshold
    Given every function scores 30 or less
    When I run "itos-cc crap --threshold 30"
    Then the exit code is 0

  @ID-CRAP-11
  Scenario Outline: A threshold is not passed by code coverage could not measure
    Given a project whose <problem>
    When I run "itos-cc crap --threshold 30"
    Then its functions show "N/A"
    And the problem is "<rule>", with <names>
    And the exit code is <code>

    Examples:
      | problem                                         | rule                       | names            | code |
      | tests do not compile                            | coverage.measured-nothing  | dir and language | 1    |
      | coverage tool is not installed                  | coverage.tool-missing      | dir and language | 82   |
      | report is missing, with --use-existing-coverage | coverage.no-report         | dir and language | 82   |
      | --coverage-report cannot be read                | coverage.report-unreadable | report           | 80   |
    # N/A is not 0%: a broken test setup is not untested code, but it must
    # not pass the gate

  @ID-CRAP-12
  Scenario: Without a threshold, coverage that could not be measured is a warning
    Given a Go project whose tests do not compile
    When I run "itos-cc crap"
    Then stderr says "itos-cc: no coverage for <dir> (go): ..."
    And the exit code is 0

  # slice-47, crap-go-test-timeout (T-190; 2026-10-24, a coordinator's call
  # inside the item): crap's Go coverage run is go test, whose -timeout of
  # 10 minutes per package cut cmd/itos-cc and features short on a loaded
  # machine; crap printed only "coverage: go: exit status 1" in the test
  # output and the module read N/A with no word why. crap passes no -timeout
  # of its own and adds no flag (GOFLAGS already sets it, as the nightly
  # does); when go test reports a package timed out, crap's no-coverage
  # warning names that package and the limit, and suggests raising it
  # through GOFLAGS. Exit codes and N/A are unchanged. The fixture's test
  # outlives a one-second limit given through GOFLAGS, so the scenario takes
  # seconds. Before this item the warning named no timeout, failing at the
  # stderr step.
  @slice-47 @ID-CRAP-15
  Scenario: A Go package whose tests time out says so in crap's warning
    Given a Go project whose package example.com/slow has a test that sleeps 3 seconds
    When itos-cc runs with "crap" and the environment "GOFLAGS=-timeout=1s"
    Then stderr says "itos-cc: no coverage for" and names example.com/slow, "timed out after 1s" and "GOFLAGS=-timeout="
    And the exit code is 0

  @ID-CRAP-13
  Scenario: Nothing to score
    Given the selection holds no production source files
    When I run "itos-cc crap"
    Then stderr says "itos-cc: no source files to score"
    And the exit code is 0

  # slice-112 (#133, the person 2026-12-26): what itos-cc.yaml declares is
  # held, --report-only is the one switch that warns, and with nothing
  # declared crap only measures. checks.crap_threshold is the declared rule:
  # a score strictly above it fails, 0 is a threshold and no key is none.
  # --threshold N is a one-run declaration over the file, as coverage floors
  # --floor is. --report-only keeps the score and the finding and exits 0,
  # while coverage that could not be measured keeps its status, since the
  # threshold cannot be checked for it. --top only limits the display.
  # Before the slice the file refuses the key and crap has no --report-only.
  @slice-112 @ID-CRAP-16 @wip
  Scenario: A declared threshold is held with no flag
    Given a function scores 42.0
    And itos-cc.yaml holds 'checks: {crap_threshold: 30}'
    When I run "itos-cc crap"
    Then stderr says "itos-cc: board#place scores 42.0, above the threshold 30.0. Cover it with tests or split it."
    And the exit code is 1

  @slice-112 @ID-CRAP-17 @wip
  Scenario: --report-only warns about a declared threshold
    Given a function scores 42.0
    And itos-cc.yaml holds 'checks: {crap_threshold: 30}'
    When I run "itos-cc crap --report-only --json"
    Then the exit code is 0
    And its JSON output has "ok" equal to true
    And its JSON output has "problems.0.rule" equal to "crap.threshold"
    And its JSON output has "problems.0.threshold" equal to 30

  @slice-112 @ID-CRAP-18 @wip
  Scenario: With no declared threshold crap only measures
    Given a function scores 42.0
    When I run "itos-cc crap --report-only"
    Then the exit code is 0
    And its error output does not say "above the threshold"
    When I run "itos-cc crap"
    Then the exit code is 0
    And its error output does not say "above the threshold"

  @slice-112 @ID-CRAP-19 @wip
  Scenario Outline: --threshold declares the run's threshold over the file, and 0 is one
    Given a function scores 42.0
    And itos-cc.yaml holds 'checks: {crap_threshold: <declared>}'
    When I run "itos-cc crap <flags>"
    Then the exit code is <code>

    Examples:
      | declared | flags                          | code |
      | 30       | --threshold 500                | 0    |
      | 500      | --threshold 30                 | 1    |
      | 500      |                                | 0    |
      | 0        |                                | 1    |
      | 30       | --threshold 30 --report-only   | 0    |
      | 500      | --threshold 30 --report-only   | 0    |

  @slice-112 @ID-CRAP-20 @wip
  Scenario: A score that ties the declared threshold passes
    Given a function scores 42.0
    And itos-cc.yaml holds 'checks: {crap_threshold: 42}'
    When I run "itos-cc crap --top 1"
    Then its error output says "board#score scores"
    And its error output does not say "board#place scores"
    And the exit code is 1

  @slice-112 @ID-CRAP-21 @wip
  Scenario Outline: --report-only does not pass a threshold coverage could not check
    Given a project whose <problem>
    And "board/itos-cc.yaml" holds:
      """
      checks: {crap_threshold: 30}
      """
    And "web/itos-cc.yaml" holds:
      """
      checks: {crap_threshold: 30}
      """
    When I run "itos-cc crap --report-only --json"
    Then the problem is "<rule>"
    And the exit code is <code>

    Examples:
      | problem                                         | rule                       | code |
      | tests do not compile                            | coverage.measured-nothing  | 1    |
      | coverage tool is not installed                  | coverage.tool-missing      | 82   |
      | report is missing, with --use-existing-coverage | coverage.no-report         | 82   |

  @slice-112 @ID-CRAP-22 @wip
  Scenario: A threshold that is no number is refused with an example
    Given a function scores 42.0
    And itos-cc.yaml holds 'checks: {crap_threshold: high}'
    When I run "itos-cc crap --report-only --json"
    Then the problem is "config.invalid"
    And its fix says "checks: {crap_threshold: 30}"
    And the exit code is 80
