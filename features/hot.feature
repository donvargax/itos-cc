Feature: Hot: the files the most changes touch, and how often changes overlap
  itos-cc hot reads the first-parent line of the local branch main, of HEAD
  where there is no main, and reports which files the most changes touch,
  which change together, and how often two changes would touch a same file,
  so a project can cool its hot files before working on several things at
  once. A change is a merge of that line, or each commit of it where the line
  holds no merge at all, and its paths are what it changed against its first
  parent. It measures the changes of the last 14 days by committer time,
  holds nothing to any rule and writes .metrics/hot.json. The working tree is
  never read. Issue #131.

  # Flags of a file, from its path alone, never from its contents, so a file
  # that is gone is flagged as it was:
  #   test       a test file as its language names one (_test.go, .test.ts),
  #              a .feature file, or a file under test/, tests/, __tests__/
  #              or testdata/
  #   generated  a file under generated/ or .metrics/, a name ending in
  #              .pb.go, _pb2.py, _gen.go, .gen.go, .gen.ts, .g.dart,
  #              .freezed.dart, .min.js or .min.css, or a tool's lock file
  #              (go.sum, package-lock.json, pnpm-lock.yaml, yarn.lock,
  #              Cargo.lock, poetry.lock, pubspec.lock)
  #   vendored   a file under vendor/, node_modules/ or third_party/

  # The example: changes {a,b}, {a,b,c}, {c} and {a} share a path in 4 of
  # their 6 pairs and in 2 of their 3 adjacent pairs; without a and b, in 1
  # of 6 and 1 of 3. A pair that shares three paths counts once, and ties are
  # lexical, each pair's files in lexical order.
  # smoke: the report of a linear history, its ranking and overlap
  @ID-HOT-01 @slice-110 @smoke
  Scenario: Ranking files and pairs, and overlap with and without chosen files
    Given a hot repository on branch "main"
    And hot commits, in order:
      | changes              |
      | a.go, b.go           |
      | a.go, b.go, c.go     |
      | c.go                 |
      | a.go                 |
    When I run "itos-cc hot --without b.go --without a.go"
    Then it exits with code 0
    And its standard output is the hot report:
      """
      sample: 4 commits on main, last 14d
      files (changes, share of changes):
        3   75.0%  a.go
        2   50.0%  b.go
        2   50.0%  c.go
      pairs (changes):
        2  a.go + b.go
        1  a.go + c.go
        1  b.go + c.go
      overlap: all pairs 4/6 (66.7%), adjacent 2/3 (66.7%)
      without a.go, b.go: all pairs 1/6 (16.7%), adjacent 1/3 (33.3%)
      """
    And the hot report in .metrics/hot.json is:
      """
      {"revision":"main","sample":"commits","since":"14d","changes":4,
       "files":[
        {"path":"a.go","changes":3,"share":0.75,"test":false,"generated":false,"vendored":false},
        {"path":"b.go","changes":2,"share":0.5,"test":false,"generated":false,"vendored":false},
        {"path":"c.go","changes":2,"share":0.5,"test":false,"generated":false,"vendored":false}],
       "pairs":[
        {"files":["a.go","b.go"],"changes":2},
        {"files":["a.go","c.go"],"changes":1},
        {"files":["b.go","c.go"],"changes":1}],
       "overlap":{"all":{"overlapping":4,"of":6,"share":0.6666666666666666},"adjacent":{"overlapping":2,"of":3,"share":0.6666666666666666}},
       "without":["a.go","b.go"],
       "overlap_without":{"all":{"overlapping":1,"of":6,"share":0.16666666666666666},"adjacent":{"overlapping":1,"of":3,"share":0.3333333333333333}}}
      """

  @ID-HOT-02 @slice-110
  Scenario: --json prints what .metrics/hot.json holds
    Given a hot repository on branch "main"
    And hot commits, in order:
      | changes    |
      | a.go, b.go |
      | b.go       |
    When I run "itos-cc hot --json"
    Then it exits with code 0
    And the hot report in --json and .metrics/hot.json is:
      """
      {"revision":"main","sample":"commits","since":"14d","changes":2,
       "files":[
        {"path":"b.go","changes":2,"share":1,"test":false,"generated":false,"vendored":false},
        {"path":"a.go","changes":1,"share":0.5,"test":false,"generated":false,"vendored":false}],
       "pairs":[{"files":["a.go","b.go"],"changes":1}],
       "overlap":{"all":{"overlapping":1,"of":1,"share":1},"adjacent":{"overlapping":1,"of":1,"share":1}},
       "without":[],
       "overlap_without":{"all":{"overlapping":1,"of":1,"share":1},"adjacent":{"overlapping":1,"of":1,"share":1}}}
      """

  # binary-only: the in-process driver's fixture repository makes no merge.
  # Each merge is one change, against its first parent, so the commits of a
  # merged branch and the commits made on main itself are no change of their
  # own. HEAD being elsewhere changes nothing: main is read.
  @ID-HOT-03 @slice-110 @binary-only
  Scenario: The merges of main's first-parent line are the changes where it has merges
    Given a hot repository on branch "main"
    And hot commits, in order:
      | changes |
      | base.go |
    And a hot branch "one" merged into "main" with the commits:
      | changes |
      | a.go    |
      | b.go    |
    And hot commits, in order:
      | changes |
      | z.go    |
    And a hot branch "two" merged into "main" with the commits:
      | changes    |
      | a.go, c.go |
    And the hot repository is on a new branch "elsewhere"
    And hot commits, in order:
      | changes  |
      | other.go |
    When I run "itos-cc hot --json"
    Then it exits with code 0
    And the hot report in --json and .metrics/hot.json is:
      """
      {"revision":"main","sample":"merges","since":"14d","changes":2,
       "files":[
        {"path":"a.go","changes":2,"share":1,"test":false,"generated":false,"vendored":false},
        {"path":"b.go","changes":1,"share":0.5,"test":false,"generated":false,"vendored":false},
        {"path":"c.go","changes":1,"share":0.5,"test":false,"generated":false,"vendored":false}],
       "pairs":[{"files":["a.go","b.go"],"changes":1},{"files":["a.go","c.go"],"changes":1}],
       "overlap":{"all":{"overlapping":1,"of":1,"share":1},"adjacent":{"overlapping":1,"of":1,"share":1}},
       "without":[],
       "overlap_without":{"all":{"overlapping":1,"of":1,"share":1},"adjacent":{"overlapping":1,"of":1,"share":1}}}
      """

  @ID-HOT-04 @slice-110
  Scenario: With no main, HEAD's first-parent line is read
    Given a hot repository on branch "trunk"
    And hot commits, in order:
      | changes |
      | a.go    |
    When I run "itos-cc hot"
    Then it exits with code 0
    And its standard output is the hot report:
      """
      sample: 1 commit on HEAD, last 14d
      files (changes, share of changes):
        1  100.0%  a.go
      pairs (changes): none
      overlap: all pairs 0/0 (0.0%), adjacent 0/0 (0.0%)
      """

  # The first commit adds its files, a rename touches both of its paths, a
  # deletion the one it removes, an empty commit counts with no path, and a
  # change not committed is not read. Paths are from the repository's root
  # wherever itos-cc runs, and .metrics/hot.json is written there.
  @ID-HOT-05 @slice-110
  Scenario: Additions, deletions, renames and empty commits, from the repository's root
    Given a hot repository on branch "main"
    And hot commits, in order:
      | changes                              |
      | gone.go, keep.go, old.go, sub/in.go  |
      | old.go > new.go                      |
      | -gone.go                             |
      |                                      |
    And the hot working tree changes "dirty.go" without committing
    And hot runs in the folder "sub"
    When I run "itos-cc hot --json"
    Then it exits with code 0
    And the hot report in --json and .metrics/hot.json is:
      """
      {"revision":"main","sample":"commits","since":"14d","changes":4,
       "files":[
        {"path":"gone.go","changes":2,"share":0.5,"test":false,"generated":false,"vendored":false},
        {"path":"old.go","changes":2,"share":0.5,"test":false,"generated":false,"vendored":false},
        {"path":"keep.go","changes":1,"share":0.25,"test":false,"generated":false,"vendored":false},
        {"path":"new.go","changes":1,"share":0.25,"test":false,"generated":false,"vendored":false},
        {"path":"sub/in.go","changes":1,"share":0.25,"test":false,"generated":false,"vendored":false}],
       "pairs":[
        {"files":["gone.go","keep.go"],"changes":1},
        {"files":["gone.go","old.go"],"changes":1},
        {"files":["gone.go","sub/in.go"],"changes":1},
        {"files":["keep.go","old.go"],"changes":1},
        {"files":["keep.go","sub/in.go"],"changes":1},
        {"files":["new.go","old.go"],"changes":1},
        {"files":["old.go","sub/in.go"],"changes":1}],
       "overlap":{"all":{"overlapping":2,"of":6,"share":0.3333333333333333},"adjacent":{"overlapping":1,"of":3,"share":0.3333333333333333}},
       "without":[],
       "overlap_without":{"all":{"overlapping":2,"of":6,"share":0.3333333333333333},"adjacent":{"overlapping":1,"of":3,"share":0.3333333333333333}}}
      """

  @ID-HOT-06 @slice-110
  Scenario: A file is flagged as a test, generated or vendored file by its path
    Given a hot repository on branch "main"
    And hot commits, in order:
      | changes                   |
      | src/a_test.go             |
      | web/__tests__/b.ts        |
      | tests/c.py                |
      | features/d.feature        |
      | api/e.pb.go               |
      | .metrics/dry.json         |
      | go.sum                    |
      | vendor/m/f.go             |
      | third_party/g.c           |
      | plain/attested.go         |
    When I run "itos-cc hot --json"
    Then it exits with code 0
    And the hot files in --json are flagged:
      | path               | test  | generated | vendored |
      | .metrics/dry.json  | false | true      | false    |
      | api/e.pb.go        | false | true      | false    |
      | features/d.feature | true  | false     | false    |
      | go.sum             | false | true      | false    |
      | plain/attested.go  | false | false     | false    |
      | src/a_test.go      | true  | false     | false    |
      | tests/c.py         | true  | false     | false    |
      | third_party/g.c    | false | false     | true     |
      | vendor/m/f.go      | false | false     | true     |
      | web/__tests__/b.ts | true  | false     | false    |

  # A repository with no commit has no main either, so HEAD is named.
  @ID-HOT-07 @slice-110
  Scenario: No change at all
    Given a hot repository on branch "main"
    When I run "itos-cc hot"
    Then it exits with code 0
    And its standard output is the hot report:
      """
      sample: 0 commits on HEAD, last 14d
      files (changes, share of changes): none
      pairs (changes): none
      overlap: all pairs 0/0 (0.0%), adjacent 0/0 (0.0%)
      """

  # binary-only: the in-process driver's fixture repository keeps no dates.
  @ID-HOT-08 @slice-110 @binary-only
  Scenario: The window is by committer time, 14 days unless --since says
    Given a hot repository on branch "main"
    And hot commits, dated days ago:
      | days | changes |
      | 40   | a.go    |
      | 20   | b.go    |
      | 1    | c.go    |
    When I run "itos-cc hot"
    Then it exits with code 0
    And its standard output says "sample: 1 commit on main, last 14d"
    And its standard output says "1  100.0%  c.go"
    When I run "itos-cc hot --since 30d"
    Then it exits with code 0
    And its standard output says "sample: 2 commits on main, last 30d"
    And its standard output does not say "a.go"

  @ID-HOT-09 @slice-110
  Scenario: Outside a git repository
    When I run "itos-cc hot --json"
    Then it exits with code 82
    And the problem is "hot.no-git"

  @ID-HOT-10 @slice-110
  Scenario Outline: --since takes a number of days
    When I run "itos-cc hot --since <since> --json"
    Then it exits with code 80
    And the problem is "flags.value-invalid", with flag "--since"

    Examples:
      | since |
      | 0d    |
      | 2w    |
      | soon  |

  # Historical overlap declares no rule, so there is nothing to fail on and
  # no switch to report without failing.
  @ID-HOT-11 @slice-110
  Scenario: Hot only measures
    Given a hot repository on branch "main"
    And hot commits, in order:
      | changes |
      | a.go    |
      | a.go    |
    When I run "itos-cc hot"
    Then it exits with code 0
    And its standard output says "all pairs 1/1 (100.0%)"
    When I run "itos-cc hot --report-only --json"
    Then it exits with code 80
    And the problem is "flags.unknown", with flag "--report-only"

  @ID-HOT-12 @slice-110
  Scenario: The help says what hot takes and gives
    When I run "itos-cc help hot"
    Then it exits with code 0
    And its standard output says "--since"
    And its standard output says "--without"
    And its standard output says ".metrics/hot.json"
    And its standard output says "hot.no-git"
    When I run "itos-cc --help"
    Then its standard output says "the files the most changes touch"

  # slice-116: a Blood test file is flagged as test from its path alone, as
  # it was after it is removed.
  @slice-116 @ID-BLOOD-09 @wip
  Scenario: Blood test files are flagged as test
    Given a hot repository on branch "main"
    And hot commits, in order:
      | changes                                                     |
      | version.blood, semver_tests.blood, tests/x.blood, a_test.blood |
      | -semver_tests.blood                                         |
    When I run "itos-cc hot --json"
    Then the hot files in --json are flagged:
      | path               | test  | generated | vendored |
      | semver_tests.blood | true  | false     | false    |
      | a_test.blood       | true  | false     | false    |
      | tests/x.blood      | true  | false     | false    |
      | version.blood      | false | false     | false    |
