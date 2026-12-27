Feature: How a project follows the test strategy
  "Is this project tested the way we said?" itos-cc tests strategy reports, for
  a Go module, six things, and only warns: no finding changes the exit code, and
  --report-only, the tool's one switch to warn, is accepted and changes nothing.

  1. Scenarios. Every live row of the feature files (their folder is itos.yaml's
     tests.scenario.root, else features), its tags inherited from its feature,
     rule, scenario and Examples block, is one that both drivers run, the binary
     one alone, the in-process one alone, or neither. A driver is a test function
     that holds a godog.TestSuite, those the run command of itos.yaml's
     tests.scenario names when it declares one; it is a binary driver when it,
     or what it calls in its folder, runs go build. A row tagged @binary-only is
     not the in-process driver's, one tagged @in-process-only not the binary's,
     a @wip row is no row, and a tag a package-level Deferred lists is not run
     by a driver that names Deferred. That is what the harness supports; what
     was observed to run, the report gives apart, and a driver this command did
     not run, or one that skipped, proves nothing.
  2. Domain packages, those a depguard rule named domain... in .golangci.yml
     lists and every folder named domain, each with stateful properties (a
     rapid state machine), plain ones (rapid.Check, testing/quick, a fuzz
     target) or none.
  3. Ports, the exported interfaces of domain and port packages whose methods
     are exported, each with its contract (an exported ...Contract function
     whose parameters reach the port) run against the fake, the real adapter,
     both or neither. A run is the fake's when the test calling it is in a
     porttest folder or its name says Memory or Fake.
  4. Example tests with no written reason: a test that is no property, fixed
     property regression (its name says Regression, Counterexample or Shrunk),
     contract, architecture check or driver, and has no doc comment.
  5. Coverage from one covered build: each package's statements and those the
     scenarios alone covered, which is all a floor judges, and those the
     scenarios or any other test covered, each statement counted once. The
     scenario command is coverage.scenario_command, --scenario-command, or the
     binary driver's go test, its binary opt-in variable set. The other tests
     run without the driver functions, so no scenario runs twice. --scenarios
     narrows the driver's scenarios and --unit-run the other tests, and either
     labels the report a sample. A run that failed, or wrote nothing, is said to
     be failed or missing, never a measured zero.
  6. Per package, the source files and lines only example tests cover, whether
     or not an example has a written reason: a line a scenario, a property, a
     contract, a regression or any other test covers too is not one. The
     comparison is complete, and an empty list of it the proof that the
     package's unit tests can go, only when every test it compares ran and
     passed and none was narrowed or skipped; else it is partial, or
     unavailable where nothing could be run.

  What it recognizes is read from the code and the config; what it cannot read
  is in the report's limits, and nothing is listed twice.

  Rule: The report gives all five, and warns only

    @slice-119 @T-267 @ID-STRATEGY-01 @smoke
    Scenario: A Go module's report gives all five points and exits 0
      Given the Go module "shop", tested in every way the strategy names
      When I run "itos-cc tests strategy --json"
      Then the exit code is 0
      And the report has scenarios, domain packages, ports, examples without a reason and coverage

    @slice-119 @ID-STRATEGY-02
    Scenario: A row counts by the drivers its tags and deferrals leave it
      Given the Go module "shop", tested in every way the strategy names
      When I run "itos-cc tests strategy --json"
      Then 2 rows run both ways, 3 run only against the binary, 1 runs only in process and none runs nowhere
      And the one-way rows are "ID-SHOP-02 binary", "ID-SHOP-02 binary", "ID-SHOP-03 in-process" and "ID-SHOP-04 binary"

    @slice-119 @ID-STRATEGY-03
    Scenario: A domain package is shown with stateful properties, plain ones or none
      Given the Go module "shop", tested in every way the strategy names
      When I run "itos-cc tests strategy --json"
      Then the domain packages' properties are:
        | internal/billing      | none     |
        | internal/cart/domain  | stateful |
        | internal/price/domain | plain    |
        | internal/stock/domain | none     |

    @slice-119 @ID-STRATEGY-04
    Scenario: A port's contract is run against its fake and its adapter, or not
      Given the Go module "shop", tested in every way the strategy names
      When I run "itos-cc tests strategy --json"
      Then the ports' contract runs are:
        | internal/cart/domain.Clock  | fake |
        | internal/cart/domain.Mailer | none |
        | internal/cart/domain.Store  | both |

    @slice-119 @ID-STRATEGY-05
    Scenario: Only an example test with no written reason is listed
      Given the Go module "shop", tested in every way the strategy names
      When I run "itos-cc tests strategy --json"
      Then the examples without a reason are "TestCount" alone
      And the tests are counted as 1 properties, 1 stateful, 1 regression, 3 contract runs, 2 drivers and 3 examples

    @slice-119 @ID-STRATEGY-06
    Scenario: The coverage counts a statement once, for scenarios alone and with every test
      Given the Go module "shop", tested in every way the strategy names
      When I run "itos-cc tests strategy --json"
      Then "internal/price/domain" is covered 1 of 3 by scenarios and 2 of 3 with every test
      And "internal/stock/domain" is covered 0 of 2 by scenarios and 2 of 2 with every test
      And the total is the sum of the packages
      And the coverage is "ok" for scenarios and "ok" for every test

    @slice-119 @ID-STRATEGY-07
    Scenario: A person reads the findings as warnings, and --report-only changes nothing
      Given the Go module "shop", tested in every way the strategy names
      When I run "itos-cc tests strategy --report-only"
      Then the exit code is 0
      And its standard output says "scenarios: 2 run both ways, 3 binary only, 1 in process only, 0 neither"
      And its standard output says "warning: internal/billing has no property test"
      And its standard output says "warning: internal/cart/domain.Mailer has no contract run"
      And its standard output says "warning: TestCount has no written reason"
      And its standard output says "internal/price/domain: scenarios 33.3% (1 of 3), every test 66.7% (2 of 3)"
      And its standard output says "internal/stock/domain: stock.go 4, 7 (complete)"
      And its standard output says "internal/price/domain: none (complete)"

    @slice-119 @ID-STRATEGY-08
    Scenario: A run narrowed to some tests is labeled a sample
      Given the Go module "shop", tested in every way the strategy names
      When I run "itos-cc tests strategy --scenarios ^@ID-SHOP-01$ --unit-run ^TestCount$ --json"
      Then the coverage is a sample of scenarios "^@ID-SHOP-01$" and other tests "^TestCount$"
      And the comparison of "internal/price/domain" is "partial"

    @slice-119 @ID-STRATEGY-09
    Scenario: A scenario run that fails is shown failed, with no figure and no zero
      Given the Go module "shop", tested in every way the strategy names
      And its binary driver fails before running any scenario
      When I run "itos-cc tests strategy --json"
      Then the exit code is 0
      And the coverage is "failed" for scenarios and "partial" for every test
      And "internal/price/domain" has no scenario figure
      And the comparison of "internal/price/domain" is "partial"

    @slice-119 @ID-STRATEGY-10
    Scenario: A module with no scenario harness has no scenario figures
      Given the Go module "bare", with a unit test and no feature files
      When I run "itos-cc tests strategy --json"
      Then the exit code is 0
      And the coverage is "missing" for scenarios and "ok" for every test
      And "." has no scenario figure

    @slice-119 @ID-STRATEGY-11 @binary-only
    Scenario: What was seen to run is given apart from what the harness supports
      Given the Go module "shop", tested in every way the strategy names
      When I run "itos-cc tests strategy --json"
      Then each driver was seen to pass 2

    @slice-119 @ID-STRATEGY-12
    Scenario: The lines only example tests cover are listed by package and file
      Given the Go module "shop", tested in every way the strategy names
      When I run "itos-cc tests strategy --json"
      Then only example tests cover lines "4 7" of "internal/stock/domain/stock.go"
      And only example tests cover no line of "internal/price/domain"
      And the comparison of "internal/stock/domain" is "complete"
      And the comparison of "internal/price/domain" is "complete"

    @slice-119 @ID-STRATEGY-13
    Scenario: Where nothing can be run the comparison is unavailable, not empty
      Given the Go module "unbuildable", which does not compile
      When I run "itos-cc tests strategy --json"
      Then the exit code is 0
      And the comparison is "unavailable"

    @slice-119 @ID-STRATEGY-14
    Scenario: A scenario command of one's own is not narrowed by --scenarios
      Given the Go module "shop", tested in every way the strategy names
      When I run "itos-cc tests strategy --scenario-command true --scenarios ^@ID-SHOP-01$"
      Then the exit code is 80
      And the problem is "strategy.args"
