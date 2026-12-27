Feature: Duplicate functions
  "Which functions are the same code with the names changed?" Each function's
  syntax tree is normalized and fingerprinted, and pairs in the same language
  are compared by the Jaccard similarity of their fingerprints.

  @ID-DRY-01
  Scenario: Defaults
    When I run "itos-cc dry" without options
    Then pairs scoring at least 0.82 are reported
    And functions shorter than 4 lines or with fewer than 20 normalized nodes are not candidates

  # smoke: renamed code normalized to the same fingerprint in three languages, compared directly
  @ID-DRY-02 @smoke
  Scenario Outline: Renamed code scores 1
    Given the <language> functions:
      """
      <first>
      <second>
      """
    When the two functions are compared directly
    Then their similarity is 1.00

    Examples:
      | language   | first                                                                        | second                                                                                 |
      | TypeScript | function alpha(xs) { const ys = filter(xs, odd); return map(ys, 1); }        | function beta(items) { const kept = filter(items, even); return map(kept, 2); }        |
      | Go         | func alpha(xs []int) []int { ys := filter(xs, odd); return mapf(ys, 1) }     | func beta(items []int) []int { kept := filter(items, even); return mapf(kept, 2) }     |
      | Kotlin     | fun alpha(xs: List<Int>): List<Int> { val ys = filter(xs, odd); return map(ys, 1) } | fun beta(items: List<Int>): List<Int> { val kept = filter(items, even); return map(kept, 2) } |

    @slice-29
    Examples:
      | language | first                                                                        | second                                                                                 |
      | Dart     | List<int> alpha(List<int> xs) { final ys = filter(xs, odd); return map(ys, 1); } | List<int> beta(List<int> items) { final kept = filter(items, even); return map(kept, 2); } |

  @ID-DRY-03
  Scenario: Field names do not matter
    Given the TypeScript functions:
      """
      function f(order) { return order.total * 2; }
      function g(row) { return row.amount * 3; }
      """
    When the two functions are compared directly
    Then their similarity is 1.00

  @ID-DRY-04
  Scenario Outline: Called functions and operators do matter
    Given the TypeScript function "function f(xs) { const ys = filter(xs, odd); return map(ys, inc); }"
    And a copy of it with <change>
    When the two functions are compared directly
    Then their similarity is above 0 and below 1

    Examples:
      | change                                   |
      | reject called instead of filter          |
      | " - 1" subtracted from the return value  |

  # slice-29: Dart's grammar has no call node, a call being a name or a
  # selector followed by its arguments, so a Dart function's calls are read
  # from those chains: the function called still matters.
  @slice-29 @ID-DRY-19
  Scenario Outline: A Dart function's called functions and operators do matter
    Given the Dart function "int f(List<int> xs) { final ys = filter(xs, odd); return map(ys, inc); }"
    And a copy of it with <change>
    When the two functions are compared directly
    Then their similarity is above 0 and below 1

    Examples:
      | change                                   |
      | reject called instead of filter          |
      | " - 1" subtracted from the return value  |

  @ID-DRY-05
  Scenario: Comments do not count
    Given the Python functions:
      """
      def f(x):
          return g(x)

      def f(x):
          # explain
          return g(x)  # why
      """
    When the two functions are compared directly
    Then their similarity is 1.00

  @ID-DRY-06
  Scenario: Unrelated code scores low
    Given the TypeScript functions:
      """
      function f(xs) { for (const x of xs) { if (x > 0) { total += x; } } return total; }
      function g(s) { return fetch(url(s)).then(parse).catch(report); }
      """
    When the two functions are compared directly
    Then their similarity is at most 0.3

  @ID-DRY-07
  Scenario: Near copies are reported
    Given invoice.py renders an invoice's lines and total
    And receipt.py renders a receipt the same way, plus one footer line
    And parse.py holds an unrelated parser
    When I run "itos-cc dry"
    Then exactly one pair is reported: invoice.py#render and receipt.py#render
    And its score is at least 0.82 but below 1

  @ID-DRY-08
  Scenario: Only functions in the same language are compared
    Given a TypeScript function and a Python function with the same logic
    When I run "itos-cc dry"
    Then they are not compared

  @ID-DRY-09
  Scenario: Small functions are not candidates
    Given two identical 2-line functions
    When I run "itos-cc dry"
    Then they are not reported

  @ID-DRY-10
  Scenario: Text output
    Given two functions that score 0.95 in TypeScript
    When I run "itos-cc dry"
    Then stdout shows:
      """
      DUPLICATE score=0.95 typescript
        src/a.ts:3-12  a#total
        src/b.ts:7-16  b#sum
      """
    And pairs are listed best first

  @ID-DRY-11
  Scenario: Copies of one function are one group
    Given four copies of one helper, every pair of them scoring between 0.90 and 1.00
    When I run "itos-cc dry"
    Then stdout shows one entry, not six pairs:
      """
      DUPLICATE score=0.90–1.00 go
        a.go:1-9  a#f
        b.go:1-9  b#f
        c.go:1-9  c#f
        d.go:1-9  d#f
      """
    And a group holds every function linked to another member by a pair at or above the threshold
    And groups are listed best first, then largest first

  @ID-DRY-12
  Scenario: Checking a change against the whole project
    Given src/new.ts duplicates a function in src/old.ts
    And src/x.ts and src/y.ts duplicate each other
    When I run "itos-cc dry src/new.ts"
    Then the pair from src/new.ts and src/old.ts is reported
    But the pair from src/x.ts and src/y.ts is not reported

  @ID-DRY-13
  Scenario: Checking changed files
    When I run "itos-cc dry --changed"
    Then only pairs with at least one function in a changed file are reported
    And those functions are compared against every source in the project

  @ID-DRY-14
  Scenario: Tuning what counts as a duplicate
    When I run "itos-cc dry --threshold 0.9 --min-lines 8 --min-nodes 40"
    Then only pairs scoring at least 0.9 among functions of 8+ lines and 40+ nodes are reported

  @ID-DRY-15
  Scenario: Snapshot and JSON
    When I run "itos-cc dry --json"
    Then stdout is one object with "schema": 1, "ok", "threshold", "candidates", and "groups"
    And .metrics/dry.json holds the version, the threshold, the candidates, and the groups
    And each candidate has score, language, and left and right sides with file, lines, namespace, name, and nodes
    And each group has language, min_score, max_score, and its members

  @ID-DRY-16
  Scenario: No duplicates is an empty list
    Given no pair reaches the threshold
    When I run "itos-cc dry --json"
    Then "candidates" and "groups" are empty lists, not null

  @ID-DRY-17
  Scenario: A focus with no source files
    Given docs is a directory holding no source files
    When I run "itos-cc dry docs"
    Then stderr says "itos-cc: no source files to check"
    And the exit code is 0

  # slice-6, issue #16 and decision 45: itos-cc.yaml's exclude leaves the
  # sources it names out of dry, the whole project a change is checked
  # against included, so a fake that copies the code it stands in for is
  # never reported as its duplicate.
  @slice-6 @ID-DRY-18
  Scenario: Sources that itos-cc.yaml excludes are not compared
    Given itos-cc.yaml excludes "**/porttest/**"
    And src/a.go and src/port/porttest/fake.go hold the same function with its names changed
    When I run "itos-cc dry"
    Then no pair is reported
    And "itos-cc dry src" reports no pair

  # slice-89: dry reads the project's .feature files (those itos-cc.yaml's
  # exclude leaves in) beside the sources, and reports their step text, as
  # advice: dry exits 0, findings or not. A project with no feature file
  # prints what it did before.
  #
  # Near-duplicate step texts: distinct step texts, once quoted values,
  # numbers and <names> are written <_>, whose words (lower case, without
  # the, a, is and their kind, a plural's s dropped) score a Jaccard
  # similarity of at least --threshold. A finding lists the texts and every
  # use, file:line, so an agent can merge them into one step. The same text
  # used again in other scenarios is normal and is no finding. After
  # unclebob/Acceptance-Pipeline-Specification's ir-dry-checker (accaa33).
  #
  # A repeated step sequence: at least 3 consecutive steps, written alike
  # after the same normalisation, in two or more scenarios, reported as a
  # candidate for a Background or one higher-level step, each place by file
  # and the lines of its first and last step. A run inside a longer
  # repeated run is not reported again.
  #
  # The output is additive: SIMILAR STEPS and REPEATED STEPS entries after
  # the duplicate functions, and a "steps" key of --json (and of
  # .metrics/dry.json) with "similar" and "sequences", present once the
  # project has a feature file. --changed and --at apply to feature files as
  # they do to sources.
  @slice-89 @ID-DRY-20
  Scenario: Near-duplicate step texts are reported with their uses
    Given basket.feature and checkout.feature hold near-duplicate step texts
    When I run "itos-cc dry"
    Then stdout shows:
      """
      SIMILAR STEPS score=1.00
        the customer adds a product to the basket
          checkout.feature:3
        the customer adds the product to the basket
          basket.feature:3
          basket.feature:5
      """
    And the exit code is 0

  @slice-89 @ID-DRY-21
  Scenario: The same step text used again is not reported
    Given basket.feature repeats one step text in two scenarios
    When I run "itos-cc dry --json"
    Then the "steps" object holds the empty lists "similar" and "sequences"

  @slice-89 @ID-DRY-22
  Scenario: A repeated sequence of three steps is a candidate for a Background
    Given cart.feature repeats a 3-step sequence in two scenarios
    When I run "itos-cc dry"
    Then stdout shows:
      """
      REPEATED STEPS 3 steps in 2 scenarios, a candidate for a Background or one step
        I log in as <_>
        I open the cart
        I add <_> apples
          cart.feature:3-5
          cart.feature:8-10
        every scenario of one feature file starts with these steps: a Background candidate
      """

  @slice-89 @ID-DRY-23
  Scenario: A project with no feature files is unchanged
    Given two functions that score 0.95 in TypeScript
    When I run "itos-cc dry"
    Then stdout shows:
      """
      DUPLICATE score=0.95 typescript
        src/a.ts:3-12  a#total
        src/b.ts:7-16  b#sum
      """
    And .metrics/dry.json has no "steps" key

  @slice-89 @ID-DRY-24
  Scenario: The steps key of --json
    Given basket.feature and checkout.feature hold near-duplicate step texts
    And cart.feature repeats a 3-step sequence in two scenarios
    When I run "itos-cc dry --json"
    Then stdout is one object with "schema": 1, "ok", "threshold", "candidates", "groups", and "steps"
    And "steps" lists each similar group with min_score, max_score, and texts with their uses by file, line, and text
    And "steps" lists each repeated sequence with its steps and its places by file, scenario, start_line, and end_line

  # slice-91, the person's rule (2026-12-03), after slice-89's step findings.
  # A repeated run is reported unless a run one step longer, to its left or
  # right, repeats as often: so a 3-step run in three scenarios, two of which
  # go on to a 4th step, is reported beside the 4-step run, and a run found
  # only inside a longer repeated run is not. Each finding says whether every
  # scenario of one feature file starts with it ("background" in --json, a
  # note in the text), and a feature file that does not parse is the advisory
  # problem dry.feature.unparsed: dry still exits 0.
  @slice-91 @ID-DRY-25
  Scenario: A run that repeats beyond its longer extension is reported beside it
    Given shop.feature repeats a 3-step run in three scenarios, two of which go on to a 4th step
    When I run "itos-cc dry"
    Then stdout shows:
      """
      REPEATED STEPS 4 steps in 2 scenarios, a candidate for a Background or one step
        I open the shop
        I pick a shirt
        I add it to the bag
        I see the bag total
          shop.feature:3-6
          shop.feature:8-11
      REPEATED STEPS 3 steps in 3 scenarios, a candidate for a Background or one step
        I open the shop
        I pick a shirt
        I add it to the bag
          shop.feature:3-5
          shop.feature:8-10
          shop.feature:13-15
        every scenario of one feature file starts with these steps: a Background candidate
      """

  @slice-91 @ID-DRY-26
  Scenario: A run found only inside a longer repeated run stays quiet
    Given shop.feature repeats a 4-step run in two of three scenarios
    When I run "itos-cc dry"
    Then stdout shows:
      """
      REPEATED STEPS 4 steps in 2 scenarios, a candidate for a Background or one step
        I open the shop
        I pick a shirt
        I add it to the bag
        I see the bag total
          shop.feature:3-6
          shop.feature:8-11
      """

  @slice-91 @ID-DRY-27
  Scenario: A run every scenario of a feature file starts with is a Background candidate
    Given shop.feature repeats a 3-step run in three scenarios, two of which go on to a 4th step
    When I run "itos-cc dry --json"
    Then the "background" of the sequence of 3 steps is true
    And the "background" of the sequence of 4 steps is false

  @slice-91 @ID-DRY-28
  Scenario: A feature file that does not parse is reported and dry still exits 0
    Given broken.feature is not a Gherkin file
    When I run "itos-cc dry --json"
    Then the exit code is 0
    And the problems hold one "dry.feature.unparsed" for "broken.feature" with the parser's message

  # slice-116: renamed Blood functions are one function, above the default
  # minimum of 4 lines and 20 normalized nodes. Called names still matter.
  @slice-116 @ID-BLOOD-04 @wip
  Scenario: Renamed Blood functions clear the minimum and score 1
    Given the file "a.blood" holds the Blood function:
      """
      namespace a

      fn total(xs: Vec<u64>) -> u64 {
          let sum: u64 = 0u64
          for x in xs {
              if x > 1u64 && x < 9u64 { sum += weigh(x) }
          }
          sum
      }
      """
    And the file "b.blood" holds the Blood function:
      """
      namespace b

      fn count(ys: Vec<u64>) -> u64 {
          let acc: u64 = 5u64
          for y in ys {
              if y > 3u64 && y < 7u64 { acc += weigh(y) }
          }
          acc
      }
      """
    When I run "itos-cc dry"
    Then exactly one pair is reported: a.blood#total and b.blood#count
    And the pair scores 1.00

  @slice-116 @ID-BLOOD-05 @wip
  Scenario Outline: A Blood function's called functions and operators do matter
    Given the Blood function "fn f(xs: Vec<u64>) -> u64 { let ys = filter(xs, odd); return fold(ys, inc); }"
    And a copy of it with <change>
    When the two functions are compared directly
    Then their similarity is above 0 and below 1

    Examples:
      | change                          |
      | reject called instead of filter |
      | " - 1" subtracted from the return value |
