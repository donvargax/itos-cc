Feature: Coverage floors
  "Does every package hold its own floor?" itos-cc coverage floors runs a Go
  project's scenario command, then holds each package to a floor of its own,
  on what the scenarios reached alone. The command runs against the project's
  own binaries, built once with go build -cover into a folder the command puts
  first on PATH and names in ITOS_CC_COVERAGE_BIN, with GOCOVERDIR set to the
  folder the binaries write to; go test's own -exec replacement of GOCOVERDIR
  is bridged, so a go test that launches a binary reaches the measurement too.
  A statement counts as covered when a scenario's binary ran it. The
  module's unit tests are not run and not counted: a package only its unit
  tests reach is at 0%, as one with no test is, and a statement no scenario
  reaches is listed at 0% too. With no scenario command, from itos-cc.yaml or
  --scenario-command, the command refuses and names the setting.

  --count takes a list of what counts: scenarios, the default, units, or
  scenarios,units. With units in the list the module's unit tests run with
  go test -coverpkg=./... and their counters are merged by statement block
  with the scenarios', a statement either ran counting once. --count units
  alone needs no scenario command, and runs none. There is no itos-cc.yaml
  key for it: only the flag adds the unit tests.

  Where the language lives. Floors are held on the coverage domain's Report,
  never on a coverage file: the command reads no Go cover profile. How a
  language is measured, its tools, its profile format and the folder its
  binaries write to (GOCOVERDIR, go test, go tool covdata), is the
  measurement's alone, behind a Measurer that returns the merged Report;
  merging is the coverage domain's, by piece. A collector for another
  language is a Measurer of its own, and is not part of this feature (issue
  95).

  A figure is rounded to one decimal before it is compared, so 79.96% meets a
  floor of 80. A package with no statement is left out. A package under no
  floor is shown and never fails. Floors are in itos-cc.yaml:

    coverage:
      scenario_command: go test -tags scenarios ./features
      default_floor: 50
      floors:
        - paths: ["price", "internal/**/domain"]
          floor: 60

  paths are doublestar globs of a package's folder from the module root, the
  first entry that matches a package gives its floor, and default_floor is
  the floor of every package no entry matches; with none, such a package has no
  floor. --floor, --scenario-command and --report-only override the file's
  keys. With --report-only no floor is held: the figures are printed and the
  exit code is 0.

  Rule: Each package is held to its floor, on what the scenarios reach alone

    # smoke: a scenario's child process reaches the merged figure
    @slice-96 @ID-FLR-01 @binary-only @smoke
    Scenario: A statement a scenario's binary runs counts, and its unit test adds nothing
      Given the Go module "quotes": price has three statements, the quote binary runs two of them and its unit test runs one of those, and stock has two statements and no test
      And the file "itos-cc.yaml":
        """
        coverage:
          scenario_command: go test -tags scenarios ./features
          floors:
            - paths: ["price"]
              floor: 60
        """
      When I run "itos-cc coverage floors"
      Then its standard output says "price"
      And its standard output says "66.7%"
      And its standard output says "2 of 3 statements"
      And its standard output says "stock"
      And its standard output says "0.0%"
      And its standard output says "all 1 package under a floor meet it"
      And the exit code is 0

    @slice-96 @ID-FLR-02 @binary-only
    Scenario: A well covered package does not hide one below its floor
      Given the Go module "pooled": the pool binary runs all eight statements of package a and one of the two of package b, and unit tests run every statement of both
      And the file "itos-cc.yaml":
        """
        coverage:
          scenario_command: go test -tags scenarios ./features
          default_floor: 80
        """
      When I run "itos-cc coverage floors"
      Then its error output says "b is at 50.0%, below its floor of 80.0% (1 of 2 statements)"
      And its error output does not say "a is at"
      And its standard output says "a"
      And its standard output says "100.0%"
      And the exit code is 1

    @slice-96 @ID-FLR-03 @binary-only
    Scenario: No package under any floor passes and says so
      Given the Go module "pooled": the pool binary runs all eight statements of package a and one of the two of package b, and unit tests run every statement of both
      And the file "itos-cc.yaml":
        """
        coverage:
          scenario_command: go test -tags scenarios ./features
          floors:
            - paths: ["internal/**/domain"]
              floor: 90
        """
      When I run "itos-cc coverage floors"
      Then its standard output says "no package is under a floor"
      And its standard output says "b"
      And its standard output says "50.0%"
      And the exit code is 0

    @slice-96 @ID-FLR-04 @binary-only
    Scenario: A package with statements no scenario reaches is below its floor, and one with no statement is left out
      Given the Go module "quotes": price has three statements, the quote binary runs two of them and its unit test runs one of those, and stock has two statements and no test
      And the file "itos-cc.yaml":
        """
        coverage:
          scenario_command: go test -tags scenarios ./features
          default_floor: 20
        """
      When I run "itos-cc coverage floors"
      Then its error output says "stock is at 0.0%, below its floor of 20.0% (0 of 2 statements)"
      And its standard output does not say "kinds"
      And the exit code is 1

    @slice-96 @ID-FLR-05 @binary-only
    Scenario: Report only prints the figures and holds no floor
      Given the Go module "quotes": price has three statements, the quote binary runs two of them and its unit test runs one of those, and stock has two statements and no test
      When I run "itos-cc coverage floors --report-only --floor 90 --scenario-command 'go test -tags scenarios ./features'"
      Then its standard output says "price"
      And its standard output says "66.7%"
      And its standard output says "report only: no floor is held"
      And the exit code is 0

    @slice-96 @ID-FLR-06 @binary-only
    Scenario: The figures in --json
      Given the Go module "quotes": price has three statements, the quote binary runs two of them and its unit test runs one of those, and stock has two statements and no test
      When I run "itos-cc coverage floors --json --floor 20 --scenario-command 'go test -tags scenarios ./features'"
      Then stdout is one object with "schema": 1, "ok", "packages", "summary"
      And each package has its name, statements, covered, percent, floor and status
      And the exit code is 1

    @slice-96 @ID-FLR-07 @binary-only
    Scenario: A failing scenario command is reported as it failed
      Given the Go module "quotes": price has three statements, the quote binary runs two of them and its unit test runs one of those, and stock has two statements and no test
      When I run "itos-cc coverage floors --scenario-command 'exit 3'"
      Then the problem is "coverage.scenario-failed"
      And its error output says "exited 3"
      And the exit code is 1

    @slice-96 @ID-FLR-08 @binary-only
    Scenario: A scenario command that is a go test with -cover still reaches the measurement
      Given the Go module "quotes": price has three statements, the quote binary runs two of them and its unit test runs one of those, and stock has two statements and no test
      When I run "itos-cc coverage floors --scenario-command 'go test -cover -tags scenarios ./features'"
      Then its standard output says "price: 66.7%, 2 of 3 statements"
      And its standard output says "cmd/quote: 100.0%, 1 of 1 statements"
      And the exit code is 0

    @slice-101 @ID-FLR-09 @binary-only
    Scenario: A package only its unit tests reach is at 0% and fails its floor, and one a scenario reaches passes
      Given the Go module "mixed": package tested has two statements that only its unit test runs, and package reached has two that only the reach binary runs
      And the file "itos-cc.yaml":
        """
        coverage:
          scenario_command: go test -tags scenarios ./features
          default_floor: 50
        """
      When I run "itos-cc coverage floors"
      Then the problem is "coverage.below-floor", with argument "tested"
      And its error output says "tested is at 0.0%, below its floor of 50.0% (0 of 2 statements)"
      And its error output does not say "reached is at"
      And its standard output says "reached: 100.0%, 2 of 2 statements"
      And the exit code is 1

    @slice-101 @ID-FLR-10 @binary-only
    Scenario: The module's unit tests are not run
      Given the Go module "failing", whose unit test fails
      When I run "itos-cc coverage floors --report-only --scenario-command 'go test -tags scenarios ./features'"
      Then its standard output says "p: 100.0%, 1 of 1 statements"
      And its error output does not say "FAIL"
      And the exit code is 0

    @slice-101 @ID-FLR-11 @binary-only
    Scenario: With no scenario command the run is refused, naming the setting
      Given the Go module "quotes": price has three statements, the quote binary runs two of them and its unit test runs one of those, and stock has two statements and no test
      When I run "itos-cc coverage floors"
      Then the problem is "coverage.no-scenario-command"
      And its error output says "coverage.scenario_command"
      And its standard output does not say "price"
      And the exit code is 80

    @slice-101 @ID-FLR-12 @binary-only
    Scenario: --unit-only is no longer a flag
      Given the Go module "quotes": price has three statements, the quote binary runs two of them and its unit test runs one of those, and stock has two statements and no test
      When I run "itos-cc coverage floors --unit-only"
      Then the problem is "flags.unknown", with flag "--unit-only"
      And the exit code is 80

    @slice-101 @ID-FLR-13 @binary-only
    Scenario: With --count scenarios,units the package only its unit tests reach passes again
      Given the Go module "mixed": package tested has two statements that only its unit test runs, and package reached has two that only the reach binary runs
      And the file "itos-cc.yaml":
        """
        coverage:
          scenario_command: go test -tags scenarios ./features
          default_floor: 50
        """
      When I run "itos-cc coverage floors --count scenarios,units"
      Then its standard output says "tested: 100.0%, 2 of 2 statements"
      And its standard output says "reached: 100.0%, 2 of 2 statements"
      And the exit code is 0

    @slice-101 @ID-FLR-14 @binary-only
    Scenario: --count units alone needs no scenario command and counts the unit tests only
      Given the Go module "quotes": price has three statements, the quote binary runs two of them and its unit test runs one of those, and stock has two statements and no test
      When I run "itos-cc coverage floors --count units"
      Then its standard output says "price: 33.3%, 1 of 3 statements"
      And its standard output says "stock: 0.0%, 0 of 2 statements"
      And its standard output does not say "cmd/quote: 100.0%"
      And the exit code is 0

    @slice-101 @ID-FLR-15 @binary-only
    Scenario: With scenarios in the list and no scenario command the run is still refused
      Given the Go module "quotes": price has three statements, the quote binary runs two of them and its unit test runs one of those, and stock has two statements and no test
      When I run "itos-cc coverage floors --count scenarios,units"
      Then the problem is "coverage.no-scenario-command"
      And its error output says "coverage.scenario_command"
      And the exit code is 80

    @slice-101 @ID-FLR-16 @binary-only
    Scenario: With units in the list a failing unit test is reported as it failed
      Given the Go module "failing", whose unit test fails
      When I run "itos-cc coverage floors --count units"
      Then the problem is "coverage.tests-failed"
      And its error output says "FAIL"
      And the exit code is 1

    @slice-102 @ID-FLR-17 @binary-only @wip
    Scenario: A scenario command that passes and wrote no coverage data fails the run, naming what counts
      Given the Go module "quotes": price has three statements, the quote binary runs two of them and its unit test runs one of those, and stock has two statements and no test
      When I run "itos-cc coverage floors --scenario-command 'exit 0'"
      Then the problem is "coverage.no-scenario-counters"
      And its error output says "go build -cover"
      And its error output says "GOCOVERDIR"
      And its error output says "ITOS_CC_COVERAGE_BIN"
      And its standard output does not say "price"
      And the exit code is 1

    @slice-102 @ID-FLR-18 @binary-only @wip
    Scenario: A binary the scenario test builds with plain go build writes nothing, and --report-only does not excuse it
      Given the Go module "uncounted": its scenario test builds the binary with plain go build, so no counter is written
      When I run "itos-cc coverage floors --report-only --scenario-command 'go test -tags scenarios ./features'"
      Then the problem is "coverage.no-scenario-counters"
      And its standard output does not say "0.0%"
      And the exit code is 1

    @slice-102 @ID-FLR-19 @binary-only @wip
    Scenario: With --count scenarios,units a scenario command that wrote no coverage data still fails the run
      Given the Go module "quotes": price has three statements, the quote binary runs two of them and its unit test runs one of those, and stock has two statements and no test
      When I run "itos-cc coverage floors --count scenarios,units --scenario-command 'exit 0'"
      Then the problem is "coverage.no-scenario-counters"
      And the exit code is 1
