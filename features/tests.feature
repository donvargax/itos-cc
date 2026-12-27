Feature: Tests: which tests a project's CI runs, whatever the language
  itos-cc decides which tests CI runs for a change, so no project keeps its
  own planner script. The core is neutral: scenarios are Gherkin .feature
  files and their @ID-... tags, and the @smoke tag, a commit's trailers and
  the diff of a range all name those IDs. What differs per language
  sits behind one adapter each; the Go adapter reads _test.go files.

  The smoke set is marked where the test lives, in no list: a scenario with
  the smoke tag, and a Go test whose doc comment holds the line
  //itoscc:smoke. tests smoke check holds it complete (every feature file
  with a live scenario has a live smoke scenario) and live (no smoke tag on
  a wip scenario).

  @ID-TESTS-17 @slice-85
  Scenario: The tests group and its smoke group name their subcommands
    When I run "itos-cc tests smoke --json"
    Then it exits with code 80
    And its problems in --json are:
      | rule            | exit |
      | command.missing | 80   |
    When I run "itos-cc tests smoke nope"
    Then it exits with code 81
    And its error output says "there is no command"
    And its error output says "The subcommands of tests smoke are check"
    When I run "itos-cc help tests smoke"
    Then it exits with code 0
    And its standard output says "check  hold the smoke set"

  @ID-TESTS-100 @slice-86 @bug-16
  Scenario: plan --full plans every live scenario and every package
    Given a Go project of a cart feature and two packages
    When I run "itos-cc tests plan --full --json"
    Then it exits with code 0
    And its JSON output has "full" equal to true
    And its JSON output has "reasons" equal to []
    And its JSON output has "jobs.0.name" equal to "go-scenarios-1"
    And its JSON output has "jobs.0.kind" equal to "scenarios"
    And its JSON output has "jobs.0.shard.of" equal to 1
    And its JSON output has "jobs.0.scenarios.2.id" equal to "@ID-CART-03"
    And its JSON output has "jobs.0.scenarios.3" equal to null
    And its JSON output has "jobs.0.report" equal to "go-scenarios-1.cucumber.json"
    And its JSON output has "jobs.0.command" equal to "go test ./features -godog.tags='@ID-CART-01,@ID-CART-02,@ID-CART-03' -godog.format=cucumber:go-scenarios-1.cucumber.json"
    And its JSON output has "jobs.1.name" equal to "go-unit-1"
    And its JSON output has "jobs.1.tests.0.package" equal to "./billing"
    And its JSON output has "jobs.1.tests.0.name" equal to ""
    And its JSON output has "jobs.1.command" equal to "itoscc_status=0; go test ./billing || itoscc_status=1; go test ./tax || itoscc_status=1; [ \"$itoscc_status\" = 0 ]"
    When I run "itos-cc tests plan --full"
    Then it exits with code 0
    And its standard output says "go-scenarios-1: go test ./features -godog.tags='@ID-CART-01,@ID-CART-02,@ID-CART-03'"
    And its standard output says "go-unit-1: itoscc_status=0; go test ./billing || itoscc_status=1; go test ./tax || itoscc_status=1; "

  @ID-TESTS-101 @slice-86
  Scenario: Without a trailer or a change the plan is the smoke set
    Given a Go project of a cart feature and two packages
    And everything is committed with the message:
      """
      docs: say hello
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --json"
    Then it exits with code 0
    And its JSON output has "full" equal to false
    And its JSON output has "jobs.0.scenarios.0.id" equal to "@ID-CART-01"
    And its JSON output has "jobs.0.scenarios.0.file" equal to "cart.feature"
    And its JSON output has "jobs.0.scenarios.0.sources.0" equal to "smoke"
    And its JSON output has "jobs.0.scenarios.1" equal to null
    And its JSON output has "jobs.0.command" equal to "go test ./features -godog.tags='@smoke' -godog.format=cucumber:go-scenarios-1.cucumber.json"
    And its JSON output has "jobs.1.tests.0.name" equal to "TestInvoiceTotal"
    And its JSON output has "jobs.1.command" equal to "go test ./billing -run '^(TestInvoiceTotal)$'"
    And its JSON output has "jobs.2" equal to null

  @ID-TESTS-102 @slice-86
  Scenario: Scenarios and Test trailers name tests, their commit as the source
    Given a Go project of a cart feature and two packages
    And everything is committed with the message:
      """
      feat: empty the cart

      Scenarios: ID-CART-03, @ID-CART-02
      Test: ./tax TestRate
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --json"
    Then it exits with code 0
    And its JSON output has "full" equal to false
    And its JSON output has "jobs.0.scenarios.1.id" equal to "@ID-CART-02"
    And its JSON output has "jobs.0.scenarios.1.sources.0" matching "^trailer [0-9a-f]{8}$"
    And its JSON output has "jobs.0.scenarios.2.id" equal to "@ID-CART-03"
    And its JSON output has "jobs.0.command" equal to "go test ./features -godog.tags='@smoke,@ID-CART-02,@ID-CART-03' -godog.format=cucumber:go-scenarios-1.cucumber.json"
    And its JSON output has "jobs.1.command" equal to "itoscc_status=0; go test ./billing -run '^(TestInvoiceTotal)$' || itoscc_status=1; go test ./tax -run '^(TestRate)$' || itoscc_status=1; [ \"$itoscc_status\" = 0 ]"
    And its JSON output has "jobs.1.tests.1.sources.0" matching "^trailer [0-9a-f]{8}$"

  @ID-TESTS-106 @slice-86
  Scenario: An ID that is no live scenario plans the full suite
    Given a Go project of a cart feature and two packages
    And everything is committed with the message:
      """
      feat: save the cart

      Scenarios: ID-CART-04, ID-CART-99
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --json"
    Then it exits with code 0
    And its JSON output has "full" equal to true
    And its JSON output has "reasons.0" matching "@ID-CART-04 is no live scenario"
    And its JSON output has "reasons.1" matching "@ID-CART-99 is no live scenario"
    And its JSON output has "jobs.0.scenarios.2.id" equal to "@ID-CART-03"

  @ID-TESTS-107 @slice-86
  Scenario: An unreadable FROM plans the full suite, an unreadable TO fails
    Given a Go project of a cart feature and two packages
    When I run "itos-cc tests plan 0000000000000000000000000000000000000000 HEAD --json"
    Then it exits with code 0
    And its JSON output has "full" equal to true
    And its JSON output has "reasons.0" matching "0000000000000000000000000000000000000000 is no commit"
    And its JSON output has "jobs.0.name" equal to "go-scenarios-1"
    When I run "itos-cc tests plan HEAD nope --json"
    Then it exits with code 80
    And its problems in --json are:
      | rule          | exit |
      | plan.bad-rev  | 80   |

  @ID-TESTS-108 @slice-86
  Scenario: --full with --shards 2 balances the jobs by a timings file
    Given a Go project of a cart feature and two packages
    And "times.json" holds:
      """
      {"schema": 1, "go": {"scenarios": {"@ID-CART-01": 4, "@ID-CART-02": 6}, "packages": {"./billing": 3, "./tax": 1}}}
      """
    When I run "itos-cc tests plan --full --shards 2 --timings times.json --json"
    Then it exits with code 0
    And its JSON output has "jobs.0.name" equal to "go-scenarios-1"
    And its JSON output has "jobs.0.shard.index" equal to 1
    And its JSON output has "jobs.0.shard.of" equal to 2
    And its JSON output has "jobs.0.scenarios.0.id" equal to "@ID-CART-02"
    And its JSON output has "jobs.0.scenarios.1" equal to null
    And its JSON output has "jobs.1.name" equal to "go-scenarios-2"
    And its JSON output has "jobs.1.scenarios.0.id" equal to "@ID-CART-01"
    And its JSON output has "jobs.1.scenarios.1.id" equal to "@ID-CART-03"
    And its JSON output has "jobs.2.name" equal to "go-unit-1"
    And its JSON output has "jobs.2.command" equal to "go test ./billing"
    And its JSON output has "jobs.3.name" equal to "go-unit-2"
    And its JSON output has "jobs.3.command" equal to "go test ./tax"

  @ID-TESTS-109 @slice-86
  Scenario: A timings file that is not there balances the shards by count
    Given a Go project of a cart feature and two packages
    When I run "itos-cc tests plan --full --shards 2 --timings gone.json --json"
    Then it exits with code 0
    And its JSON output has "jobs.0.scenarios.1.id" equal to "@ID-CART-03"
    And its JSON output has "jobs.1.scenarios.0.id" equal to "@ID-CART-02"
    And "bad.json" holds:
      """
      not timings
      """
    When I run "itos-cc tests plan --full --timings bad.json --json"
    Then it exits with code 80
    And its problems in --json are:
      | rule             | exit |
      | timings.invalid  | 80   |

  @ID-TESTS-110 @slice-86
  Scenario: itos-cc.yaml can override the scenario command template
    Given a Go project of a cart feature and two packages
    And "itos-cc.yaml" holds:
      """
      tests:
        go:
          scenarios: make scenarios IDS="{ids}" TAGS={tags} OUT={report}
      """
    When I run "itos-cc tests plan --full --json"
    Then it exits with code 0
    And its JSON output has "jobs.0.command" equal to "make scenarios IDS=\"ID-CART-01 ID-CART-02 ID-CART-03\" TAGS='@ID-CART-01,@ID-CART-02,@ID-CART-03' OUT=go-scenarios-1.cucumber.json"
    And its JSON output has "jobs.0.report" equal to "go-scenarios-1.cucumber.json"

  @ID-TESTS-111 @slice-86
  Scenario: tests plan needs a range or --full, and its help is its own
    When I run "itos-cc tests plan --json"
    Then it exits with code 80
    And its problems in --json are:
      | rule       | exit |
      | plan.args  | 80   |
    When I run "itos-cc help tests plan"
    Then it exits with code 0
    And its standard output says "usage: itos-cc tests plan [options]"
    And its standard output says "--shards N"
    And its standard output says "--timings FILE"
    And its standard output says "--smoke-tag TAG"
    And its standard output does not say "--smoke FILE"
    And its standard output says "plan.bad-rev"

  @ID-TESTS-112 @slice-86
  Scenario: --smoke-tag picks the smoke scenarios by another tag
    Given a Go project of a cart feature and two packages
    And "features/pay.feature" holds:
      """
      Feature: Pay

        @ID-PAY-01 @fast
        Scenario: Paying
          When I pay

        @ID-PAY-02 @fast @wip
        Scenario: Paying later
          When I pay later
      """
    And everything is committed with the message:
      """
      docs: nothing to run
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --smoke-tag @fast --json"
    Then it exits with code 0
    And its JSON output has "jobs.0.scenarios.0.id" equal to "@ID-PAY-01"
    And its JSON output has "jobs.0.scenarios.0.sources.0" equal to "smoke"
    And its JSON output has "jobs.0.scenarios.1" equal to null
    And its JSON output has "jobs.0.command" equal to "go test ./features -godog.tags='@fast' -godog.format=cucumber:go-scenarios-1.cucumber.json"

  # smoke: a feature file with a live @smoke scenario passes the check, the fixture every other case departs from
  @ID-TESTS-300 @slice-88 @smoke
  Scenario: A feature file with a live @smoke scenario is complete
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        # the cart's central path
        @smoke @ID-CART-01
        Scenario: Adding an item
          When I add an item

        @ID-CART-02 @wip
        Scenario: Removing an item later
          When I remove an item
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 0
    And its standard output says "smoke set complete: 1 feature file, 1 scenario, 0 unit tests"

  @ID-TESTS-301 @slice-88
  Scenario: A feature file with a live scenario and no @smoke scenario fails
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @smoke @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    And "features/pay.feature" holds:
      """
      Feature: Pay

        @ID-PAY-01
        Scenario: Paying
          When I pay
      """
    And itos-cc.yaml holds 'checks: {smoke: true}'
    When I run "itos-cc tests smoke check"
    Then it exits with code 1
    And the problem is "smoke.missing", with file "pay.feature"
    And its error output says "pay.feature has live scenarios and no live @smoke scenario"

  @ID-TESTS-302 @slice-88
  Scenario: A feature file with only @wip scenarios needs no @smoke scenario
    Given "features/later.feature" holds:
      """
      Feature: Later

        @ID-LATER-01 @wip
        Scenario: Not built yet
          When it is built
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 0

  @ID-TESTS-303 @slice-88
  Scenario: A @smoke tag on a @wip scenario fails, and the only @smoke scenario must be live
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01
        Scenario: Adding an item
          When I add an item

        @smoke @ID-CART-02 @wip
        Scenario: Removing an item later
          When I remove an item
      """
    And itos-cc.yaml holds 'checks: {smoke: true}'
    When I run "itos-cc tests smoke check"
    Then it exits with code 1
    And the problem is "smoke.missing", with file "cart.feature"
    And the problem is "smoke.wip", with file and id
    And its error output says "@ID-CART-02 of cart.feature is tagged @smoke and @wip"

  @ID-TESTS-304 @slice-88
  Scenario: A @smoke scenario with no ID that is @wip is named by the line of its keyword
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @smoke @ID-CART-01
        Scenario: Adding an item
          When I add an item

        @smoke @wip
        Scenario: Removing an item later
          When I remove an item
      """
    And itos-cc.yaml holds 'checks: {smoke: true}'
    When I run "itos-cc tests smoke check"
    Then it exits with code 1
    And the problem is "smoke.wip", with file and line
    And its error output says "line 8 of cart.feature is tagged @smoke and @wip"

  @ID-TESTS-305 @slice-88
  Scenario: A @smoke tag on a feature or a rule marks its scenarios
    Given "features/cart.feature" holds:
      """
      @smoke
      Feature: Cart

        @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 0
    And its standard output says "smoke set complete: 1 feature file, 1 scenario, 0 unit tests"

  @ID-TESTS-306 @slice-88
  Scenario: A Go project with no feature file needs a //itoscc:smoke test in every package with tests
    Given "go.mod" holds:
      """
      module example.com/shop

      go 1.22
      """
    And "cart/cart_test.go" holds:
      """
      package cart

      import "testing"

      // TestAdd checks the cart adds.
      //itoscc:smoke
      func TestAdd(t *testing.T) {}

      func helper() {}
      """
    And "pay/pay_test.go" holds:
      """
      package pay

      import "testing"

      func TestPay(t *testing.T) {}
      """
    And itos-cc.yaml holds 'checks: {smoke: true}'
    When I run "itos-cc tests smoke check"
    Then it exits with code 1
    And the problem is "smoke.missing", with file "./pay"
    And its error output says "./pay has a Test function and no //itoscc:smoke test"

  @ID-TESTS-307 @slice-88
  Scenario: A Go project whose packages each have a directive test is complete
    Given "go.mod" holds:
      """
      module example.com/shop

      go 1.22
      """
    And "cart/cart_test.go" holds:
      """
      package cart

      import "testing"

      //itoscc:smoke
      func TestAdd(t *testing.T) {}
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 0
    And its standard output says "smoke set complete: 0 feature files, 0 scenarios, 1 unit test"

  @ID-TESTS-308 @slice-88
  Scenario: With feature files, the Go packages need no directive test
    Given "go.mod" holds:
      """
      module example.com/shop

      go 1.22
      """
    And "cart/cart_test.go" holds:
      """
      package cart

      import "testing"

      func TestAdd(t *testing.T) {}
      """
    And "features/cart.feature" holds:
      """
      Feature: Cart

        @smoke @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    When I run "itos-cc tests smoke check"
    Then it exits with code 0

  @ID-TESTS-309 @slice-88
  Scenario: The smoke tag and the feature folder can be named
    Given "specs/cart.feature" holds:
      """
      Feature: Cart

        @core @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    And itos-cc.yaml holds 'checks: {smoke: true}'
    When I run "itos-cc tests smoke check --features specs"
    Then it exits with code 1
    And the problem is "smoke.missing", with file "cart.feature"
    When I run "itos-cc tests smoke check --features specs --smoke-tag @core"
    Then it exits with code 0
    And its standard output says "smoke set complete: 1 feature file, 1 scenario, 0 unit tests"

  @ID-TESTS-310 @slice-88
  Scenario: A smoke file is no longer read
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    And "features/smoke.yaml" holds:
      """
      - file: cart.feature
        scenarios:
          - id: "@ID-CART-01"
            why: the cart's one central path
      """
    And itos-cc.yaml holds 'checks: {smoke: true}'
    When I run "itos-cc tests smoke check --json"
    Then it exits with code 1
    And the problem is "smoke.missing", with file "cart.feature"
    When I run "itos-cc tests smoke check --smoke features/smoke.yaml"
    Then it exits with code 80

  @ID-TESTS-311 @slice-88
  Scenario: Every problem is reported at once, with the counts in --json
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @smoke @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    And "features/pay.feature" holds:
      """
      Feature: Pay

        @ID-PAY-01
        Scenario: Paying
          When I pay
      """
    And "features/later.feature" holds:
      """
      Feature: Later

        @smoke @ID-LATER-01 @wip
        Scenario: Not built yet
          When it is built
      """
    And itos-cc.yaml holds 'checks: {smoke: true}'
    When I run "itos-cc tests smoke check --json"
    Then it exits with code 1
    And its problems in --json are:
      | rule          | exit |
      | smoke.wip     | 1    |
      | smoke.missing | 1    |

  @ID-TESTS-312 @slice-88
  Scenario: The help of tests smoke check names the tag and its rules
    When I run "itos-cc help tests smoke check"
    Then it exits with code 0
    And its standard output says "usage: itos-cc tests smoke check [options]"
    And its standard output says "--features DIR"
    And its standard output says "--smoke-tag TAG"
    And its standard output says "smoke.missing"
    And its standard output says "smoke.wip"
    And its standard output says "//itoscc:smoke"
    When I run "itos-cc tests smoke check --help"
    Then it exits with code 0
    And its standard output says "usage: itos-cc tests smoke check [options]"

  # slice-113 (#133): checks.smoke in itos-cc.yaml is the declared rule for
  # the smoke.missing and smoke.wip findings, the package rule with no
  # feature file included. Declared, a finding fails; with --report-only, or
  # with no declaration (checks.smoke absent or false), it is reported and
  # the check exits 0. Custom tags, the feature folder, the counts and every
  # finding stay as they are, and a wrong command line or a file that cannot
  # be read still fails. Before the slice the file refuses the key and the
  # check has no --report-only.
  @ID-TESTS-313 @slice-113
  Scenario Outline: The smoke set's findings fail only when declared and not reported alone
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01
        Scenario: Adding an item
          When I add an item

        @smoke @ID-CART-02 @wip
        Scenario: Removing an item later
          When I remove an item
      """
    And itos-cc.yaml holds '<config>'
    When I run "itos-cc tests smoke check --json <flags>"
    Then it exits with code <code>
    And its JSON output has "ok" equal to <ok>
    And its JSON output has "features" equal to 0
    And the problem is "smoke.missing", with file "cart.feature"
    And the problem is "smoke.wip"

    Examples:
      | config                 | flags         | code | ok    |
      | checks: {smoke: true}  |               | 1    | false |
      | checks: {smoke: true}  | --report-only | 0    | true  |
      | checks: {smoke: false} |               | 0    | true  |
      | checks: {}             |               | 0    | true  |

  @ID-TESTS-314 @slice-113
  Scenario Outline: A Go package with no smoke test follows the same rule
    Given "go.mod" holds:
      """
      module example.com/shop

      go 1.22
      """
    And "pay/pay_test.go" holds:
      """
      package pay

      import "testing"

      func TestPay(t *testing.T) {}
      """
    And itos-cc.yaml holds '<config>'
    When I run "itos-cc tests smoke check --json <flags>"
    Then it exits with code <code>
    And the problem is "smoke.missing", with file "./pay"

    Examples:
      | config                | flags         | code |
      | checks: {smoke: true} |               | 1    |
      | checks: {smoke: true} | --report-only | 0    |
      | checks: {}            |               | 0    |

  @ID-TESTS-315 @slice-113
  Scenario: A passing declared smoke set stays a pass
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @smoke @ID-CART-01
        Scenario: Adding an item
          When I add an item
      """
    And itos-cc.yaml holds 'checks: {smoke: true}'
    When I run "itos-cc tests smoke check"
    Then it exits with code 0
    And its standard output says "smoke set complete: 1 feature file, 1 scenario, 0 unit tests"

  @ID-TESTS-316 @slice-113
  Scenario: --report-only does not pass a config that cannot be read
    Given itos-cc.yaml holds 'checks: {smoke: 3}'
    When I run "itos-cc tests smoke check --report-only --json"
    Then the problem is "config.invalid"
    And its fix says "checks: {smoke: true}"
    And it exits with code 80

  @ID-TESTS-400 @slice-90
  Scenario: --full splits a package with per-test times across shards, with a catch-all for the untimed tests
    Given a Go project of a cart feature and two packages
    And "billing/extra_test.go" holds:
      """
      package billing

      import "testing"

      func TestExtra(t *testing.T) {}
      """
    And "times.json" holds:
      """
      {"schema": 1, "go": {"unit": {"./billing TestInvoiceTotal": 900, "./billing TestRefund": 900}, "packages": {"./tax": 1}}}
      """
    When I run "itos-cc tests plan --full --shards 2 --timings times.json --json"
    Then it exits with code 0
    And its JSON output has "jobs.2.name" equal to "go-unit-1"
    And its JSON output has "jobs.2.tests.0.package" equal to "./billing"
    And its JSON output has "jobs.2.tests.0.name" equal to ""
    And its JSON output has "jobs.2.tests.0.except.0" equal to "TestInvoiceTotal"
    And its JSON output has "jobs.2.tests.0.except.1" equal to "TestRefund"
    And its JSON output has "jobs.2.tests.0.weight" equal to 900
    And its JSON output has "jobs.2.tests.1.name" equal to "TestRefund"
    And its JSON output has "jobs.2.tests.1.weight" equal to 900
    And its JSON output has "jobs.2.weight" equal to 1800
    And its JSON output has "jobs.2.command" equal to "itoscc_status=0; go test ./billing -run '^(TestRefund)$' || itoscc_status=1; go test ./billing -skip '^(TestInvoiceTotal|TestRefund)$' || itoscc_status=1; [ \"$itoscc_status\" = 0 ]"
    And its JSON output has "jobs.3.name" equal to "go-unit-2"
    And its JSON output has "jobs.3.tests.0.name" equal to "TestInvoiceTotal"
    And its JSON output has "jobs.3.tests.0.weight" equal to 900
    And its JSON output has "jobs.3.tests.1.package" equal to "./tax"
    And its JSON output has "jobs.3.tests.1.name" equal to ""
    And its JSON output has "jobs.3.tests.1.weight" equal to 1
    And its JSON output has "jobs.3.weight" equal to 901
    And its JSON output has "jobs.3.command" equal to "itoscc_status=0; go test ./billing -run '^(TestInvoiceTotal)$' || itoscc_status=1; go test ./tax || itoscc_status=1; [ \"$itoscc_status\" = 0 ]"
    And its JSON output has "jobs.4" equal to null

  @ID-TESTS-401 @slice-90
  Scenario: A package with no per-test times stays one unit and a fully timed one still gets its catch-all
    Given a Go project of a cart feature and two packages
    And "times.json" holds:
      """
      {"schema": 1, "go": {"unit": {"./tax TestRate": 3}, "packages": {"./billing": 7}}}
      """
    When I run "itos-cc tests plan --full --shards 2 --timings times.json --json"
    Then it exits with code 0
    And its JSON output has "jobs.2.tests.0.package" equal to "./billing"
    And its JSON output has "jobs.2.tests.0.name" equal to ""
    And its JSON output has "jobs.2.tests.0.weight" equal to 7
    And its JSON output has "jobs.2.tests.1" equal to null
    And its JSON output has "jobs.2.weight" equal to 7
    And its JSON output has "jobs.2.command" equal to "go test ./billing"
    And its JSON output has "jobs.3.tests.0.name" equal to ""
    And its JSON output has "jobs.3.tests.0.except.0" equal to "TestRate"
    And its JSON output has "jobs.3.tests.1.name" equal to "TestRate"
    And its JSON output has "jobs.3.command" equal to "itoscc_status=0; go test ./tax -run '^(TestRate)$' || itoscc_status=1; go test ./tax -skip '^(TestRate)$' || itoscc_status=1; [ \"$itoscc_status\" = 0 ]"

  # slice-92: tests plan reads only git. The diff of FROM..TO selects tests; no
  # --issue, no Done when. The cart project's last commit holds the change.
  @ID-TESTS-500 @slice-92
  Scenario: A scenario added or changed in a feature file is planned, by its ID
    Given a Go project of a cart feature and two packages
    And "features/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01 @smoke
        Scenario: Adding an item
          When I add an item

        @ID-CART-02
        Scenario: Removing an item
          When I remove the item

        @ID-CART-03
        Scenario: Emptying the cart
          When I empty the cart

        @ID-CART-04 @wip
        Scenario: Saving the cart
          When I save the cart

        @ID-CART-05
        Scenario: Counting the items
          When I count the items
      """
    And everything is committed with the message:
      """
      feat: count the items
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --json"
    Then it exits with code 0
    And its JSON output has "full" equal to false
    And its JSON output has "jobs.0.scenarios.0.id" equal to "@ID-CART-01"
    And its JSON output has "jobs.0.scenarios.1.id" equal to "@ID-CART-02"
    And its JSON output has "jobs.0.scenarios.1.sources.0" equal to "diff features/cart.feature"
    And its JSON output has "jobs.0.scenarios.2.id" equal to "@ID-CART-05"
    And its JSON output has "jobs.0.scenarios.2.sources.0" equal to "diff features/cart.feature"
    And its JSON output has "jobs.0.scenarios.3" equal to null
    And its JSON output has "jobs.0.command" equal to "go test ./features -godog.tags='@smoke,@ID-CART-02,@ID-CART-05' -godog.format=cucumber:go-scenarios-1.cucumber.json"
    And its JSON output has "jobs.1.command" equal to "go test ./billing -run '^(TestInvoiceTotal)$'"
    And its JSON output has "jobs.2" equal to null

  @ID-TESTS-501 @slice-92
  Scenario: A changed tag line plans its scenario, and a wip scenario is never planned
    Given a Go project of a cart feature and two packages
    And "features/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01 @smoke
        Scenario: Adding an item
          When I add an item

        @ID-CART-02
        Scenario: Removing an item
          When I remove an item

        @ID-CART-03 @fast
        Scenario: Emptying the cart
          When I empty the cart

        @ID-CART-04 @wip
        Scenario: Saving the cart
          When I save the whole cart
      """
    And everything is committed with the message:
      """
      docs: tag the cart
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --json"
    Then it exits with code 0
    And its JSON output has "full" equal to false
    And its JSON output has "jobs.0.scenarios.1.id" equal to "@ID-CART-03"
    And its JSON output has "jobs.0.scenarios.1.sources.0" equal to "diff features/cart.feature"
    And its JSON output has "jobs.0.scenarios.2" equal to null
    And its JSON output has "jobs.0.command" equal to "go test ./features -godog.tags='@smoke,@ID-CART-03' -godog.format=cucumber:go-scenarios-1.cucumber.json"

  @ID-TESTS-502 @slice-92
  Scenario: A changed Feature line plans every live scenario of its file
    Given a Go project of a cart feature and two packages
    And "features/cart.feature" holds:
      """
      Feature: The shopping cart

        @ID-CART-01 @smoke
        Scenario: Adding an item
          When I add an item

        @ID-CART-02
        Scenario: Removing an item
          When I remove an item

        @ID-CART-03
        Scenario: Emptying the cart
          When I empty the cart

        @ID-CART-04 @wip
        Scenario: Saving the cart
          When I save the cart
      """
    And everything is committed with the message:
      """
      docs: name the feature
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --json"
    Then it exits with code 0
    And its JSON output has "full" equal to false
    And its JSON output has "jobs.0.scenarios.0.id" equal to "@ID-CART-01"
    And its JSON output has "jobs.0.scenarios.1.id" equal to "@ID-CART-02"
    And its JSON output has "jobs.0.scenarios.1.sources.0" equal to "diff features/cart.feature"
    And its JSON output has "jobs.0.scenarios.2.id" equal to "@ID-CART-03"
    And its JSON output has "jobs.0.scenarios.3" equal to null
    And its JSON output has "jobs.0.command" equal to "go test ./features -godog.tags='@smoke,@ID-CART-02,@ID-CART-03' -godog.format=cucumber:go-scenarios-1.cucumber.json"

  @ID-TESTS-503 @slice-92
  Scenario: A changed Background plans every live scenario of its file
    Given a Go project of a cart feature and two packages
    And "features/cart.feature" holds:
      """
      Feature: Cart

        Background:
          Given an empty cart

        @ID-CART-01 @smoke
        Scenario: Adding an item
          When I add an item

        @ID-CART-02
        Scenario: Removing an item
          When I remove an item

        @ID-CART-03
        Scenario: Emptying the cart
          When I empty the cart

        @ID-CART-04 @wip
        Scenario: Saving the cart
          When I save the cart
      """
    And everything is committed with the message:
      """
      docs: start from an empty cart
      """
    And "features/cart.feature" holds:
      """
      Feature: Cart

        Background:
          Given a new empty cart

        @ID-CART-01 @smoke
        Scenario: Adding an item
          When I add an item

        @ID-CART-02
        Scenario: Removing an item
          When I remove an item

        @ID-CART-03
        Scenario: Emptying the cart
          When I empty the cart

        @ID-CART-04 @wip
        Scenario: Saving the cart
          When I save the cart
      """
    And everything is committed with the message:
      """
      docs: say new
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --json"
    Then it exits with code 0
    And its JSON output has "full" equal to false
    And its JSON output has "jobs.0.scenarios.1.id" equal to "@ID-CART-02"
    And its JSON output has "jobs.0.scenarios.1.sources.0" equal to "diff features/cart.feature"
    And its JSON output has "jobs.0.scenarios.2.id" equal to "@ID-CART-03"
    And its JSON output has "jobs.0.scenarios.3" equal to null

  @ID-TESTS-504 @slice-92
  Scenario: A changed step definition plans every live scenario and no unit job
    Given a Go project of a cart feature and two packages
    And "features/features_test.go" holds:
      """
      package features

      import "testing"

      func TestFeatures(t *testing.T) {}
      """
    And everything is committed with the message:
      """
      test: add the runner
      """
    And "features/features_test.go" holds:
      """
      package features

      import "testing"

      func TestFeatures(t *testing.T) { t.Log("run") }
      """
    And everything is committed with the message:
      """
      test: run the scenarios
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --json"
    Then it exits with code 0
    And its JSON output has "full" equal to false
    And its JSON output has "jobs.0.scenarios.0.id" equal to "@ID-CART-01"
    And its JSON output has "jobs.0.scenarios.1.id" equal to "@ID-CART-02"
    And its JSON output has "jobs.0.scenarios.1.sources.0" equal to "diff features/features_test.go"
    And its JSON output has "jobs.0.scenarios.2.id" equal to "@ID-CART-03"
    And its JSON output has "jobs.0.scenarios.3" equal to null
    And its JSON output has "jobs.1.command" equal to "go test ./billing -run '^(TestInvoiceTotal)$'"
    And its JSON output has "jobs.2" equal to null

  @ID-TESTS-505 @slice-92
  Scenario: A Test function added or changed in a test file is planned by its name
    Given a Go project of a cart feature and two packages
    And "billing/billing_test.go" holds:
      """
      package billing

      import "testing"

      //itoscc:smoke
      func TestInvoiceTotal(t *testing.T) {}

      func TestRefund(t *testing.T) { t.Log("refund") }

      func TestVoid(t *testing.T) {}
      """
    And everything is committed with the message:
      """
      test: refund and void
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --json"
    Then it exits with code 0
    And its JSON output has "full" equal to false
    And its JSON output has "jobs.1.tests.0.name" equal to "TestInvoiceTotal"
    And its JSON output has "jobs.1.tests.0.sources.0" equal to "smoke"
    And its JSON output has "jobs.1.tests.1.name" equal to "TestRefund"
    And its JSON output has "jobs.1.tests.1.sources.0" equal to "diff billing/billing_test.go"
    And its JSON output has "jobs.1.tests.2.name" equal to "TestVoid"
    And its JSON output has "jobs.1.tests.3" equal to null
    And its JSON output has "jobs.1.command" equal to "go test ./billing -run '^(TestInvoiceTotal|TestRefund|TestVoid)$'"
    And its JSON output has "jobs.2" equal to null

  @ID-TESTS-506 @slice-92
  Scenario: A change in a test file outside any Test function plans its package
    Given a Go project of a cart feature and two packages
    And "billing/billing_test.go" holds:
      """
      package billing

      import "testing"

      //itoscc:smoke
      func TestInvoiceTotal(t *testing.T) {}

      func TestRefund(t *testing.T) {}

      func helper() int { return 1 }
      """
    And everything is committed with the message:
      """
      test: add a helper
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --json"
    Then it exits with code 0
    And its JSON output has "full" equal to false
    And its JSON output has "jobs.1.tests.0.package" equal to "./billing"
    And its JSON output has "jobs.1.tests.0.name" equal to ""
    And its JSON output has "jobs.1.tests.0.sources.0" equal to "diff billing/billing_test.go"
    And its JSON output has "jobs.1.command" equal to "go test ./billing"
    And its JSON output has "jobs.2" equal to null

  @ID-TESTS-507 @slice-92
  Scenario: A changed source file plans the tests of its package and of every importer
    Given a Go project of a cart feature and two packages
    And "billing/billing.go" holds:
      """
      package billing

      func Total() int { return 1 }
      """
    And "tax/tax.go" holds:
      """
      package tax

      import "example.com/shop/billing"

      func Rate() int { return billing.Total() }
      """
    And "ledger/ledger.go" holds:
      """
      package ledger

      import "example.com/shop/tax"

      func Sum() int { return tax.Rate() }
      """
    And "ledger/ledger_test.go" holds:
      """
      package ledger

      import "testing"

      func TestSum(t *testing.T) {}
      """
    And "pay/pay_test.go" holds:
      """
      package pay

      import (
      	"testing"

      	"example.com/shop/billing"
      )

      func TestPay(t *testing.T) { _ = billing.Total() }
      """
    And "other/other_test.go" holds:
      """
      package other

      import "testing"

      func TestOther(t *testing.T) {}
      """
    And everything is committed with the message:
      """
      feat: add the billing code
      """
    And "billing/billing.go" holds:
      """
      package billing

      func Total() int { return 2 }
      """
    And everything is committed with the message:
      """
      fix: total two
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --json"
    Then it exits with code 0
    And its JSON output has "full" equal to false
    And its JSON output has "importers" equal to true
    And its JSON output has "jobs.0.scenarios.1" equal to null
    And its JSON output has "jobs.1.tests.0.package" equal to "./billing"
    And its JSON output has "jobs.1.tests.0.sources.0" equal to "diff billing/billing.go"
    And its JSON output has "jobs.1.tests.1.package" equal to "./ledger"
    And its JSON output has "jobs.1.tests.1.sources.0" equal to "diff billing/billing.go"
    And its JSON output has "jobs.1.tests.2.package" equal to "./pay"
    And its JSON output has "jobs.1.tests.3.package" equal to "./tax"
    And its JSON output has "jobs.1.tests.4" equal to null
    And its JSON output has "jobs.1.command" equal to "itoscc_status=0; go test ./billing || itoscc_status=1; go test ./ledger || itoscc_status=1; go test ./pay || itoscc_status=1; go test ./tax || itoscc_status=1; [ \"$itoscc_status\" = 0 ]"

  @ID-TESTS-510 @slice-99
  Scenario: With --no-importers a changed source file plans the smoke set and no importer
    Given a Go project of a cart feature and two packages
    And "billing/billing.go" holds:
      """
      package billing

      func Total() int { return 1 }
      """
    And "tax/tax.go" holds:
      """
      package tax

      import "example.com/shop/billing"

      func Rate() int { return billing.Total() }
      """
    And "ledger/ledger.go" holds:
      """
      package ledger

      import "example.com/shop/tax"

      func Sum() int { return tax.Rate() }
      """
    And "ledger/ledger_test.go" holds:
      """
      package ledger

      import "testing"

      func TestSum(t *testing.T) {}
      """
    And "pay/pay_test.go" holds:
      """
      package pay

      import (
      	"testing"

      	"example.com/shop/billing"
      )

      func TestPay(t *testing.T) { _ = billing.Total() }
      """
    And "other/other_test.go" holds:
      """
      package other

      import "testing"

      func TestOther(t *testing.T) {}
      """
    And everything is committed with the message:
      """
      feat: add the billing code
      """
    And "billing/billing.go" holds:
      """
      package billing

      func Total() int { return 2 }
      """
    And everything is committed with the message:
      """
      fix: total two
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --no-importers --json"
    Then it exits with code 0
    And its JSON output has "full" equal to false
    And its JSON output has "importers" equal to false
    And its JSON output has "jobs.0.scenarios.0.sources.0" equal to "smoke"
    And its JSON output has "jobs.0.scenarios.1" equal to null
    And its JSON output has "jobs.1.tests.0.name" equal to "TestInvoiceTotal"
    And its JSON output has "jobs.1.tests.0.sources.0" equal to "smoke"
    And its JSON output has "jobs.1.tests.1" equal to null
    And its JSON output has "jobs.2" equal to null

  @ID-TESTS-511 @slice-99
  Scenario: With --no-importers a changed Test function plans that function and the smoke set
    Given a Go project of a cart feature and two packages
    And "billing/billing_test.go" holds:
      """
      package billing

      import "testing"

      //itoscc:smoke
      func TestInvoiceTotal(t *testing.T) {}

      func TestRefund(t *testing.T) { t.Log("refund") }

      func TestVoid(t *testing.T) {}
      """
    And everything is committed with the message:
      """
      test: refund and void
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --no-importers --json"
    Then it exits with code 0
    And its JSON output has "full" equal to false
    And its JSON output has "importers" equal to false
    And its JSON output has "jobs.1.tests.0.name" equal to "TestInvoiceTotal"
    And its JSON output has "jobs.1.tests.0.sources.0" equal to "smoke"
    And its JSON output has "jobs.1.tests.1.name" equal to "TestRefund"
    And its JSON output has "jobs.1.tests.1.sources.0" equal to "diff billing/billing_test.go"
    And its JSON output has "jobs.1.tests.2.name" equal to "TestVoid"
    And its JSON output has "jobs.1.tests.3" equal to null
    And its JSON output has "jobs.2" equal to null

  @ID-TESTS-512 @slice-99
  Scenario: --full ignores --no-importers
    Given a Go project of a cart feature and two packages
    When I run "itos-cc tests plan --full --no-importers --json"
    Then it exits with code 0
    And its JSON output has "full" equal to true
    And its JSON output has "importers" equal to true
    And its JSON output has "jobs.1.command" equal to "itoscc_status=0; go test ./billing || itoscc_status=1; go test ./tax || itoscc_status=1; [ \"$itoscc_status\" = 0 ]"

  @ID-TESTS-508 @slice-92
  Scenario: A change to go.mod, go.sum or a workflow plans the full suite, with its reason
    Given a Go project of a cart feature and two packages
    And "go.mod" holds:
      """
      module example.com/shop

      go 1.23
      """
    And everything is committed with the message:
      """
      chore: raise go
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --json"
    Then it exits with code 0
    And its JSON output has "full" equal to true
    And its JSON output has "reasons.0" matching "go\.mod"
    And its JSON output has "jobs.0.scenarios.2.id" equal to "@ID-CART-03"
    And its JSON output has "jobs.1.command" equal to "itoscc_status=0; go test ./billing || itoscc_status=1; go test ./tax || itoscc_status=1; [ \"$itoscc_status\" = 0 ]"
    And ".github/workflows/ci.yml" holds:
      """
      name: ci
      """
    And everything is committed with the message:
      """
      ci: add a workflow
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --json"
    Then it exits with code 0
    And its JSON output has "full" equal to true
    And its JSON output has "reasons.0" matching "\.github/workflows/ci\.yml"
    And its JSON output has "jobs.1.command" equal to "itoscc_status=0; go test ./billing || itoscc_status=1; go test ./tax || itoscc_status=1; [ \"$itoscc_status\" = 0 ]"

  @ID-TESTS-509 @slice-92
  Scenario: tests plan has no --issue, and its help says the diff selects tests
    When I run "itos-cc tests plan HEAD~1 HEAD --issue issue-12.md --json"
    Then it exits with code 80
    And its problems in --json are:
      | rule           | exit |
      | flags.unknown  | 80   |
    When I run "itos-cc help tests plan"
    Then it exits with code 0
    And its standard output does not say "--issue"
    And its standard output does not say "Done when"
    And its standard output says "diff of FROM..TO"

  # slice-103: tests plan --prior-checks FILE reads the schema 1 checks tests report
  # --passed wrote, and subtracts them from the plan before it is balanced or
  # rendered: a check is the package and test name of a unit test or a scenario ID,
  # whatever nominated it (smoke, the diff, a trailer, --full). The caller, not
  # this command, matches a check to the tree and the environment it ran in.
  # Decisions: a package selected whole with some of its tests passed keeps its
  # unlisted tests and runs go test -skip for the passed ones (the Except of the
  # job's test); one with every listed test passed, and a scenario or test with
  # nothing left, leaves no job. Smoke scenarios run by the smoke tag only while
  # none of them is credited; after that the rest are named by their IDs. A check
  # naming nothing the plan selects changes nothing; a plan with nothing left has
  # "jobs": [].
  @ID-TESTS-602 @slice-103
  Scenario: A passed smoke scenario and unit test are left out of a quick range, and the same name in another package still runs
    Given a Go project of a cart feature and two packages
    And everything is committed with the message:
      """
      feat: empty the cart

      Scenarios: ID-CART-01, ID-CART-02
      Test: ./billing TestInvoiceTotal
      Test: ./tax TestRate
      """
    And "matched.json" holds:
      """
      {"schema":1,"checks":[{"kind":"scenario","id":"@ID-CART-01"},{"kind":"unit","package":"./billing","name":"TestInvoiceTotal"},{"kind":"unit","package":"./billing","name":"TestRate"}]}
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --no-importers --prior-checks matched.json --json"
    Then it exits with code 0
    And its JSON output has "full" equal to false
    And its JSON output has "jobs.0.scenarios.0.id" equal to "@ID-CART-02"
    And its JSON output has "jobs.0.scenarios.1" equal to null
    And its JSON output has "jobs.0.command" equal to "go test ./features -godog.tags='@ID-CART-02' -godog.format=cucumber:go-scenarios-1.cucumber.json"
    And its JSON output has "jobs.1.tests.0.package" equal to "./tax"
    And its JSON output has "jobs.1.tests.0.name" equal to "TestRate"
    And its JSON output has "jobs.1.tests.1" equal to null
    And its JSON output has "jobs.1.command" equal to "go test ./tax -run '^(TestRate)$'"
    And its JSON output has "jobs.2" equal to null

  @ID-TESTS-603 @slice-103
  Scenario: --full runs only the uncredited test of a package once, with the timed tests and the catch-all balanced after the subtraction
    Given a Go project of a cart feature and two packages
    And "billing/extra_test.go" holds:
      """
      package billing

      import "testing"

      func TestExtra(t *testing.T) {}
      """
    And "times.json" holds:
      """
      {"schema": 1, "go": {"unit": {"./billing TestInvoiceTotal": 900, "./billing TestRefund": 900}, "packages": {"./tax": 1}}}
      """
    And "matched.json" holds:
      """
      {"schema":1,"checks":[{"kind":"unit","package":"./billing","name":"TestInvoiceTotal"},{"kind":"unit","package":"./billing","name":"TestRefund"}]}
      """
    When I run "itos-cc tests plan --full --shards 2 --timings times.json --prior-checks matched.json --json"
    Then it exits with code 0
    And its JSON output has "jobs.2.name" equal to "go-unit-1"
    And its JSON output has "jobs.2.tests.0.package" equal to "./billing"
    And its JSON output has "jobs.2.tests.0.name" equal to ""
    And its JSON output has "jobs.2.tests.0.except.0" equal to "TestInvoiceTotal"
    And its JSON output has "jobs.2.tests.0.except.1" equal to "TestRefund"
    And its JSON output has "jobs.2.tests.1" equal to null
    And its JSON output has "jobs.2.command" equal to "go test ./billing -skip '^(TestInvoiceTotal|TestRefund)$'"
    And its JSON output has "jobs.3.name" equal to "go-unit-2"
    And its JSON output has "jobs.3.tests.0.package" equal to "./tax"
    And its JSON output has "jobs.3.command" equal to "go test ./tax"
    And its JSON output has "jobs.4" equal to null

  @ID-TESTS-604 @slice-103
  Scenario: A package the diff selects whole runs its remaining tests, in a range and with --full without timings
    Given a Go project of a cart feature and two packages
    And "billing/billing_test.go" holds:
      """
      package billing

      import "testing"

      //itoscc:smoke
      func TestInvoiceTotal(t *testing.T) {}

      func TestRefund(t *testing.T) {}

      func helper() int { return 1 }
      """
    And everything is committed with the message:
      """
      test: add a helper
      """
    And "matched.json" holds:
      """
      {"schema":1,"checks":[{"kind":"unit","package":"./billing","name":"TestInvoiceTotal"}]}
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --no-importers --prior-checks matched.json --json"
    Then it exits with code 0
    And its JSON output has "jobs.1.tests.0.package" equal to "./billing"
    And its JSON output has "jobs.1.tests.0.name" equal to ""
    And its JSON output has "jobs.1.tests.0.except.0" equal to "TestInvoiceTotal"
    And its JSON output has "jobs.1.tests.0.sources.0" equal to "diff billing/billing_test.go"
    And its JSON output has "jobs.1.command" equal to "go test ./billing -skip '^(TestInvoiceTotal)$'"
    And its JSON output has "jobs.2" equal to null
    When I run "itos-cc tests plan --full --prior-checks matched.json --json"
    Then it exits with code 0
    And its JSON output has "jobs.1.command" equal to "itoscc_status=0; go test ./billing -skip '^(TestInvoiceTotal)$' || itoscc_status=1; go test ./tax || itoscc_status=1; [ \"$itoscc_status\" = 0 ]"

  @ID-TESTS-605 @slice-103
  Scenario: A custom scenario command names exactly the remaining IDs once some of the smoke set passed
    Given a Go project of a cart feature and two packages
    And "features/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01 @smoke
        Scenario: Adding an item
          When I add an item

        @ID-CART-02 @smoke
        Scenario: Removing an item
          When I remove an item

        @ID-CART-03 @smoke
        Scenario: Emptying the cart
          When I empty the cart
      """
    And "itos-cc.yaml" holds:
      """
      tests:
        go:
          scenarios: make scenarios IDS="{ids}" TAGS={tags} OUT={report}
      """
    And everything is committed with the message:
      """
      test: more smoke
      """
    And everything is committed with the message:
      """
      docs: nothing else
      """
    And "matched.json" holds:
      """
      {"schema":1,"checks":[{"kind":"scenario","id":"@ID-CART-01"}]}
      """
    When I run "itos-cc tests plan HEAD~1 HEAD --no-importers --prior-checks matched.json --json"
    Then it exits with code 0
    And its JSON output has "jobs.0.scenarios.0.id" equal to "@ID-CART-02"
    And its JSON output has "jobs.0.scenarios.0.sources.0" equal to "smoke"
    And its JSON output has "jobs.0.scenarios.1.id" equal to "@ID-CART-03"
    And its JSON output has "jobs.0.scenarios.2" equal to null
    And its JSON output has "jobs.0.command" equal to "make scenarios IDS=\"ID-CART-02 ID-CART-03\" TAGS='@ID-CART-02,@ID-CART-03' OUT=go-scenarios-1.cucumber.json"

  @ID-TESTS-606 @slice-103
  Scenario: With every selected check passed no job is left, and empty or unrelated checks change nothing
    Given a Go project of a cart feature and two packages
    And "all.json" holds:
      """
      {"schema":1,"checks":[{"kind":"scenario","id":"@ID-CART-01"},{"kind":"unit","package":"./billing","name":"TestInvoiceTotal"}]}
      """
    And "none.json" holds:
      """
      {"schema":1,"checks":[]}
      """
    And "other.json" holds:
      """
      {"schema":1,"checks":[{"kind":"scenario","id":"@ID-CART-99"},{"kind":"unit","package":"./tax","name":"TestNope"},{"kind":"unit","package":"./billing","name":"TestRefund"}]}
      """
    When I run "itos-cc tests plan HEAD HEAD --no-importers --prior-checks all.json --json"
    Then it exits with code 0
    And its JSON output has "full" equal to false
    And its JSON output has "jobs" equal to []
    When I run "itos-cc tests plan HEAD HEAD --no-importers --prior-checks none.json --json"
    Then it exits with code 0
    And its JSON output has "jobs.0.command" equal to "go test ./features -godog.tags='@smoke' -godog.format=cucumber:go-scenarios-1.cucumber.json"
    And its JSON output has "jobs.1.command" equal to "go test ./billing -run '^(TestInvoiceTotal)$'"
    And its JSON output has "jobs.2" equal to null
    When I run "itos-cc tests plan HEAD HEAD --no-importers --prior-checks other.json --json"
    Then it exits with code 0
    And its JSON output has "jobs.0.command" equal to "go test ./features -godog.tags='@smoke' -godog.format=cucumber:go-scenarios-1.cucumber.json"
    And its JSON output has "jobs.1.command" equal to "go test ./billing -run '^(TestInvoiceTotal)$'"
    And its JSON output has "jobs.2" equal to null

  # bug-18 (donvargax/itos-cc#117): a Go package's Example with an Output comment
  # and its Fuzz seeds run under go test but are no Test function, so with every
  # Test of the package credited the package was dropped and they never ran.
  # The package's runnable Examples and Fuzz functions count as its tests when
  # the credit is subtracted: only a check naming one (the top-level name the Go
  # JSON reports, a seed being its subtest) credits it. Whole-package selection,
  # named and smoke selection, and schema 1 are untouched. The cart packages are
  # credited in full, with the cart's scenarios, so only ./pkg is left in the plan. Decisions 601, 636, 644
  # and 645: count only actual matching checks.
  @ID-TESTS-607 @slice-103 @bug-18
  Scenario: --full with credit for TestA alone still runs the package's Example and Fuzz seed once, and nothing once all three passed
    Given a Go project of a cart feature and two packages
    And "pkg/pkg_test.go" holds:
      """
      package pkg

      import "testing"

      func TestA(t *testing.T) {}

      func ExampleHello() {
      	// Output:
      }

      func FuzzSeed(f *testing.F) {
      	f.Add(1)
      	f.Fuzz(func(t *testing.T, n int) {})
      }
      """
    And "only-a.json" holds:
      """
      {"schema":1,"checks":[{"kind":"scenario","id":"@ID-CART-01"},{"kind":"scenario","id":"@ID-CART-02"},{"kind":"scenario","id":"@ID-CART-03"},{"kind":"unit","package":"./billing","name":"TestInvoiceTotal"},{"kind":"unit","package":"./billing","name":"TestRefund"},{"kind":"unit","package":"./tax","name":"TestRate"},{"kind":"unit","package":"./pkg","name":"TestA"}]}
      """
    And "all-three.json" holds:
      """
      {"schema":1,"checks":[{"kind":"scenario","id":"@ID-CART-01"},{"kind":"scenario","id":"@ID-CART-02"},{"kind":"scenario","id":"@ID-CART-03"},{"kind":"unit","package":"./billing","name":"TestInvoiceTotal"},{"kind":"unit","package":"./billing","name":"TestRefund"},{"kind":"unit","package":"./tax","name":"TestRate"},{"kind":"unit","package":"./pkg","name":"TestA"},{"kind":"unit","package":"./pkg","name":"ExampleHello"},{"kind":"unit","package":"./pkg","name":"FuzzSeed"}]}
      """
    When I run "itos-cc tests plan --full --prior-checks only-a.json --json"
    Then it exits with code 0
    And its JSON output has "jobs.0.tests.0.package" equal to "./pkg"
    And its JSON output has "jobs.0.tests.0.name" equal to ""
    And its JSON output has "jobs.0.tests.0.except.0" equal to "TestA"
    And its JSON output has "jobs.0.tests.0.except.1" equal to null
    And its JSON output has "jobs.0.tests.1" equal to null
    And its JSON output has "jobs.0.command" equal to "go test ./pkg -skip '^(TestA)$'"
    And its JSON output has "jobs.1" equal to null
    When I run "itos-cc tests plan --full --prior-checks all-three.json --json"
    Then it exits with code 0
    And its JSON output has "jobs" equal to []

  # A package of ordinary tests fully credited stays empty (the cart's billing and
  # tax above, credited in full). With timings, TestB is split out as its own timed job (the
  # second shard, the catch-all and it tying in weight), TestA is credited, and the untimed example and seed stay in the catch-all, which skips
  # both named tests: each of the three remaining runs once.
  @ID-TESTS-608 @slice-103 @bug-18
  Scenario: A mixed package with timings and shards runs TestB, the Example and the Fuzz seed once each
    Given a Go project of a cart feature and two packages
    And "pkg/pkg_test.go" holds:
      """
      package pkg

      import "testing"

      func TestA(t *testing.T) {}

      func TestB(t *testing.T) {}

      func ExampleHello() {
      	// Output:
      }

      func FuzzSeed(f *testing.F) {
      	f.Add(1)
      	f.Fuzz(func(t *testing.T, n int) {})
      }
      """
    And "times.json" holds:
      """
      {"schema": 1, "go": {"unit": {"./pkg TestB": 900}}}
      """
    And "only-a.json" holds:
      """
      {"schema":1,"checks":[{"kind":"scenario","id":"@ID-CART-01"},{"kind":"scenario","id":"@ID-CART-02"},{"kind":"scenario","id":"@ID-CART-03"},{"kind":"unit","package":"./billing","name":"TestInvoiceTotal"},{"kind":"unit","package":"./billing","name":"TestRefund"},{"kind":"unit","package":"./tax","name":"TestRate"},{"kind":"unit","package":"./pkg","name":"TestA"}]}
      """
    When I run "itos-cc tests plan --full --shards 2 --timings times.json --prior-checks only-a.json --json"
    Then it exits with code 0
    And its JSON output has "jobs.0.tests.0.package" equal to "./pkg"
    And its JSON output has "jobs.0.tests.0.name" equal to ""
    And its JSON output has "jobs.0.tests.0.except.0" equal to "TestA"
    And its JSON output has "jobs.0.tests.0.except.1" equal to "TestB"
    And its JSON output has "jobs.0.command" equal to "go test ./pkg -skip '^(TestA|TestB)$'"
    And its JSON output has "jobs.1.tests.0.package" equal to "./pkg"
    And its JSON output has "jobs.1.tests.0.name" equal to "TestB"
    And its JSON output has "jobs.1.command" equal to "go test ./pkg -run '^(TestB)$'"
    And its JSON output has "jobs.2" equal to null
