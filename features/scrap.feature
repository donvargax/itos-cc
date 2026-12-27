Feature: Test-code structure
  "Which test files should an agent leave alone, table-drive, refactor, or
  split?" scrap finds the examples (test cases) in each test file, scores
  each one, clusters examples that repeat each other, and gives the file one
  action for an assistant to follow.

  Rule: Finding examples

    @ID-SCRAP-01
    Scenario Outline: Test frameworks
      Given a <language> test file using <framework>
      When I run "itos-cc scrap"
      Then each test case is an example, grouped by its enclosing <group>

      Examples:
        | language   | framework             | group                         |
        | TypeScript | Vitest, Jest, Mocha   | describe, context, or suite block |
        | Python     | pytest and unittest   | test class                        |
        | Go         | testing               | parent test, for t.Run subtests   |
        | Kotlin     | JUnit and kotest      | test class, or kotest describe, context, feature, or given block |

      # slice-33, dart-support: a test or testWidgets call is an example,
      # named under its group titles; flutter_test and package:test alike.
      @slice-33
      Examples:
        | language   | framework                  | group       |
        | Dart       | flutter_test, package:test | group block |

    @ID-SCRAP-02
    Scenario: Go subtests and table loops
      Given a Go test that loops over a table of cases and asserts in the loop body
      When it is measured
      Then it is marked as a table
      And the loop does not count as logic

    @ID-SCRAP-03
    Scenario: Shared setup is counted separately
      Given a test file with beforeEach, fixtures, setUp, or @BeforeEach
      When it is measured
      Then those lines count as setup, not as any example's size

    @ID-SCRAP-04
    Scenario: A Kotlin test class with several annotations
      Given the Kotlin test file "ApiTest.kt" with a class annotated @SpringBootTest and @AutoConfigureMockMvc
      And a @Test method "lists" with one assertEquals
      When it is measured
      Then "ApiTest/lists" is an example with 1 assertion

  Rule: Measuring examples

    # slice-33: a Flutter widget test. Examples are named under their group,
    # joined by /; setUp's lines are setup; each when(...) stubbing is a mock
    # it sets up, as stubbing a mock is what other languages count; expect
    # and verify assert; a closure inside an example is part of it.
    @slice-33 @ID-SCRAP-31
    Scenario: A Flutter widget test file
      Given the Dart test file "test/counter_test.dart":
        """
        import 'package:flutter/material.dart';
        import 'package:flutter_test/flutter_test.dart';
        import 'package:mocktail/mocktail.dart';
        import 'package:demo/counter.dart';

        class MockRepo extends Mock implements Repo {}

        void main() {
          late MockRepo repo;

          setUp(() {
            repo = MockRepo();
          });

          group('Counter', () {
            testWidgets('starts at zero', (tester) async {
              await tester.pumpWidget(const MaterialApp(home: Counter()));
              expect(find.text('0'), findsOneWidget);
            });

            testWidgets('saves after a tap', (tester) async {
              when(() => repo.save(any())).thenAnswer((_) async {});
              await tester.pumpWidget(MaterialApp(home: Counter(repo: repo)));
              await tester.tap(find.byIcon(Icons.add));
              await tester.pump();
              expect(find.text('1'), findsOneWidget);
              verify(() => repo.save(1)).called(1);
            });
          });

          test('the limit is ten', () {
            if (Counter.limit > 0) {
              expect(Counter.limit, 10);
            }
          });
        }
        """
      When it is measured
      Then the examples are:
        | example                   | assertions | decisions | mocks | table |
        | Counter/starts at zero    | 1          | 0         | 0     | no    |
        | Counter/saves after a tap | 2          | 0         | 1     | no    |
        | the limit is ten          | 1          | 1         | 0     | no    |
      And setUp's lines count as setup, not as any example's size

    @ID-SCRAP-05
    Scenario: Assertion helpers count as assertions
      Given the Go test file "x_test.go":
        """
        package x

        func assertParsed(t *testing.T, in string, want int) {
        	t.Helper()
        	if got := Parse(in); got != want {
        		t.Errorf("Parse(%q) = %d", in, want)
        	}
        }

        func TestParse(t *testing.T) {
        	assertParsed(t, "1", 1)
        }

        func TestCases(t *testing.T) {
        	for in, want := range map[string]int{"1": 1, "2": 2} {
        		if got := Parse(in); got != want || got < 0 {
        			t.Errorf("Parse(%q) = %d", in, got)
        		}
        	}
        }

        func TestCheckout(t *testing.T) {
        	checkout(cart)
        }
        """
      When it is measured
      Then the examples are:
        | example      | assertions | decisions | mocks | table |
        | TestParse    | 1          | 0         | 0     | no    |
        | TestCases    | 1          | 0         | 0     | yes   |
        | TestCheckout | 0          | 0         | 0     | no    |
      # assertParsed asserts, so calling it is an assertion; checkout is not a helper

    @ID-SCRAP-06
    Scenario: A setup helper that fails on its own errors is not an assertion
      Given a Go helper "write" whose only failure is if err := os.WriteFile(…); err != nil { t.Fatal(err) }
      And an example that calls write twice and an asserting helper once
      When it is measured
      Then it has 1 assertion
      # the guard checks the setup worked, not the behavior under test

    @ID-SCRAP-07
    Scenario Outline: Assertions each language recognizes
      Given a <language> example containing <code>
      Then it counts as an assertion

      Examples:
        | language   | code                                   |
        | TypeScript | expect(x).toBe(1)                      |
        | TypeScript | assert.equal(x, 1)                     |
        | Python     | assert x == 1                          |
        | Python     | with pytest.raises(ValueError):        |
        | Go         | t.Errorf("got %d", x)                  |
        | Go         | require.NoError(t, err)                |
        | Kotlin     | x shouldBe 1                           |
        | Kotlin     | coVerify { repo.save(any()) }          |

      @slice-33
      Examples:
        | language   | code                                   |
        | Dart       | expect(x, 1)                           |
        | Dart       | expectLater(stream, emits(1))          |
        | Dart       | verify(() => repo.save(1)).called(1)   |
        | Dart       | verifyNever(repo.clear)                |

    @ID-SCRAP-08
    Scenario Outline: Helper names that read as assertions
      Given a test calls a helper named "<name>" defined outside the file
      Then the call <counts> as an assertion

      Examples:
        | name        | counts       |
        | assertValid | counts       |
        | expect_ok   | counts       |
        | checkLimits | counts       |
        | verify      | counts       |
        | mustParse   | counts       |
        | checkout    | does not count |

    @ID-SCRAP-09
    Scenario: Fixture text is not test size
      Given a pytest example whose body is a 40-line triple-quoted string and one assertion
      When it is measured
      Then it spans 44 raw lines but only 3 code lines

    @ID-SCRAP-10
    Scenario Outline: A case table is not test size
      Given a test whose 44 cases are <table>
      When it is measured
      Then it is a table of a few code lines, not a large example
      And scrap does not ask to split it

      Examples:
        | table                                                                  |
        | a Go []struct literal it ranges over, inline or named, with or without t.Run |
        | a Python list it loops over, or a parametrize decorator                |
        | a TypeScript array it loops over with for…of, or it.each's argument    |
        | a Kotlin listOf it loops over, or a @CsvSource                         |

      # slice-33: Dart has no built-in parametrize; a loop over cases that
      # calls test for each is its table.
      @slice-33
      Examples:
        | table                                                                  |
        | a Dart list it loops over with for…in, calling test for each case      |

    # smoke: an example scored from its lines, branches, mocks and assertions, the measure every action rests on
    @ID-SCRAP-11 @smoke
    Scenario Outline: Scoring an example
      Given an example with <lines> code lines, <decisions> branches or loops, <mocks> mocks, and <assertions> assertions
      When it is scored
      Then its score is <score>

      Examples:
        | lines | decisions | mocks | assertions | score |
        | 8     | 0         | 0     | 2          | 1     |
        | 8     | 0         | 0     | 0          | 7     |
        | 35    | 2         | 4     | 1          | 13    |
      # 1, plus (lines − 15) / 5, plus 2.5 per decision, plus 1.5 per mock beyond 2,
      # plus 6 with no assertions, plus (assertions − 10) / 2

    @ID-SCRAP-12
    Scenario Outline: Smells
      Given an example with <measure>
      Then it has the smell "<smell>"

      Examples:
        | measure                  | smell           |
        | no assertions            | no-assertions   |
        | more than 30 code lines  | large           |
        | a branch or loop         | logic           |
        | 3 or more mocks          | mock-heavy      |
        | more than 10 assertions  | assertion-heavy |

  Rule: Choosing an action for the file

    @ID-SCRAP-13
    Scenario: A clean file is left alone
      Given the Python test file "test_ok.py":
        """
        def test_adds():
            assert add(1, 2) == 3

        def test_parses():
            assert parse('x') == {'x': None}
        """
      When I run "itos-cc scrap test_ok.py"
      Then its action is LEAVE_ALONE
      And its pressure is 0
      And it has no recommendations

    @ID-SCRAP-14
    Scenario: A coverage matrix should become a table
      Given the TypeScript test file "parse.test.ts":
        """
        import { it, expect } from "vitest";

        it("parses one", () => { expect(parse("1")).toBe(1); });
        it("parses two", () => { expect(parse("2")).toBe(2); });
        it("parses ten", () => { expect(parse("10")).toBe(10); });
        it("parses neg", () => { expect(parse("-4")).toBe(-4); });
        """
      When I run "itos-cc scrap parse.test.ts"
      Then its action is AUTO_TABLE_DRIVE
      And it has one "table" cluster of 4 examples
      And the first recommendation says to fold them into "it.each / test.each"

    @ID-SCRAP-15
    Scenario Outline: The table idiom matches the language
      Given a <language> test file whose small examples differ only in their data
      Then the recommendation names <idiom>

      Examples:
        | language   | idiom                            |
        | TypeScript | it.each / test.each              |
        | Python     | @pytest.mark.parametrize         |
        | Go         | a table of cases run with t.Run  |
        | Kotlin     | @ParameterizedTest               |

      @slice-33
      Examples:
        | language   | idiom                                  |
        | Dart       | a for loop over cases calling test     |

    @ID-SCRAP-16
    Scenario: An example that asserts nothing asks for refactoring
      Given the Python test file "test_x.py":
        """
        def test_runs():
            run()
        """
      When I run "itos-cc scrap test_x.py"
      Then its action is AUTO_REFACTOR
      And its first recommendation is HIGH confidence: add an assertion

    @ID-SCRAP-17
    Scenario: Repeated scaffolding asks for a helper
      Given several large examples whose bodies are at least 85% alike
      When I run "itos-cc scrap"
      Then the file's action is AUTO_REFACTOR
      And a MEDIUM recommendation says to extract a helper or fixture

    @ID-SCRAP-18
    Scenario: A mock-heavy file needs review first
      Given a test file with 4 examples, 3 of which set up 3 or more mocks
      When I run "itos-cc scrap"
      Then its action is REVIEW_FIRST

    @ID-SCRAP-19
    Scenario: A large, troubled file should be split first
      Given a test file with 25 examples
      And 5 examples scoring 6 or more, spread across 3 groups
      When I run "itos-cc scrap"
      Then its action is MANUAL_SPLIT
      And a recommendation says to split the file by responsibility, then rerun scrap on each part

    @ID-SCRAP-20
    Scenario: Recommendations are ranked and capped
      Given a test file with many problems
      When I run "itos-cc scrap"
      Then HIGH recommendations come before MEDIUM ones, and MEDIUM before LOW
      And at most 10 recommendations are listed
      And each names the example and its line range

  Rule: Output and progress over time

    @ID-SCRAP-21
    Scenario: Text output
      When I run "itos-cc scrap"
      Then each file is printed as "file  ACTION  pressure=…  examples=…  avg=…  max=…"
      And files are listed from the highest pressure down
      And recommendations follow, indented, with their confidence

    @ID-SCRAP-22
    Scenario: Files to leave alone stay quiet
      Given a file whose action is LEAVE_ALONE but has a LOW hint
      When I run "itos-cc scrap"
      Then the hint is not printed
      But it is printed with --verbose

    @ID-SCRAP-23
    Scenario: Verbose output
      When I run "itos-cc scrap --verbose"
      Then every example is printed with its score, lines, assertions, decisions, mocks, and smells

    @ID-SCRAP-24
    Scenario: JSON output
      When I run "itos-cc scrap --json"
      Then stdout is one object with "schema": 1, "ok", and "files"
      And each file's report has action, pressure, examples, recommendations, clusters, and details

    @ID-SCRAP-25
    Scenario Outline: Comparing with the previous run
      Given .metrics/scrap.json recorded a pressure of <before> for a file
      When I run "itos-cc scrap" and its pressure is now <after>
      Then its verdict is <verdict>

      Examples:
        | before | after | verdict   |
        | 10     | 3     | improved  |
        | 3.2    | 3     | unchanged |
        | 3      | 4     | worse     |

    @ID-SCRAP-26
    Scenario: A refactor that made things worse is called out
      Given a file's pressure rose since the previous run
      When I run "itos-cc scrap"
      Then its line ends with "worse from" and the previous pressure
      And a warning says to check new helpers and duplication before keeping the change

    @ID-SCRAP-27
    Scenario: Snapshots keep files that were not part of this run
      Given .metrics/scrap.json holds reports for a.test.ts and b.test.ts
      When I run "itos-cc scrap a.test.ts"
      Then .metrics/scrap.json still holds b.test.ts's report

    @ID-SCRAP-28
    Scenario: An unreadable previous snapshot is ignored
      Given .metrics/scrap.json is not valid JSON
      When I run "itos-cc scrap"
      Then stderr says it is ignoring the unreadable snapshot
      And the run completes

    @bug-3 @ID-SCRAP-30
    Scenario Outline: A previous snapshot holding a value of the wrong kind is ignored, naming its key
      Given .metrics/scrap.json holds <snapshot>
      When I run "itos-cc scrap"
      Then stderr says it is ignoring the snapshot because <reason>
      And the run completes

      Examples:
        | snapshot                 | reason                                         |
        | {"files": [{"file": 7}]} | files[0].file should be a string, not a number |
        | {"files": "none"}        | files should be an array, not a string         |

    @ID-SCRAP-29
    Scenario: Nothing to measure
      Given the selection holds no test files
      When I run "itos-cc scrap"
      Then stderr says "itos-cc: no test files to measure"
      And the exit code is 0

  # slice-116: a test or prop block of a Blood test file is an example, named
  # by its text; functions are helpers, never examples. assert asserts, and
  # so does calling a helper that asserts or one named like an assertion. A
  # helper whose only assert is in a let ... else is setup, as Go's error
  # guard is. A prop block and a loop over cases that asserts are tables.
  Rule: Blood

    @slice-116 @ID-BLOOD-06 @wip
    Scenario: A Blood test file
      Given the Blood test file "shop_tests.blood":
        """
        namespace shop.tests

        priv fn check_total(n: u64) {
            assert n > 0u64
        }

        priv fn parse_ok(s: str) -> u64 {
            let .Ok(v) = try u64.parse(s) else {
                assert false
                return 0u64
            }
            v
        }

        test "adds one" {
            assert parse_ok("1") == 1u64
            assert parse_ok("2") != 1u64
        }

        test "uses a helper" {
            check_total(parse_ok("5"))
        }

        test "branches" {
            if parse_ok("1") > 0u64 {
                assert parse_ok("1") == 1u64
            }
        }

        test "a table of cases" {
            for c in [1u64, 2u64, 3u64] {
                assert c > 0u64
            }
        }

        prop "holds for any" (n: u64) {
            assert n >= 0u64
        }
        """
      When it is measured
      Then the examples are:
        | example          | assertions | decisions | mocks | table |
        | adds one         | 2          | 0         | 0     | no    |
        | uses a helper    | 1          | 0         | 0     | no    |
        | branches         | 1          | 1         | 0     | no    |
        | a table of cases | 1          | 0         | 0     | yes   |
        | holds for any    | 1          | 0         | 0     | yes   |
