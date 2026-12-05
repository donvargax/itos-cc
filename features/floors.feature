Feature: Coverage floors
  "Does every package hold its own floor?" itos-cc coverage floors runs a Go
  project's unit tests and, when asked, its scenario command, then holds each
  package to a floor of its own. The unit tests run with go test -coverprofile
  and -coverpkg=./..., so a package with statements and no test is in the
  profile at 0%. The scenario command runs against the project's own binaries,
  built once with go build -cover into a folder the command puts first on PATH
  and names in ITOS_CC_COVERAGE_BIN, with GOCOVERDIR set to the folder the
  binaries write to; go test's own -exec replacement of GOCOVERDIR is bridged,
  so a go test that launches a binary reaches the measurement too. The two
  profiles are merged by statement block: a statement either run hits counts
  once, and a statement only a scenario ran counts as covered.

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
  keys, and --unit-only runs no scenario command. With --report-only no floor is held: the figures are printed and the
  exit code is 0.

  Rule: Each package is held to its floor, on unit tests and scenarios together

    # smoke: a scenario's child process reaches the merged figure
    @slice-96 @ID-FLR-01 @binary-only @smoke
    Scenario: A statement only a scenario's binary runs counts, and one both run counts once
      Given the Go module "quotes": price has three statements, its unit test runs one, the quote binary runs two of them, one of them the unit test's, and stock has two statements and no test
      And the file "itos-cc.yaml":
        """
        coverage:
          scenario_command: go test -tags scenarios ./features
          floors:
            - paths: ["price"]
              floor: 60
        """
      When I run "itos-cc coverage floors --unit-only"
      Then the problem is "coverage.below-floor", with argument "price"
      And its error output says "price is at 33.3%, below its floor of 60.0% (1 of 3 statements)"
      And the exit code is 1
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
      Given the Go module "pooled": package a has eight statements all tested, and package b has two statements and one tested
      And the file "itos-cc.yaml":
        """
        coverage:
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
      Given the Go module "pooled": package a has eight statements all tested, and package b has two statements and one tested
      And the file "itos-cc.yaml":
        """
        coverage:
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
    Scenario: A package with statements and no test is below its floor, and one with no statement is left out
      Given the Go module "quotes": price has three statements, its unit test runs one, the quote binary runs two of them, one of them the unit test's, and stock has two statements and no test
      And the file "itos-cc.yaml":
        """
        coverage:
          default_floor: 20
        """
      When I run "itos-cc coverage floors"
      Then its error output says "stock is at 0.0%, below its floor of 20.0% (0 of 2 statements)"
      And its standard output does not say "kinds"
      And the exit code is 1

    @slice-96 @ID-FLR-05 @binary-only
    Scenario: Report only prints the figures and holds no floor
      Given the Go module "quotes": price has three statements, its unit test runs one, the quote binary runs two of them, one of them the unit test's, and stock has two statements and no test
      When I run "itos-cc coverage floors --report-only --floor 90"
      Then its standard output says "price"
      And its standard output says "33.3%"
      And its standard output says "report only: no floor is held"
      And the exit code is 0

    @slice-96 @ID-FLR-06 @binary-only
    Scenario: The figures in --json
      Given the Go module "quotes": price has three statements, its unit test runs one, the quote binary runs two of them, one of them the unit test's, and stock has two statements and no test
      When I run "itos-cc coverage floors --json --floor 20"
      Then stdout is one object with "schema": 1, "ok", "packages", "summary"
      And each package has its name, statements, covered, percent, floor and status
      And the exit code is 1

    @slice-96 @ID-FLR-07 @binary-only
    Scenario: A failing unit test or scenario command is reported as it failed
      Given the Go module "failing", whose unit test fails
      When I run "itos-cc coverage floors"
      Then the problem is "coverage.tests-failed"
      And its error output says "FAIL"
      And the exit code is 1
      Given the Go module "quotes": price has three statements, its unit test runs one, the quote binary runs two of them, one of them the unit test's, and stock has two statements and no test
      When I run "itos-cc coverage floors --scenario-command 'exit 3'"
      Then the problem is "coverage.scenario-failed"
      And its error output says "exited 3"
      And the exit code is 1

    @slice-96 @ID-FLR-08 @binary-only
    Scenario: A scenario command that is a go test with -cover still reaches the measurement
      Given the Go module "quotes": price has three statements, its unit test runs one, the quote binary runs two of them, one of them the unit test's, and stock has two statements and no test
      When I run "itos-cc coverage floors --scenario-command 'go test -cover -tags scenarios ./features'"
      Then its standard output says "price: 66.7%, 2 of 3 statements"
      And its standard output says "cmd/quote: 100.0%, 1 of 1 statements"
      And the exit code is 0
