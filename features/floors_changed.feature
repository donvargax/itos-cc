Feature: Coverage changed
  "Which lines of this pull request does no scenario cover?" itos-cc coverage
  changed --base REF measures a Go project's coverage as coverage floors does
  (what its scenario command's binaries ran, and no unit test), then keeps the lines the working tree adds or changes
  against REF's merge base with HEAD, read from git diff -U0, and reports
  those no scenario runs, as ranges of consecutive lines per file, worst first:
  the largest range first, then by file and line. A line that holds no
  statement, a comment or a blank line, is never reported, and a deleted line
  is no changed line.

  It is report-only: it never holds a floor and exits 0 whenever it could
  measure, however many ranges it reports. A base that is no commit, or a
  folder that is no git repository, stops it before any test runs. With no
  scenario command, from itos-cc.yaml or --scenario-command, it refuses and
  names the setting. --count takes what counts, as in coverage floors:
  scenarios, the default, units, or scenarios,units.

  Under GitHub Actions (GITHUB_ACTIONS=true) each range is a ::warning
  workflow annotation on the pull request's Files changed view, with file,
  line, endLine and title properties, worst first and no more than ten, the
  most GitHub shows a step; the verdict line says how many were annotated.
  Wherever GITHUB_STEP_SUMMARY names a file, a Markdown table of every range,
  past the ten too, is appended to it. Elsewhere each range is a text line,
  file:first-last, and --json prints one object with every range.

  Rule: Uncovered changed lines are reported as ranges, never failing the run

    # smoke: a pull request's uncovered function is annotated, and the summary lists it
    @slice-100 @ID-CHG-01 @binary-only @smoke
    Scenario: A pull request that adds one covered and one uncovered function gets one annotation and a summary table
      Given the Go module "pr": its commit tagged "base" holds Add, and the change adds Double, which a scenario runs, and Triple, which none does
      And "summary.md" holds:
        """
        an earlier step's summary
        """
      When itos-cc runs with "coverage changed --base base" and the environment "GITHUB_ACTIONS=true;GITHUB_STEP_SUMMARY=summary.md"
      Then its standard output holds 1 line starting with "::warning"
      And its standard output says "::warning file=calc/calc.go,line=13,endLine=14,title=Uncovered changed lines::No test covers these 2 changed lines"
      And its standard output does not say "line=7"
      And its standard output says "1 range of uncovered changed lines (2 lines) in 1 file"
      And the file "summary.md" says "| `calc/calc.go` | 13-14 | 2 |"
      And the file "summary.md" holds 1 line starting with "| `"
      And the exit code is 0

    @slice-100 @ID-CHG-02 @binary-only
    Scenario: With more ranges than the cap the annotations stop at the cap and the summary lists them all
      Given the Go module "wide": its commit tagged "base" holds Add, and the change adds twelve functions that no scenario runs, each alone on a line
      And "summary.md" holds:
        """
        an earlier step's summary
        """
      When itos-cc runs with "coverage changed --base base" and the environment "GITHUB_ACTIONS=true;GITHUB_STEP_SUMMARY=summary.md"
      Then its standard output holds 10 lines starting with "::warning"
      And its standard output says "::warning file=wide/wide.go,line=4,endLine=4,"
      And its standard output does not say "line=34,"
      And its standard output says "10 of 12 ranges are annotated"
      And the file "summary.md" holds 12 lines starting with "| `"
      And the file "summary.md" says "| `wide/wide.go` | 37 | 1 |"
      And the exit code is 0

    @slice-100 @ID-CHG-03 @binary-only
    Scenario: Outside GitHub Actions the ranges are text and the run exits 0
      Given the Go module "pr": its commit tagged "base" holds Add, and the change adds Double, which a scenario runs, and Triple, which none does
      When itos-cc runs with "coverage changed --base base" and the environment "GITHUB_ACTIONS=;GITHUB_STEP_SUMMARY="
      Then its standard output says "calc/calc.go:13-14: 2 changed lines no test covers"
      And its standard output says "1 range of uncovered changed lines (2 lines) in 1 file"
      And its standard output does not say "::warning"
      And its standard output does not say "calc/calc.go:7"
      And the exit code is 0

    @slice-100 @ID-CHG-04 @binary-only
    Scenario: Nothing changed after the base reports no range
      Given the Go module "pr": its commit tagged "base" holds Add, and the change adds Double, which a scenario runs, and Triple, which none does
      When I run "itos-cc coverage changed --base HEAD"
      Then its standard output says "no changed line is uncovered"
      And its standard output does not say "calc/calc.go"
      And the exit code is 0

    @slice-100 @ID-CHG-05 @binary-only
    Scenario: The ranges in --json
      Given the Go module "pr": its commit tagged "base" holds Add, and the change adds Double, which a scenario runs, and Triple, which none does
      When I run "itos-cc coverage changed --base base --json"
      Then stdout is one object with "schema": 1, "ok", "base", "ranges", "summary"
      And the ranges are calc/calc.go 13 to 14, 2 lines
      And the summary counts 1 range, 2 lines and 1 file
      And the exit code is 0

    @slice-100 @ID-CHG-06 @binary-only
    Scenario: A base that is no commit stops the run before any test runs
      Given the Go module "pr": its commit tagged "base" holds Add, and the change adds Double, which a scenario runs, and Triple, which none does
      When I run "itos-cc coverage changed --base no-such-ref"
      Then the problem is "coverage.bad-base", with flag "--base"
      And its error output says "no-such-ref"
      And its standard output does not say "changed line"
      And the exit code is 80

    @slice-101 @ID-CHG-07 @binary-only
    Scenario: With no scenario command the run is refused, naming the setting
      Given the Go module "pr": its commit tagged "base" holds Add, and the change adds Double, which a scenario runs, and Triple, which none does
      And the file "itos-cc.yaml":
        """
        coverage:
          default_floor: 50
        """
      When I run "itos-cc coverage changed --base base"
      Then the problem is "coverage.no-scenario-command"
      And its error output says "coverage.scenario_command"
      And its standard output does not say "changed line"
      And the exit code is 80

    @slice-101 @ID-CHG-08 @binary-only
    Scenario: With --count units the unit tests count and no scenario command is needed
      Given the Go module "pr": its commit tagged "base" holds Add, and the change adds Double, which a scenario runs, and Triple, which none does
      And the file "itos-cc.yaml":
        """
        coverage:
          default_floor: 50
        """
      When I run "itos-cc coverage changed --base base --count units"
      Then its standard output says "calc/calc.go:13-14: 2 changed lines no test covers"
      And its standard output does not say "coverage.scenario_command"
      And the exit code is 0

    @slice-102 @ID-CHG-09 @binary-only @wip
    Scenario: A scenario command that passes and wrote no coverage data fails the run, naming what counts
      Given the Go module "pr": its commit tagged "base" holds Add, and the change adds Double, which a scenario runs, and Triple, which none does
      When I run "itos-cc coverage changed --base base --scenario-command 'exit 0'"
      Then the problem is "coverage.no-scenario-counters"
      And its error output says "go build -cover"
      And its standard output does not say "changed line"
      And the exit code is 1
