Feature: Fuzz: run every Go fuzz target for a bounded time
  "Does any fuzz target find a failing input?" itos-cc fuzz run explores every
  Fuzz target of a Go module for a bounded time, which go test does not do on
  its own: go test replays a target's seeds on every run, and go test -fuzz
  takes one target of one package at a time. So no project keeps a loop of
  its own for a nightly job.

  It lists the Fuzz targets of each package (go test -list '^Fuzz'), runs each
  one alone for --fuzztime (60s unless it is given), and never stops at a
  failing one: every target runs, then the exit code is 1 if any failed. A
  failing target's input is the file go test -fuzz wrote under the package's
  testdata/fuzz; the command names its path and prints its contents, and says
  to commit that path as a regression seed. --findings FILE appends a
  "fuzz input: <path>" line for each to FILE, which a nightly's report reads.
  The packages are those of the module (./...), or the ones named on the
  command line; a package with no target is fine.

  Rule: Every target runs alone, and a failing one stops none

    # smoke: the targets of every package run, each alone
    @slice-98 @ID-FUZZ-01 @in-process-only @smoke
    Scenario: Every target of every package runs and the command succeeds when none fails
      Given the Go module "example.com/fuzzed" has these fuzz targets:
        | package | target     | fails with |
        | parse   | FuzzParse  |            |
        | parse   | FuzzFormat |            |
        | codec   | FuzzDecode |            |
      When I run "itos-cc fuzz run --fuzztime 2s"
      Then it exits with code 0
      And its standard output says "ok   example.com/fuzzed/codec FuzzDecode (1s)"
      And its standard output says "ok   example.com/fuzzed/parse FuzzFormat (1s)"
      And its standard output says "ok   example.com/fuzzed/parse FuzzParse (1s)"
      And its standard output says "3 targets in 2 packages: 3 ok, 0 failed"

    @slice-98 @ID-FUZZ-02 @in-process-only
    Scenario: A failing target does not stop the next, its input is named, and the exit code is 1
      Given the Go module "example.com/fuzzed" has these fuzz targets:
        | package | target     | fails with                       |
        | codec   | FuzzDecode | go test fuzz v1\nint(7)  |
        | parse   | FuzzParse  |                                  |
      And itos-cc.yaml holds 'checks: {fuzz: true}'
      When I run "itos-cc fuzz run"
      Then the exit code is 1
      And its standard output says "FAIL example.com/fuzzed/codec FuzzDecode (1s)"
      And its standard output says "fuzz input: codec/testdata/fuzz/FuzzDecode/0a1b2c3d"
      And its standard output says "int(7)"
      And its standard output says "git add codec/testdata/fuzz/FuzzDecode/0a1b2c3d"
      And its standard output says "ok   example.com/fuzzed/parse FuzzParse (1s)"
      And its standard output says "2 targets in 2 packages: 1 ok, 1 failed"
      And the problem is "fuzz.failed", with argument "FuzzDecode"

    @slice-98 @ID-FUZZ-03 @in-process-only
    Scenario: --json lists every target, its outcome and duration, and the failing inputs
      Given the Go module "example.com/fuzzed" has these fuzz targets:
        | package | target     | fails with                      |
        | codec   | FuzzDecode | go test fuzz v1\nint(7) |
        | parse   | FuzzParse  |                                 |
      And itos-cc.yaml holds 'checks: {fuzz: true}'
      When I run "itos-cc fuzz run --fuzztime 5s --json"
      Then the exit code is 1
      And its JSON output has "fuzztime" equal to "5s"
      And its JSON output has "targets.0.package" equal to "example.com/fuzzed/codec"
      And its JSON output has "targets.0.target" equal to "FuzzDecode"
      And its JSON output has "targets.0.outcome" equal to "failed"
      And its JSON output has "targets.0.duration_ms" equal to 1000
      And its JSON output has "targets.0.inputs.0.path" equal to "codec/testdata/fuzz/FuzzDecode/0a1b2c3d"
      And its JSON output has "targets.0.inputs.0.contents" equal to "go test fuzz v1\nint(7)\n"
      And its JSON output has "targets.1.target" equal to "FuzzParse"
      And its JSON output has "targets.1.outcome" equal to "ok"
      And its JSON output has "targets.1.inputs" equal to []
      And its JSON output has "summary.targets" equal to 2
      And its JSON output has "summary.failed" equal to 1

    @slice-98 @ID-FUZZ-04 @in-process-only
    Scenario: --findings appends a line for each failing input to the file
      Given the Go module "example.com/fuzzed" has these fuzz targets:
        | package | target     | fails with                      |
        | codec   | FuzzDecode | go test fuzz v1\nint(7) |
        | parse   | FuzzParse  |                                 |
      And the file "findings.txt":
        """
        an earlier finding
        """
      And itos-cc.yaml holds 'checks: {fuzz: true}'
      When I run "itos-cc fuzz run --findings findings.txt"
      Then the exit code is 1
      And the file "findings.txt" says:
        """
        an earlier finding
        fuzz input: codec/testdata/fuzz/FuzzDecode/0a1b2c3d
        """

    @slice-98 @ID-FUZZ-05 @in-process-only
    Scenario: Packages named on the command line are the only ones fuzzed
      Given the Go module "example.com/fuzzed" has these fuzz targets:
        | package | target     | fails with                      |
        | codec   | FuzzDecode | go test fuzz v1\nint(7) |
        | parse   | FuzzParse  |                                 |
      When I run "itos-cc fuzz run ./parse"
      Then it exits with code 0
      And its standard output says "ok   example.com/fuzzed/parse FuzzParse (1s)"
      And its standard output does not say "FuzzDecode"
      And its standard output says "1 target in 1 package: 1 ok, 0 failed"

    @slice-98 @ID-FUZZ-06 @in-process-only
    Scenario: A module with no fuzz target is fine
      Given the Go module "example.com/fuzzed" has these fuzz targets:
        | package | target | fails with |
      When I run "itos-cc fuzz run"
      Then it exits with code 0
      And its standard output says "no fuzz targets"

    # The one real run: go test -fuzz itself, on a module of two targets,
    # whose failing one fails on any input but its seed, found at once.
    @slice-98 @ID-FUZZ-07 @binary-only
    Scenario: A real go test -fuzz finds the failing input and writes it as a seed
      Given the Go module "crashy" with a target that passes and one that fails on any input
      And itos-cc.yaml holds 'checks: {fuzz: true}'
      When I run "itos-cc fuzz run --fuzztime 1s"
      Then the exit code is 1
      And its standard output says "ok   crashy FuzzSteady ("
      And its standard output says "FAIL crashy FuzzCrash ("
      And its standard output says "fuzz input: testdata/fuzz/FuzzCrash/"
      And its standard output says "git add testdata/fuzz/FuzzCrash/"
      And its standard output says "2 targets in 1 package: 1 ok, 1 failed"

  Rule: A failing target fails the run only when checks.fuzz declares it

    # slice-114 (#133): checks.fuzz in itos-cc.yaml is the declared rule for
    # fuzz.failed. Every target still runs, and each failing one shows its
    # input and summary whether the run fails, warns (--report-only) or only
    # measures (no declaration). --findings is written as before. A failure to
    # run the tool or to write the findings still fails. Before the slice the
    # file refuses the key and fuzz run has no --report-only.
    @slice-114 @ID-FUZZ-08 @in-process-only
    Scenario Outline: A failing target is shown, and fails only when declared and not reported alone
      Given the Go module "example.com/fuzzed" has these fuzz targets:
        | package | target     | fails with              |
        | codec   | FuzzDecode | go test fuzz v1\nint(7) |
        | parse   | FuzzParse  |                         |
      And itos-cc.yaml holds '<config>'
      And the file "findings.txt":
        """
        an earlier finding
        """
      When I run "itos-cc fuzz run --findings findings.txt <flags>"
      Then the exit code is <code>
      And its standard output says "FAIL example.com/fuzzed/codec FuzzDecode (1s)"
      And its standard output says "fuzz input: codec/testdata/fuzz/FuzzDecode/0a1b2c3d"
      And its standard output says "2 targets in 2 packages: 1 ok, 1 failed"
      And its error output says "FuzzDecode of example.com/fuzzed/codec failed"
      And the file "findings.txt" says:
        """
        an earlier finding
        fuzz input: codec/testdata/fuzz/FuzzDecode/0a1b2c3d
        """

      Examples:
        | config               | flags         | code |
        | checks: {fuzz: true} |               | 1    |
        | checks: {fuzz: true} | --report-only | 0    |
        | checks: {fuzz: false} |              | 0    |
        | checks: {}           |               | 0    |

    @slice-114 @ID-FUZZ-09 @in-process-only
    Scenario: A warned run's JSON is true about the status it ends with
      Given the Go module "example.com/fuzzed" has these fuzz targets:
        | package | target     | fails with              |
        | codec   | FuzzDecode | go test fuzz v1\nint(7) |
      And itos-cc.yaml holds 'checks: {fuzz: true}'
      When I run "itos-cc fuzz run --report-only --json"
      Then the exit code is 0
      And its JSON output has "ok" equal to true
      And its JSON output has "summary.failed" equal to 1
      And the problem is "fuzz.failed", with argument "FuzzDecode"

    @slice-114 @ID-FUZZ-10 @in-process-only
    Scenario: Findings that cannot be written still fail a warned run
      Given the Go module "example.com/fuzzed" has these fuzz targets:
        | package | target     | fails with              |
        | codec   | FuzzDecode | go test fuzz v1\nint(7) |
      And itos-cc.yaml holds 'checks: {fuzz: true}'
      When I run "itos-cc fuzz run --report-only --findings . --json"
      Then the exit code is 100
      And the problem is "internal"
