Feature: Mutation gaps
  "Which changes do the tests that own this function not notice?" itos-cc
  mutation gaps judges each mutation site of a Go file only by the tests that
  own its function, and never by the clock, then says what an agent should do
  next about each gap. It is report-only, like all mutation: it exits 0
  whatever the verdicts, and nonzero only for a usage error or input it cannot
  read. Its design and wording are borrowed, with attribution, from oracle-gaps
  in TanStack Oracles (MIT).

  Owners are Gherkin scenarios first, Go unit tests second, as the tests of
  this project are godog scenarios selected by ID. A scenario owns a function
  when its own run, with ITOS_CC_TEST_COVERDIR set as mutation run sets it,
  counts a block in that function; the scenarios are the ones mutation.tests
  lists and runs by ID. A Go unit test owns a function when, run alone with
  -run and -covermode=count, it counts a block in that function. A mutant runs
  only its owners, applied through go test -overlay, so the checkout is never
  written. A mutant whose function nothing owns is uncovered and runs nothing.

  The work of a run is the sum of the counters of its count-mode cover profile,
  so a mutant that changes no result but makes the owners do more is told apart
  without a stopwatch. Only killed is a kill:

    killed         an owning test fails
    survived       every owning test passes, within the work budget
    extra-work     every owning test passes, but their work is above the budget
    blocked        an owning test already fails with no mutant, so it judges nothing
    crashed        the code panicked where no owning test judged it
    indeterminate  a clock cut the run, or an owner is flaky
    timeout        a large wall-clock backstop cut a run that never ended
    uncovered      no test owns the function

  The budget is the baseline work of the owners, with a factor of 1: any rise
  above the baseline is extra-work.

  Rule: A mutant is judged by its owners, and only killed is a kill

    # smoke: every verdict of a small Go module, one generic function each, on a
    # godog scenario and on unit tests, none of them judged by time
    @slice-95 @ID-GAP-01 @binary-only @smoke
    Scenario: Each gap names its verdict and the tests that own the mutant
      Given the Go module "gapfix", committed, whose generic functions are owned by a godog scenario and by unit tests, one of them flaky
      When I run "itos-cc mutation gaps adult.go max.go even.go unused.go"
      Then the gaps are:
        | site           | verdict       | owners   |
        | adult.go:4:54  | killed        | ID-FX-1  |
        | even.go:4:41   | indeterminate | TestEven |
        | even.go:4:44   | indeterminate | TestEven |
        | max.go:5:13    | killed        | TestMax  |
        | max.go:6:11    | extra-work    | TestMax  |
        | max.go:6:16    | crashed       | TestMax  |
        | max.go:7:12    | survived      | TestMax  |
        | unused.go:4:41 | uncovered     |          |
      And each gap but killed says what to do next
      And the summary counts each verdict
      And the exit code is 0
      And the checkout is untouched

    @slice-95 @ID-GAP-02 @binary-only
    Scenario: The same records in --json
      Given the Go module "gapfix", committed, whose generic functions are owned by a godog scenario and by unit tests, one of them flaky
      When I run "itos-cc mutation gaps --json adult.go max.go"
      Then stdout is one object with "schema": 1, "ok", "mutants", "summary"
      And each mutant has its verdict, file, line, column, original, replacement, function, owning_tests, work_baseline, work_mutant and next_step
      And the exit code is 0

    @slice-95 @ID-GAP-03 @binary-only
    Scenario: An owner that fails with no mutant blocks its mutants
      Given the Go module "gapfix", committed, whose TestMax fails with no mutant
      When I run "itos-cc mutation gaps max.go"
      Then every mutant of max.go is blocked by TestMax
      And the exit code is 0

    @slice-95 @ID-GAP-04
    Scenario: Only Go sources are judged
      Given the file "x.py":
        """
        def f(a):
            return a > 1
        """
      When I run "itos-cc mutation gaps x.py"
      Then the problem is "gaps.go-only", with argument "x.py"
      And the exit code is 80
