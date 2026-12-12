Feature: Tests report: one reader for go test -json and Cucumber JSON
  tests report reads a test run's report, go test -json (JSON lines) or a
  Cucumber JSON report (godog's, Cucumber.js's, behave's, Cucumber-JVM's), by
  what it starts with, and prints the run's log, the tests it skipped with
  their reasons and a timings table, slowest first. It merges the times into a
  timings file the plan reads, appends a Markdown summary to the step summary,
  and writes the issue body of a red nightly. It exits 0 when it read the
  report, even with failing tests: the test step's own exit is the red signal.

  # smoke: a go test -json report read into its log, skipped tests with reasons and timings, the reader every other case departs from
  @ID-TESTS-200 @slice-87 @smoke
  Scenario: A go test -json report is read, with its failure, skip reason and timings
    Given "go.mod" holds:
      """
      module example.com/m
      """
    And "unit.json" holds:
      """
      {"Action":"start","Package":"example.com/m/internal/billing"}
      {"Action":"run","Package":"example.com/m/internal/billing","Test":"TestPass"}
      {"Action":"output","Package":"example.com/m/internal/billing","Test":"TestPass","Output":"=== RUN   TestPass\n"}
      {"Action":"output","Package":"example.com/m/internal/billing","Test":"TestPass","Output":"--- PASS: TestPass (0.02s)\n"}
      {"Action":"pass","Package":"example.com/m/internal/billing","Test":"TestPass","Elapsed":0.02}
      {"Action":"run","Package":"example.com/m/internal/billing","Test":"TestFail"}
      {"Action":"output","Package":"example.com/m/internal/billing","Test":"TestFail","Output":"=== RUN   TestFail\n"}
      {"Action":"output","Package":"example.com/m/internal/billing","Test":"TestFail","Output":"    billing_test.go:12: got 3, want 4\n"}
      {"Action":"output","Package":"example.com/m/internal/billing","Test":"TestFail","Output":"--- FAIL: TestFail (0.01s)\n"}
      {"Action":"fail","Package":"example.com/m/internal/billing","Test":"TestFail","Elapsed":0.01}
      {"Action":"run","Package":"example.com/m/internal/billing","Test":"TestSkip"}
      {"Action":"output","Package":"example.com/m/internal/billing","Test":"TestSkip","Output":"=== RUN   TestSkip\n"}
      {"Action":"output","Package":"example.com/m/internal/billing","Test":"TestSkip","Output":"    billing_test.go:20: needs a database\n"}
      {"Action":"output","Package":"example.com/m/internal/billing","Test":"TestSkip","Output":"--- SKIP: TestSkip (0.00s)\n"}
      {"Action":"skip","Package":"example.com/m/internal/billing","Test":"TestSkip","Elapsed":0}
      {"Action":"output","Package":"example.com/m/internal/billing","Output":"FAIL\n"}
      {"Action":"output","Package":"example.com/m/internal/billing","Output":"FAIL\texample.com/m/internal/billing\t0.05s\n"}
      {"Action":"fail","Package":"example.com/m/internal/billing","Elapsed":0.05}
      """
    When I run "itos-cc tests report unit.json"
    Then it exits with code 0
    And its standard output says "--- FAIL: TestFail (0.01s)"
    And its standard output says "Skipped (1):"
    And its standard output says "./internal/billing TestSkip: needs a database"
    And its standard output says "Timings, slowest first:"
    And its standard output says "0.02s  ./internal/billing TestPass"

  @ID-TESTS-201 @slice-87
  Scenario: A godog Cucumber JSON report is read, with its failure, skip reason and timings
    Given "cart.cucumber.json" holds:
      """
      [{"uri":"features/cart.feature","id":"cart","keyword":"Feature","name":"Cart","elements":[
        {"id":"cart;adding","keyword":"Scenario","name":"Adding an item","type":"scenario","tags":[{"name":"@ID-CART-01"}],"steps":[
          {"keyword":"When ","name":"I add an item","result":{"status":"passed","duration":1230000000}}]},
        {"id":"cart;removing","keyword":"Scenario","name":"Removing an item","type":"scenario","tags":[{"name":"@ID-CART-02"}],"steps":[
          {"keyword":"When ","name":"I remove an item","result":{"status":"failed","duration":50000000,"error_message":"expected 0 items, got 1"}}]},
        {"id":"cart;paying","keyword":"Scenario","name":"Paying","type":"scenario","tags":[{"name":"@ID-CART-03"}],"steps":[
          {"keyword":"Given ","name":"a card","result":{"status":"skipped","error_message":"no card reader in CI"}}]}
      ]}]
      """
    When I run "itos-cc tests report cart.cucumber.json"
    Then it exits with code 0
    And its standard output says "Feature: Cart"
    And its standard output says "Scenario: Removing an item"
    And its standard output says "When I remove an item: failed"
    And its standard output says "Skipped (1):"
    And its standard output says "@ID-CART-03: no card reader in CI"
    And its standard output says "1.23s  @ID-CART-01"

  @ID-TESTS-202 @slice-87
  Scenario: --timings merges the run's times into the file and keeps the other tests' times
    Given "go.mod" holds:
      """
      module example.com/m
      """
    And "timings.json" holds:
      """
      {"schema": 1, "go": {"scenarios": {"@ID-OLD-01": 4.5}, "unit": {"./internal/tax TestRate": 0.3}, "packages": {"./internal/tax": 0.4}}}
      """
    And "unit.json" holds:
      """
      {"Action":"run","Package":"example.com/m/internal/billing","Test":"TestPass"}
      {"Action":"output","Package":"example.com/m/internal/billing","Test":"TestPass","Output":"--- PASS: TestPass (0.02s)\n"}
      {"Action":"pass","Package":"example.com/m/internal/billing","Test":"TestPass","Elapsed":0.02}
      {"Action":"pass","Package":"example.com/m/internal/billing","Elapsed":0.51}
      """
    When I run "itos-cc tests report unit.json --timings timings.json"
    Then it exits with code 0
    And the file "timings.json" says:
      """
      "./internal/billing TestPass": 0.02
      """
    And the file "timings.json" says:
      """
      "./internal/billing": 0.51
      """
    And the file "timings.json" says:
      """
      "./internal/tax TestRate": 0.3
      """
    And the file "timings.json" says:
      """
      "@ID-OLD-01": 4.5
      """
    And the file "timings.json" says:
      """
      "schema": 1
      """

  @ID-TESTS-203 @slice-87
  Scenario: The step summary is appended to GITHUB_STEP_SUMMARY
    Given "go.mod" holds:
      """
      module example.com/m
      """
    And "summary.md" holds:
      """
      an earlier step's summary
      """
    And "unit.json" holds:
      """
      {"Action":"run","Package":"example.com/m/internal/billing","Test":"TestPass"}
      {"Action":"pass","Package":"example.com/m/internal/billing","Test":"TestPass","Elapsed":0.02}
      {"Action":"run","Package":"example.com/m/internal/billing","Test":"TestFail"}
      {"Action":"output","Package":"example.com/m/internal/billing","Test":"TestFail","Output":"    billing_test.go:12: got 3, want 4\n"}
      {"Action":"fail","Package":"example.com/m/internal/billing","Test":"TestFail","Elapsed":0.01}
      {"Action":"run","Package":"example.com/m/internal/billing","Test":"TestSkip"}
      {"Action":"output","Package":"example.com/m/internal/billing","Test":"TestSkip","Output":"    billing_test.go:20: needs a database\n"}
      {"Action":"skip","Package":"example.com/m/internal/billing","Test":"TestSkip","Elapsed":0}
      """
    When itos-cc runs with "tests report unit.json" and the environment "GITHUB_STEP_SUMMARY=summary.md"
    Then it exits with code 0
    And the file "summary.md" says:
      """
      an earlier step's summary
      """
    And the file "summary.md" says:
      """
      Passed: 1
      """
    And the file "summary.md" says:
      """
      Failed: 1
      """
    And the file "summary.md" says:
      """
      Skipped: 1
      """
    And the file "summary.md" says:
      """
      ./internal/billing TestFail
      """
    And the file "summary.md" says:
      """
      got 3, want 4
      """
    And the file "summary.md" says:
      """
      ./internal/billing TestSkip: needs a database
      """
    And the file "summary.md" says:
      """
      0.02s  ./internal/billing TestPass
      """

  @ID-TESTS-204 @slice-87
  Scenario: --nightly-red prints each job's failing tests as an issue body
    Given "go.mod" holds:
      """
      module example.com/m
      """
    And "go-scenarios-1.cucumber.json" holds:
      """
      [{"uri":"features/cart.feature","id":"cart","keyword":"Feature","name":"Cart","elements":[
        {"id":"cart;removing","keyword":"Scenario","name":"Removing an item","type":"scenario","tags":[{"name":"@ID-CART-02"}],"steps":[
          {"keyword":"When ","name":"I remove an item","result":{"status":"failed","duration":50000000,"error_message":"expected 0 items, got 1"}}]}
      ]}]
      """
    And "go-unit-1.json" holds:
      """
      {"Action":"run","Package":"example.com/m/internal/billing","Test":"TestFail"}
      {"Action":"output","Package":"example.com/m/internal/billing","Test":"TestFail","Output":"    billing_test.go:12: got 3, want 4\n"}
      {"Action":"fail","Package":"example.com/m/internal/billing","Test":"TestFail","Elapsed":0.01}
      """
    When I run "itos-cc tests report --nightly-red go-scenarios-1=go-scenarios-1.cucumber.json go-unit-1=go-unit-1.json"
    Then it exits with code 0
    And the first line of its standard output is "## go-scenarios-1"
    And its standard output says "@ID-CART-02"
    And its standard output says "features/cart.feature"
    And its standard output says "expected 0 items, got 1"
    And its standard output says "## go-unit-1"
    And its standard output says "./internal/billing TestFail"
    And its standard output says "billing_test.go"
    And its standard output says "got 3, want 4"

  @ID-TESTS-205 @slice-87
  Scenario: An input that is neither go test -json nor Cucumber JSON exits 80
    Given "bad.txt" holds:
      """
      this is not a test report
      """
    When I run "itos-cc tests report bad.txt"
    Then it exits with code 80
    And the problem is "report.unknown-format", with file "bad.txt"

  @ID-TESTS-206 @slice-87
  Scenario: A report file that is not there exits 80
    When I run "itos-cc tests report missing.json"
    Then it exits with code 80
    And the problem is "report.unreadable", with file "missing.json"

  @ID-TESTS-207 @bug-15
  Scenario: Reading go test -json with --timings outside a module's checkout says so on standard error
    Given "timings.json" holds:
      """
      {"schema": 1}
      """
    And "unit.json" holds:
      """
      {"Action":"run","Package":"example.com/m/internal/billing","Test":"TestPass"}
      {"Action":"pass","Package":"example.com/m/internal/billing","Test":"TestPass","Elapsed":0.02}
      {"Action":"pass","Package":"example.com/m/internal/billing","Elapsed":0.03}
      """
    When I run "itos-cc tests report unit.json --timings timings.json"
    Then it exits with code 0
    And its error output says "keyed by import path"
    And its error output says "run report in the module's checkout"

  @ID-TESTS-208 @bug-15
  Scenario: Reading go test -json with --timings in a module's checkout says nothing on standard error
    Given "go.mod" holds:
      """
      module example.com/m
      """
    And "timings.json" holds:
      """
      {"schema": 1}
      """
    And "unit.json" holds:
      """
      {"Action":"run","Package":"example.com/m/internal/billing","Test":"TestPass"}
      {"Action":"pass","Package":"example.com/m/internal/billing","Test":"TestPass","Elapsed":0.02}
      {"Action":"pass","Package":"example.com/m/internal/billing","Elapsed":0.03}
      """
    When I run "itos-cc tests report unit.json --timings timings.json"
    Then it exits with code 0
    And its error output does not say "keyed by import path"

  @ID-TESTS-402 @slice-90
  Scenario: --timings keys per-test times by top-level test, a subtest's time staying in its parent
    Given "go.mod" holds:
      """
      module example.com/m
      """
    And "timings.json" holds:
      """
      {"schema": 1}
      """
    And "unit.json" holds:
      """
      {"Action":"run","Package":"example.com/m/internal/billing","Test":"TestParent"}
      {"Action":"run","Package":"example.com/m/internal/billing","Test":"TestParent/a"}
      {"Action":"pass","Package":"example.com/m/internal/billing","Test":"TestParent/a","Elapsed":0.2}
      {"Action":"run","Package":"example.com/m/internal/billing","Test":"TestParent/b"}
      {"Action":"pass","Package":"example.com/m/internal/billing","Test":"TestParent/b","Elapsed":0.3}
      {"Action":"pass","Package":"example.com/m/internal/billing","Test":"TestParent","Elapsed":0.5}
      {"Action":"pass","Package":"example.com/m/internal/billing","Elapsed":0.6}
      """
    When I run "itos-cc tests report unit.json --timings timings.json"
    Then it exits with code 0
    And the file "timings.json" says:
      """
      "./internal/billing TestParent": 0.5
      """
    And the file "timings.json" does not say:
      """
      TestParent/a
      """

  # slice-103: --passed writes the checks a run completed, the evidence a caller
  # passes to tests plan --prior-checks. One file is read per call. Decisions:
  # only a top-level Go test that ended in pass counts, by module-relative package
  # and name; a subtest, a package, a skip, a failure and a test that never
  # finished (no result event) are no check, and a parent whose subtest passed
  # but which failed itself has no partial credit. The file is
  # {"schema":1,"checks":[...]}, sorted, one object a check, replacing the
  # file's text.
  @ID-TESTS-600 @slice-103
  Scenario: --passed writes the completed top-level Go tests by module-relative package and name
    Given "go.mod" holds:
      """
      module example.com/shop
      """
    And "unit.json" holds:
      """
      {"Action":"run","Package":"example.com/shop/billing","Test":"TestPass"}
      {"Action":"run","Package":"example.com/shop/billing","Test":"TestPass/child"}
      {"Action":"pass","Package":"example.com/shop/billing","Test":"TestPass/child","Elapsed":0.01}
      {"Action":"pass","Package":"example.com/shop/billing","Test":"TestPass","Elapsed":0.02}
      {"Action":"run","Package":"example.com/shop/billing","Test":"TestParent"}
      {"Action":"run","Package":"example.com/shop/billing","Test":"TestParent/a"}
      {"Action":"pass","Package":"example.com/shop/billing","Test":"TestParent/a","Elapsed":0.01}
      {"Action":"fail","Package":"example.com/shop/billing","Test":"TestParent","Elapsed":0.02}
      {"Action":"run","Package":"example.com/shop/billing","Test":"TestSkip"}
      {"Action":"output","Package":"example.com/shop/billing","Test":"TestSkip","Output":"    billing_test.go:20: needs a database\n"}
      {"Action":"skip","Package":"example.com/shop/billing","Test":"TestSkip","Elapsed":0}
      {"Action":"run","Package":"example.com/shop/billing","Test":"TestFail"}
      {"Action":"fail","Package":"example.com/shop/billing","Test":"TestFail","Elapsed":0.01}
      {"Action":"run","Package":"example.com/shop/billing","Test":"TestUnfinished"}
      {"Action":"output","Package":"example.com/shop/billing","Test":"TestUnfinished","Output":"=== RUN   TestUnfinished\n"}
      {"Action":"fail","Package":"example.com/shop/billing","Elapsed":0.05}
      {"Action":"run","Package":"example.com/shop/tax","Test":"TestRate"}
      {"Action":"pass","Package":"example.com/shop/tax","Test":"TestRate","Elapsed":0.01}
      {"Action":"pass","Package":"example.com/shop/tax","Elapsed":0.02}
      """
    And "passed.json" holds:
      """
      {"schema":1,"checks":[{"kind":"unit","package":"./old","name":"TestStale"}]}
      """
    When I run "itos-cc tests report unit.json --passed passed.json"
    Then it exits with code 0
    And its standard output says "Skipped (1):"
    And the JSON file "passed.json" is:
      """
      {"schema":1,"checks":[{"kind":"unit","package":"./billing","name":"TestPass"},{"kind":"unit","package":"./tax","name":"TestRate"}]}
      """

  # Decisions: a scenario is a check by its ID tag, complete only when every row
  # of it in the checkout's live feature file passed (a plain scenario is one
  # row, an outline one per Examples row, told apart by their line in the report).
  # A row that is missing, skipped or failed, a row repeated, an ID that is no
  # live scenario in the checkout: no credit for it.
  @ID-TESTS-601 @slice-103
  Scenario: --passed credits a Cucumber scenario only when every example row of it passed
    Given "features/cart.feature" holds:
      """
      Feature: Cart

        @ID-CART-01
        Scenario: Adding an item
          When I add an item

        @ID-CART-05
        Scenario Outline: Sizing
          When I add <n> items

          Examples:
            | n |
            | 1 |
            | 2 |
      """
    And "one.json" holds:
      """
      [{"uri":"features/cart.feature","id":"cart","keyword":"Feature","name":"Cart","elements":[
        {"id":"cart;adding-an-item","keyword":"Scenario","name":"Adding an item","type":"scenario","line":4,"tags":[{"name":"@ID-CART-01"}],"steps":[
          {"keyword":"When ","name":"I add an item","result":{"status":"passed","duration":1000}}]},
        {"id":"cart;sizing;;2","keyword":"Scenario Outline","name":"Sizing","type":"scenario","line":13,"tags":[{"name":"@ID-CART-05"}],"steps":[
          {"keyword":"When ","name":"I add 1 items","result":{"status":"passed","duration":1000}}]},
        {"id":"cart;sizing;;3","keyword":"Scenario Outline","name":"Sizing","type":"scenario","line":14,"tags":[{"name":"@ID-CART-05"}],"steps":[
          {"keyword":"When ","name":"I add 2 items","result":{"status":"failed","duration":1000,"error_message":"boom"}}]}
      ]}]
      """
    And "both.json" holds:
      """
      [{"uri":"features/cart.feature","id":"cart","keyword":"Feature","name":"Cart","elements":[
        {"id":"cart;sizing;;2","keyword":"Scenario Outline","name":"Sizing","type":"scenario","line":13,"tags":[{"name":"@ID-CART-05"}],"steps":[
          {"keyword":"When ","name":"I add 1 items","result":{"status":"passed","duration":1000}}]},
        {"id":"cart;sizing;;3","keyword":"Scenario Outline","name":"Sizing","type":"scenario","line":14,"tags":[{"name":"@ID-CART-05"}],"steps":[
          {"keyword":"When ","name":"I add 2 items","result":{"status":"passed","duration":1000}}]}
      ]}]
      """
    And "repeated.json" holds:
      """
      [{"uri":"features/cart.feature","id":"cart","keyword":"Feature","name":"Cart","elements":[
        {"id":"cart;sizing;;2","keyword":"Scenario Outline","name":"Sizing","type":"scenario","line":13,"tags":[{"name":"@ID-CART-05"}],"steps":[
          {"keyword":"When ","name":"I add 1 items","result":{"status":"passed","duration":1000}}]},
        {"id":"cart;sizing;;2","keyword":"Scenario Outline","name":"Sizing","type":"scenario","line":13,"tags":[{"name":"@ID-CART-05"}],"steps":[
          {"keyword":"When ","name":"I add 1 items","result":{"status":"passed","duration":1000}}]},
        {"id":"cart;sizing;;3","keyword":"Scenario Outline","name":"Sizing","type":"scenario","line":14,"tags":[{"name":"@ID-CART-05"}],"steps":[
          {"keyword":"When ","name":"I add 2 items","result":{"status":"skipped","duration":0}}]}
      ]}]
      """
    And "passed.json" holds:
      """
      {"schema":1,"checks":[{"kind":"unit","package":"./old","name":"TestStale"}]}
      """
    When I run "itos-cc tests report one.json --passed passed.json"
    Then it exits with code 0
    And the JSON file "passed.json" is:
      """
      {"schema":1,"checks":[{"kind":"scenario","id":"@ID-CART-01"}]}
      """
    When I run "itos-cc tests report both.json --passed passed.json"
    Then it exits with code 0
    And the JSON file "passed.json" is:
      """
      {"schema":1,"checks":[{"kind":"scenario","id":"@ID-CART-05"}]}
      """
    When I run "itos-cc tests report repeated.json --passed passed.json"
    Then it exits with code 0
    And the JSON file "passed.json" is:
      """
      {"schema":1,"checks":[]}
      """
