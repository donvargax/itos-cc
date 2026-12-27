# itos-cc

Code-quality measurements for TypeScript (and JavaScript), Python, Kotlin,
Dart (Flutter apps and packages), Go and, so far in part, Blood, in one
binary, with output meant for both people and coding agents.

> **Experimental.** This is a proof of concept. Its contract with scripts
> (exit codes, `--json`, and `.metrics/`) changes only in a major release;
> plain output may change in any release.

The aim is for coding agents to use it through
[itos](https://github.com/donvargax/itos), to find out where code is risky
before and after they change it. [IDEAS.md](IDEAS.md) lists what is planned
and what has not been verified.

| Command | Question it answers |
| --- | --- |
| `itos-cc crap` | Which functions are complex *and* under-tested? |
| `itos-cc dry` | Which functions are the same code with the names changed? |
| `itos-cc mutation run` | Would the tests notice if this code were wrong? |
| `itos-cc scrap` | Which test files should an agent leave alone, table-drive, refactor, or split? |
| `itos-cc units` | What functions and methods do the tools see? |
| `itos-cc graph` | The architecture graph as `.metrics/graph.json`, for any viewer to read: what depends on what, and where is it risky? |
| `itos-cc serve` | Live architecture graph for the viewer: what depends on what, and where is it risky? |

The ideas come from Robert C. Martin's
[crapper](https://github.com/unclebob/crapper),
[mutator](https://github.com/unclebob/mutator),
[dryer](https://github.com/unclebob/dryer), and
[scrap](https://github.com/unclebob/scrap). This is a separate
implementation in Go around one shared core, so every tool understands every
language the same way.

## Install

Download your platform's archive from the
[latest release](https://github.com/donvargax/itos-cc/releases/latest):
Linux (static) and macOS on amd64 and arm64, and Windows on amd64. Check it
against `checksums.txt` and put `itos-cc` on your `PATH`:

```bash
sha256sum --ignore-missing -c checksums.txt
tar -xzf itos-cc-<version>-linux-amd64.tar.gz itos-cc
itos-cc version
```

Beside `LICENSE`, each archive carries `THIRD_PARTY_NOTICES`: the license and notice texts of
every Go module the binary compiles in, of the toolchain parts it links and of the npm packages the
viewer's bundle carries, which `go run ./tools/bin/notices` writes (after `npm ci` in `viewer/`).
elkjs, the viewer's graph layout, is dual-licensed EPL-2.0 OR GPL-3.0-or-later; itos-cc takes it
under GPL-3.0-or-later, which GPLv3's section 13 lets combine with itos-cc's AGPL-3.0.

Or build it with Go, which needs cgo and a C compiler (tree-sitter is C):

```bash
go install github.com/donvargax/itos-cc/cmd/itos-cc@latest
```

## Build

Parsing uses tree-sitter, which needs cgo and a C compiler:

```bash
go build -o itos-cc ./cmd/itos-cc
go test ./...                                     # scenarios in process alone
ITOS_CC_FEATURES_BINARY_DRIVER=1 go test ./...    # and through the built binary too
```

Locally the scenarios run in process against the fakes; the binary driver runs only with
`ITOS_CC_FEATURES_BINARY_DRIVER=1`, which CI and CD set (decision 52, see [CI](#ci)).

Releases are cut by CD (see [CI](#ci)): on a push to `main` whose tests pass on
Linux, macOS, and Windows in `.github/workflows/cd.yml`,
`.github/workflows/release.yml` computes the version from the commits since
the last `vX.Y.Z` tag and builds each platform on its own runner. To cross-compile Linux and Windows binaries locally instead, use
[zig](https://ziglang.org) as the C compiler:

```bash
CGO_ENABLED=1 GOOS=linux GOARCH=arm64 CC="zig cc -target aarch64-linux-musl" \
  go build -ldflags='-linkmode=external -extldflags=-static' -o itos-cc ./cmd/itos-cc
CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC="zig cc -target x86_64-windows-gnu" \
  go build -o itos-cc.exe ./cmd/itos-cc
```

macOS binaries need a macOS machine or CI runner: Go's macOS link step asks
for a system library zig does not ship.

## Use

Run anywhere in a project: `.metrics/` and `itos-cc.yaml` are at its root
(see [.metrics](#metrics)). Paths are files, directories, or fragments of a
path (`itos-cc crap billing`); `--changed` selects what git reports as added
or modified. Every command takes `-h` and `--json`.

Source files that are test support, such as a package of fakes several
packages' tests share, are left out of what is measured and mutated by
`exclude` in `itos-cc.yaml`: a list of globs, slash-separated and from the
project root, in [doublestar](https://github.com/bmatcuk/doublestar)'s
syntax (`**`, `*`, `?`, `[…]`, `{a,b}`).

```yaml
exclude: ["**/porttest/**", "features/**"]
```

`crap`, `dry` (the whole project a change is checked against included),
`units` and `mutation run`, `list`, `check`, `sample` and `run --count` leave
those sources out however they were chosen: a path, a fragment or
`--changed` naming one selects nothing, so a gate's command stays the same.
A test is never excluded, and `scrap` and the graph see every file. Each
says on stderr how many sources it left out. The snapshot of a source newly
excluded is an orphan, which the next `mutation run` removes; an exception
naming one is stale, as `excluded`, and `mutation except` refuses its sites
as `exception.excluded`. `mutation run --count` reads the `itos-cc.yaml`
`HEAD` commits. A glob that is no pattern, empty, absolute, holding `..` or
a backslash is `config.invalid`, exit 80, its `key` naming it
(`exclude[1]`). An itos-cc release older than this one ignores `exclude`.

`itos-cc.yaml` is plain data, as JSON could write it: an anchor, an alias
or a merge key (`&x`, `*x`, `<<`) anywhere in it is `config.invalid`, exit
80, for every command, its `key` naming the key whose value carries the
first anchor, or the merge key itself (`mutation.<<`). Write each value in
place. So is a tag other than `!` and JSON's (`!!str`, `!!int`, `!!float`,
`!!bool`, `!!null`, `!!seq`, `!!map`), such as `!foo` or `!!python/object`,
its `key` naming the key whose value carries it (`exclude[0]`); a list or a
mapping written as a key, its `key` naming the mapping holding it; and a
second document after `---`, naming the file alone (a `---` before the
first document is fine). Remove each such tag and any `---` after the first
document. Releases older than these read them.

A key `itos-cc.yaml` does not list is `config.invalid` too, at any depth,
so a misspelt key never passes for an option: its `key` is the path from
the top (`mutation.exceptions[0].line_txt`), and its fix asks "Did you mean
`line_text`?" naming each listed key at that place that starts with it or
is within two edits of it, as the command line's "Did you mean" does, or
else names the keys listed there (`version, exclude, mutation, tests, coverage, graph, checks` at the top
level). The keys are `version`, `exclude` and `mutation`, which holds
`exceptions`, `tests` and `copy`. Remove or rename each key it does not
list; releases older than this one ignore such a key.

`version`, a whole number, says which version of the format a file is
written in, so an older itos-cc can tell a newer file from a mistyped one.
There is one version, 1, and a file without the key reads as version 1, for
good: no file needs changing. A version newer than this itos-cc reads is
`config.invalid`, exit 80, its `key` `version`, its fix to upgrade itos-cc;
so is a value that is not a positive integer written without quotes (`"1"`,
`1.5`, `0`). Every key added from now on comes with a new version, and a file
of an earlier version reads as it was written; itos-cc never rewrites a file
to migrate it. `mutation except` starts a file it creates with `version: 1`
and leaves a file it finds without one as it is.

```yaml
version: 1
exclude: ["**/porttest/**"]
```

A key starting with `x-` is an extension key, as in Docker Compose and
OpenAPI: itos-cc accepts and ignores it at any level, so another tool or a
person can keep notes beside its settings, and `mutation except`, `--renew`
and `--prune` keep it byte for byte; an entry they rewrite keeps its own
`x-` keys after the keys itos-cc writes. Its value may be anything JSON can
express, with no anchor, alias, merge key or tag; `X-` and `x_` keys are
not extension keys and are refused.

```yaml
x-owner: platform-team
exclude: ["**/porttest/**"]
mutation:
  x-note: {reviewed: true}
```

A worker's copy of the project leaves out what git ignores (see Parallel
workers), so a file a test or a coverage run left in the project never
reaches it. A project whose tests read an ignored file, such as generated
sources or a TypeScript `dist/` they import, names it in `mutation.copy`:
globs in `exclude`'s syntax, from the project root, of paths a copy leaves
out, ignored by git, build output or an untracked checkout, which `mutation run` and `mutation
sample` copy into every worker's copy, a folder whole (`gen` and `gen/**`
alike), and put back before each run as any copied file. `.git`,
`.dart_tool` and the linked dependency folders are never copied. A glob
that is no pattern, empty, absolute, holding `..` or a backslash is
`config.invalid`, exit 80, its `key` naming it (`mutation.copy[0]`). A
release older than this one copied ignored files and ignores
`mutation.copy`.

```yaml
mutation:
  copy: [gen/**, dist/types/**]
```

Some Dart is left out without `exclude`, in every command, tests included.
A Flutter app's platform folders (`android`, `ios`, `macos`, `linux`,
`windows` and `web` beside a `pubspec.yaml` that depends on the flutter SDK)
are never walked into, and generated Dart is never taken from a folder that
is walked: build_runner's and protoc's files (`.g.dart`, `.freezed.dart`,
`.mocks.dart`, `.gr.dart`, `.config.dart`, `.pb.dart` and the other `.pb*`
files), the plugin registrant, a file whose leading comments say `GENERATED
CODE - DO NOT MODIFY BY HAND`, and what `flutter gen-l10n` writes. `build/`
and `coverage/` beside a `pubspec.yaml` are build output. No setting brings
platform folders or generated Dart back yet: how one would is an open
question (q-80).

[Blood](https://github.com/anomalyco/blood) (`.blood`) is read by `units`,
`dry`, `scrap`, the graph and `hot`, from its source alone, and by
`mutation`, which alone runs Blood. The grammar is [Anomaly's](https://github.com/anomalyco/tree-sitter-blood),
pinned, and reflects Blood v0.0.24; the language is pre-alpha and changes
daily. A test file is named `*_test.blood` or `*_tests.blood`, or lies under
`test/` or `tests/`; its `test` and `prop` blocks are units and `scrap`'s
examples, and a block in any other file is neither. What it does not do yet:

- `crap` has no Blood coverage to read, and ranks Blood by test reach instead
  ([below](#blood-test-reach)).
- `mutation` changes operators (`!` and unary `-` are deleted), booleans and
  0/1, suffixed or not. It needs `blood` on the PATH (tried with 0.0.19). Each
  mutant runs the tests Blood's static reach gives its definition
  (`blood test --list --all-reaching`), a method standing for its impl and a
  trait's method with a body for its trait; its baseline runs the same ones.
  A definition no test reaches is uncovered. When Blood cannot say, the run
  fails as `tests.reach-failed`: an unknown definition, a package that does
  not check, or no `blood`. That reach is not line coverage: no Blood line is
  counted covered. `--test-command` and `--all-tests` run as given. A change
  to any test of the package makes its results stale. Definitions in a
  `service` or `layer` block are untried.
- The graph follows names written out. A method called on a value,
  `v.area()`, makes no edge, as nothing here knows the value's type.
- The grammar reads the body of a function whose `requires` or `ensures`
  clause ends in a call as that call's block. The function is listed all the
  same. A file the grammar cannot parse is measured as far as it can be, with
  no warning.

Scripts rely on three things only, as with itos ([docs/CLI.md](docs/CLI.md)):
the exit code, the `--json` object less its `message` and `fix` keys, and the
files itos-cc writes: those under `.metrics/`, and `itos-cc.yaml`. Plain
output is for people.

| Code | Meaning |
| --- | --- |
| 0 | Success. |
| 1 | A check said no: a mutant survived, a function is over `--threshold`. |
| 75 | A temporary failure: the same command may pass when run again. |
| 80 | A usage or config error: a bad flag, path, or report, or an `itos-cc.yaml` that cannot be read. |
| 81 | An unknown command or subcommand. |
| 82 | A requirement not met: a tool, a report, a git repository. |
| 100 | An internal error itos-cc could not classify; please report it. |
| 130 | Interrupted: SIGINT (Ctrl-C) or SIGTERM stopped it. On Linux and macOS it then ends by that signal, so a shell reads 130, or 143 for SIGTERM, and stops a loop over it. |

A run with problems of several kinds exits with the first of 130, 80 and 81,
100, 82, 75 and 1 that it has. Every command, `serve` and `mutation run`
included, stops on SIGINT or SIGTERM, says once that it was interrupted, and
reports the rule `interrupted`; a second interrupt ends it at once, unless
the process groups it owns are being killed, which it waits for. A process
group whose cleanup does not finish is `mutation.cleanup-failed` or
`coverage.cleanup-failed`, exit 100. Before the semantic exit codes (decision 36), a
usage error and an unknown command were 2, a requirement not met 3 and an
internal error 70.

`--json` prints one object, `{"schema": 1, "ok": true|false, …}`, and for a
failure, usage errors included, `"problems": [{"rule", "exit", "message", "fix", …}]`
with a stable rule id and the problem's subject (file, line, function, …)
as keys. Each command's `--help` gives its keys, rules, and exit codes.

Every tool works on the same units: functions and methods, plus inline
Express-style route callbacks (`app.get("/users", (req, res) => …)` is the
unit `GET /users`), which are measured apart from the function that mounts
them.

```bash
itos-cc crap --top 20             # runs the tests with coverage first
itos-cc crap --use-existing-coverage
itos-cc dry --changed             # changed files against the whole project
itos-cc mutation run src/billing/invoice.ts
itos-cc scrap --verbose
```

### Declared checks

One rule holds for every command. What `itos-cc.yaml` declares is enforced:
a violation fails the command. What it does not declare is measured: the
findings are reported and the command exits 0. `--report-only` turns every
finding into a warning, declared ones included, and is the one switch that
does.

```yaml
version: 1
checks:
  crap_threshold: 30      # a function scoring above it fails crap
  smoke: true             # tests smoke check
  fuzz: true              # fuzz run
  mutation:
    survivors: true       # mutation run and check
    flaky: true           # mutation run and check
    freshness: true       # mutation check: missing and stale results
    uncovered: lines      # mutation run and check: functions or lines
    sample: true          # mutation sample
```

A key left out declares nothing, and `false` is the same. To adopt a check,
declare it and run the command with `--report-only` until it passes. An
itos-cc older than these keys refuses them as `config.invalid`, so upgrade
the binary before adding them.

A broken tool, an unreadable `itos-cc.yaml`, a failed build or test
preparation, an incomplete measurement, an interruption and a failed write
fail as before, declared or not, `--report-only` or not.

| Command | Declaration | With no declaration | `--report-only` | Fails whatever is declared |
| --- | --- | --- | --- | --- |
| `crap` | `checks.crap_threshold`, or `--threshold` for one run | scores reported, exit 0 | warns | coverage asked for that measured nothing, bad config |
| `tests smoke check` | `checks.smoke` | missing and `@wip` scenarios reported, exit 0 | warns | malformed invocation, unreadable features |
| `fuzz run` | `checks.fuzz` | failed targets reported, exit 0 | warns | a tool that will not run, findings that cannot be written |
| `mutation run` | `checks.mutation.survivors`, `flaky`, `uncovered` (or `--fail-uncovered`); `mutation.exceptions` for a stale entry | findings reported, exit 0 | warns | failed baseline or trial, missing coverage asked for, stopped run |
| `mutation check` | `checks.mutation.survivors`, `flaky`, `freshness`, `uncovered` (or `--fail-uncovered`); `mutation.exceptions` | findings reported, exit 0 | warns | missing or stale coverage evidence asked for, bad config |
| `mutation sample` | `checks.mutation.sample` | mismatches and flaky outcomes reported, exit 0 | warns | failed baseline, bad config |
| `coverage floors` | `coverage.floors` (or `--floor`) | figures reported, exit 0 | warns | coverage that cannot be measured |
| `coverage changed` | none | reports the changed lines | no switch | coverage that cannot be measured |
| `graph` | `graph.levels`, `graph.components`, `graph.baseline` | graph written, exit 0 | warns | unusable config or baseline |
| `hot` | none | ranks files, exit 0 | no switch | not a git repository, bad input |
| `dry` | none (`--threshold` filters by similarity) | duplicates reported, exit 0 | no switch | bad input |
| `scrap` | none | advice reported, exit 0 | no switch | bad input |
| `tests strategy` | none, warning only so far | every finding and a failed test run are reported, exit 0 | `--report-only`, which changes nothing | a bad invocation, unreadable project |
| `tests report` | none | reads a report, a failing one too, exit 0 | no switch | a report it cannot read |
| `tests plan`, `units`, `mutation list`, `show`, `gaps`, `version`, `serve` | none | list, measure or serve | no switch | their own errors |
| `mutation except` | none: it edits `itos-cc.yaml` | edits | no switch | a refused edit |

**Upgrading.** Survivors, flaky mutants, missing and stale results, sample
mismatches, failed smoke scenarios and failed fuzz targets no longer fail
unless declared. To keep failing on them, set `survivors`, `flaky`,
`freshness` and `sample` under `checks.mutation`, and `checks.smoke` and
`checks.fuzz`, to `true`. `crap` fails only with `checks.crap_threshold` or
`--threshold`. `--report-only` now warns about uncovered changed lines too:
to block on the changed lines while survivors stay advisory, use
`mutation run --since <base> --fail-uncovered=lines` with no `--report-only`
and no `survivors` declaration, or set `checks.mutation.uncovered: lines`.

### coverage

`coverage floors` holds each Go package to a floor of its own, on what the
project's end-to-end scenarios reach and nothing else, with no script in the
project. Unit-test coverage does not count (decision 71).

```sh
itos-cc coverage floors --report-only        # adopt it: print each package's figure, hold nothing
itos-cc coverage floors                      # hold the floors itos-cc.yaml declares
itos-cc coverage floors --scenario-command 'go test -tags scenarios ./features' --floor 70
```

```yaml
# itos-cc.yaml
coverage:
  scenario_command: go test -tags scenarios ./features   # a shell line; required, the run is refused without one
  binaries: ["./cmd/..."]                                 # packages whose mains are built with coverage; ./... by default
  default_floor: 50                                       # every package no entry matches; none: no floor
  floors:
    - paths: ["price", "internal/**/domain"]              # doublestar globs of a package's folder from the module root
      floor: 60                                           # the first entry that matches wins
```

The scenario command runs against the module's binaries built with
`go build -cover`: they are first on `PATH` (a step runs `quote`, not a path)
and their folder is in `ITOS_CC_COVERAGE_BIN`, `GOCOVERDIR` names where they
write, and a `go test` the command runs, with or without `-cover`, still
delivers what the binaries it starts ran. Only what they ran counts: the
module's unit tests are not run for the floors, so a package only they reach is
at 0%, as is one with statements no scenario reaches. With no scenario command,
in `itos-cc.yaml` or `--scenario-command`, the command refuses and names the
setting. `--count scenarios,units` adds the unit tests, run with
`go test -coverpkg=./...` and merged by statement block, and `--count units` counts
them alone with no scenario command; there is no itos-cc.yaml key for it, so a
project opts in on the command line. The floors are held on that coverage report, a package at a time, so a
well covered package never hides a poor one; a figure is rounded to a tenth
before it is compared (79.96% meets 80). Packages with no statement are left
out, a package under no floor is shown and never fails, and when none is under
a floor the command says so. `coverage changed --base REF` reports the changed
lines no scenario ran, by the same figures.

```
$ itos-cc coverage floors --scenario-command 'go test -tags scenarios ./features' --floor 50
cmd/quote: 100.0%, 1 of 1 statements, floor 50.0%
price: 66.7%, 2 of 3 statements, floor 50.0%
stock: 0.0%, 0 of 2 statements, floor 50.0%
1 of 3 packages under a floor are below it
itos-cc: stock is at 0.0%, below its floor of 50.0% (0 of 2 statements). Add a scenario that runs it: ...
$ echo $?
1
```

A pinned mise task needs nothing else:

```toml
[tools]
"github:donvargax/itos-cc" = "<version>"

[tasks.coverage]
run = "itos-cc coverage floors"
```

`coverage changed --base REF` shows a pull request's changed lines that no test covers, over the same merged
coverage, with no coverage service: under GitHub Actions each range is a `::warning` annotation on the Files
changed view (worst first, no more than the 10 GitHub shows for a step) and every range is a table in
`$GITHUB_STEP_SUMMARY`; elsewhere it prints the ranges as text, and `--json` gives them all. It is report-only
and exits 0.

```yaml
- run: itos-cc coverage changed --base origin/${{ github.base_ref }}
```

### crap

`CRAP = CC² × (1 − coverage)³ + CC`. Coverage comes from each language's own
tools, run per build root: `go test -coverprofile`, Vitest, Jest, or c8
(LCOV), coverage.py (LCOV), JaCoCo or Kover XML for Kotlin, and
`flutter test --no-pub --coverage` (LCOV) for Dart. Tools are
the project's own: Node tools from its `node_modules`, run with the package
manager it declares, coverage.py from its virtualenv, the JaCoCo its
`pom.xml` declares, and the Flutter SDK FVM links at `.fvm/flutter_sdk`
beside the nearest `.fvmrc`, else the `flutter` on `PATH`. One that is
missing is reported, with what to install, and never downloaded.

A TypeScript package's tests are run by Vitest when its `package.json`
declares vitest, or when a vitest resolves from its `node_modules/.bin` and
its test script names `vitest`, `vp` or `vite`, or a `vite.config.*` or
`vitest.config.*` sits beside its `package.json`: Vitest that comes in
through another package, such as a toolchain's, is never named there, and
npm and yarn put every transitive dependency's bin in `node_modules/.bin`,
so the bin alone does not count. A package that declares jest is run by
Jest; one run by neither is measured by c8 over its test script.

Dart is measured in a Flutter app or package, one whose `pubspec.yaml`
depends on the flutter SDK, once pub has resolved it
(`.dart_tool/package_config.json`, or its workspace root's for a pub
workspace's member): `--no-pub` keeps `flutter test` from resolving or
fetching anything. A pure Dart package, or one not yet resolved, is left
unmeasured and shows `N/A`, its message naming `--coverage-command`. Each
member of a pub workspace is measured in its own directory. Coverage is by
line only, and a library marked `// coverage:ignore-file` has nothing to
cover. The Vitest, Jest and coverage.py commands itos-cc
composes set the project's coverage floor to nothing (Vitest's
`test.coverage.thresholds`, its `autoUpdate` off, Jest's
`coverageThreshold`, coverage.py's `fail_under`), which a run of some
files' tests would miss: itos-cc measures, and the project's own test
script still enforces its floor. Bring your own with `--coverage-command` and
`--coverage-report`; several reports are combined, and code that more than
one report or Go test binary lists counts once, covered if any of them ran
it. With paths or `--changed`, Go and TypeScript coverage runs only the
tests that load those files, which measures them the same as the whole
suite does; `--all-tests` runs the whole suite anyway. Python, Kotlin and
Dart run their whole suite: Dart's is `flutter test` with no path, the
tests under the package's `test/`.

Go code that tests reach by running the built binary counts too, through
Go's integration coverage: while `go test` runs, itos-cc points `GOCOVERDIR`
at a directory of the run's own under `.metrics/coverage/`, then turns
whatever was written there into a profile (`go tool covdata textfmt`) and
merges it with `go test`'s, a line covered if either covers it. A project
opts in by having its test harness build the binary with `go build -cover`
when `GOCOVERDIR` is set; one that does not measures as before. `go test`
replaces `GOCOVERDIR` in each test binary's environment with a directory of
its own, so itos-cc runs each test binary itself (`go test -exec`), with
`GOCOVERDIR` set to the run's directory.
A `GOCOVERDIR` set where itos-cc runs is itos-cc's own, for measuring
itos-cc: no command itos-cc starts inherits it, so a project's tests run
without coverage never write counters where nobody asked or take the run
for a coverage run, and only the coverage runs itos-cc makes itself set one.

Python code that tests reach by starting another Python process (a
`subprocess.run([sys.executable, "cli.py"])`, the installed CLI) counts too.
coverage.py 7.13 and later install a `.pth` file that starts coverage.py in
every Python process whose environment names an rcfile in
`COVERAGE_PROCESS_START`. Before the coverage run, itos-cc writes one in a
directory of the run's own under `.metrics/coverage/`: the project's own
`[run]` settings and plugin options, read with coverage.py's reader from
whichever file it reads (`.coveragerc`, `setup.cfg`, `tox.ini`,
`pyproject.toml`, `COVERAGE_RCFILE`), with itos-cc's on top (branch
coverage, the build root as source, parallel data files in that
directory). The coverage command itself runs as before, with the project's
configuration untouched, so its data stays apart from the subprocesses':
afterwards those are combined (with the project's `[paths]`) into an LCOV
report read beside the in-process one, and the directory is removed. A
mutant whose line only a subprocess ran says `"coverage": ["integration"]`.
A project whose coverage.py configuration sets `[run] parallel = true`, or
`patch = subprocess`, which forces it, has coverage run write parallel data
files beside the data file itos-cc names instead of that file: itos-cc
combines them into it (with the project's `[paths]`) before the report, as
coverage.py 7.14 and later do when they report, so such a project is
measured whichever coverage.py it has, and none of them is left behind.
Under the project's own `patch = subprocess`, coverage.py hands the Python
processes a test starts coverage run's own configuration, which they read
before `COVERAGE_PROCESS_START`, so they write beside the in-process data,
where nothing tells their files apart: their lines count as
`"in-process"`, covered all the same.
A coverage.py that does not start in new processes (before 7.13, or
without its `.pth` file) is a log line, the run going on without
integration coverage, and `coverage.tool-missing` under `mutation run
--fail-uncovered` where Python has mutants to judge. A test that starts its
process with an environment of its own, without `COVERAGE_PROCESS_START`,
measures nothing there.

TypeScript code that Vitest or Jest tests reach by starting another Node
process (`execFileSync(process.execPath, ["src/cli.ts"])`, a CLI) counts
too. While the coverage command runs, `NODE_V8_COVERAGE` names a directory
of the run's own under `.metrics/coverage/`, where every Node process the
tests start writes the V8 coverage of what it ran; afterwards the
project's own c8 (`node_modules/.bin/c8`, never fetched) reports it as LCOV
(`c8 report`, with the project's c8 configuration and the source maps Node
records), read beside the runner's own report, and the directory is
removed. The runner's own processes write there too, as they inherit the
variable: Vitest's main process does, and with `pool: threads` its worker
threads, which ran the in-process tests. A file written by a process that
loaded Vitest's or Jest's own modules is left out, so `"integration"` is
only what child processes ran. In a file the runner's report names,
integration data covers its lines and adds none: c8 names other lines,
such as closing braces, than Vitest's v8 provider does. A project without
c8 logs that integration coverage needs it and goes on, and is
`coverage.tool-missing` under `mutation run --fail-uncovered` where
TypeScript has mutants to judge. A project measured by c8 over its test
script, run by neither Vitest nor Jest, already measures the processes its
tests start, as its own.

Kotlin code that tests reach by starting another JVM (`ProcessBuilder`
running `java -cp … board.MainKt`, a server) counts when the harness opts
in, as a Go one builds its binary with `-cover`. While the coverage command
runs, `ITOS_CC_JACOCO_AGENT` names the JaCoCo runtime agent jar
(`org.jacoco.agent-<version>-runtime.jar`) in the Gradle cache
(`GRADLE_USER_HOME` or `~/.gradle`) or Maven's (`~/.m2/repository`), the
build tool's own first, at the version the build files name (the jacoco
`toolVersion`, the `jacoco-maven-plugin` version) where they name one, else
the newest; and `ITOS_CC_JACOCO_DESTDIR` names a directory of the run's own
under `.metrics/coverage/`. The harness starts the JVMs its tests run with

```
-javaagent:$ITOS_CC_JACOCO_AGENT=destfile=$ITOS_CC_JACOCO_DESTDIR/<name>.exec
```

where `<name>` is the JVM's own (a test name and a random suffix), or adds
`,append=true` when JVMs share a file. In Kotlin:

```kotlin
val agent = System.getenv("ITOS_CC_JACOCO_AGENT")
val dest = System.getenv("ITOS_CC_JACOCO_DESTDIR")
if (!agent.isNullOrEmpty() && !dest.isNullOrEmpty()) {
    command += "-javaagent:$agent=destfile=$dest/$name-${UUID.randomUUID()}.exec"
}
```

Afterwards, if any `.exec` file was written there, jacococli
(`org.jacoco.cli-<version>-nodeps.jar`, from the same caches, the agent's
version first, run with `JAVA_HOME`'s `java`, else the one on `PATH`)
merges them into an XML report against the module's class files
(`build/classes/kotlin/main` and `build/classes/java/main`, or Maven's
`target/classes`) and sources, read beside the JaCoCo or Kover report, and
the directory is removed. While the agent is named, Gradle's test task runs
with `--rerun` (Gradle 7.6 and later), since a task Gradle deems up to date
would start no JVM. Nothing is downloaded, and Gradle's jacoco plugin
fetches neither jar (Maven's jacoco-maven-plugin fetches the agent), so a
build resolves them once, for instance with a configuration of its own:

```kotlin
val itosJacoco by configurations.creating { isTransitive = false }
dependencies {
    itosJacoco("org.jacoco:org.jacoco.agent:0.8.15:runtime")
    itosJacoco("org.jacoco:org.jacoco.cli:0.8.15:nodeps")
}
tasks.register("jacocoJars") {
    val jars: FileCollection = itosJacoco
    inputs.files(jars)
    doLast { jars.files.forEach { println(it) } }
}
```

and `gradle jacocoJars` before itos-cc runs. Without the agent,
`ITOS_CC_JACOCO_AGENT` is unset, which a harness can tell, its JVMs go
unmeasured as before, and the run logs it. `.exec` files with no jacococli
to report them are a log line, the run going on without integration
coverage, and `coverage.tool-missing` under `mutation run
--fail-uncovered` where Kotlin has mutants to judge. A JVM started without
the agent measures nothing. Kover measures with an agent of its own, which
itos-cc does not name: a Kover project's harness uses JaCoCo's agent the
same way, its report read beside Kover's.

Dart has no integration coverage: what the processes a Flutter test starts
run counts for nothing, and the tests under `integration_test/` and
`test_driver/`, which need a device, never run.

A build root whose coverage could not be measured (tests that do not
compile, a missing tool, no report) shows `N/A`, not 0%, and is named on
stderr. With `--threshold`, or `checks.crap_threshold`, a function above it exits 1
(`--report-only` warns instead), and so does a
coverage run that measured nothing, such as tests that do not compile; a
missing tool or report exits 82. A broken test setup never passes the gate.
A file no test loads is untested, not unmeasured: when the coverage run for
its language succeeded and wrote its report, its functions show 0%, even
when it is scored alone and the run found no test for it.

`go test` stops a package's tests at its `-timeout`, 10 minutes per package
by default, and crap passes it none of its own. When go test reports a
package timed out, crap's warning without `--threshold` names the package
and its limit, and says to raise it through `GOFLAGS=-timeout=<duration>`,
such as `GOFLAGS=-timeout=90m itos-cc crap`; the scores and the exit code
stay what the run measured.

A function with branches in the report is scored by the share of branches it
took (LCOV `BRDA` blocks with two or more arms, JaCoCo branch counters,
coverage.py with `--branch`); one without is scored by its lines. Go
profiles have no branches, so Go is scored by statements. c8's LCOV lists V8
blocks rather than branches, so a project run by neither Vitest nor Jest falls
back to lines. Dart is scored by its lines: `flutter test` runs without
`--branch-coverage`, whose blocks are not decisions. Only the current Vitest major (5) is supported; older ones
are reported and left unmeasured. Python and TypeScript coverage is measured from the first line
of the body, because loading a module executes every `def` and
`export const f = …` line. A Dart function's is measured from its
signature line, which the Dart VM counts at each call.

#### Blood test reach

Blood reports no line or branch coverage yet
([anomalyco/blood#4158](https://github.com/anomalyco/blood/issues/4158)), so
`crap` ranks its definitions by test reach: how many distinct tests Blood's
runner lists for each (`blood test --list --all-reaching`, asked in the
folder of the definition's `package.blood`; no test runs, and `blood` must be
on the PATH). A method of an impl has the reach of its impl. `CC×REACH` is
complexity times that count: more tests reaching a function makes a larger
product, which says nothing about risk. A reach of 0 says no test reaches the
definition, by the runner's static reading of the code. Definitions of reach 0
come first, most complex first, then the products from the highest.

```
Blood test reach counts tests that reach a definition. It does not measure line or branch coverage.
  REACH  CC  CC×REACH
      0   6         0  semver.BuildMetadata#cmp  ident.blood:513
      9  64       576  semver#cmp_pre_nonempty  ident.blood:218
```

In a project with other languages, their CRAP table is as it always was and
Blood's follows it; `--top N` prints the N first of each. In `--json` and
`.metrics/crap.json` a Blood entry's `coverage` and `crap` are null, and
`test_reach` and `reach_product` are keys of their own. `checks.crap_threshold`
and `--threshold` hold CRAP scores only, never reach. A runner that cannot
answer leaves the reach `N/A`, never 0: a warning, and with a threshold a
problem, as for coverage that could not be measured. `--no-coverage` asks the
runner nothing. Definitions are asked about one at a time, and the first run is
as slow as Blood's own checking: the 96 definitions of Blood v0.0.24's
`pkg/semver` took 273 s on a busy 8-core machine with no `.blood` yet, and 3 s
on the next run.

### dry

Local names, field names, and literals are normalized away; called function
names, operators, and the tree's shape stay. Functions are compared by the
Jaccard similarity of their subtree fingerprints. The default threshold is
0.82.

### fuzz

`fuzz run` explores every Go fuzz target of a module for a bounded time, which
`go test` does not do on its own (it replays a target's seeds, and `go test
-fuzz` takes one target of one package at a time). It is for a nightly job, not
every push, and needs no loop of the project's own.

```sh
itos-cc fuzz run                                    # every target of ./..., each alone for 60s
itos-cc fuzz run --fuzztime 30s ./internal/...      # only those packages, 30s each
itos-cc fuzz run --findings fuzz-findings.txt --json
```

A failing target never stops the next. Each failing input is printed with its
path, what it holds, and the line to commit it as a regression seed; `--findings
FILE` appends a `fuzz input: PATH` line for each to a file a report can read,
and `--json` lists them. With `checks: {fuzz: true}`, the exit code is 1 once
every target has run if any failed; `--report-only` warns instead, and without
the declaration the failures are only reported.

### hot

`hot` reads a repository's history for what gets in the way of working on
several things at once: the files the most changes touch, the files changed
together, and how often two changes share a file. A change is a merge on the
first-parent line of the local branch `main` (of `HEAD` with no `main`), or
each commit where that line holds no merge, measured over the last 14 days by
committer time.

```sh
itos-cc hot                                      # the ranking and the overlap
itos-cc hot --since 30d --without tasks.yaml     # and the overlap without that file
itos-cc hot --json
```

`--without` (repeatable, a path from the repository's root) measures the
overlap again as if that file were not there, over the same changes, so it
shows what splitting it would save. Test, generated and vendored files are
flagged by their path. `hot` holds nothing to any rule, so it never fails on
what it finds, and writes the same numbers to `.metrics/hot.json`.

### mutation

`mutation run` swaps operators (`<`/`<=`, `==`/`!=`, `&&`/`||`, `+`/`-`, …),
deletes `!` and unary `-`, and flips `true`/`false` and `0`/`1`, one at a
time, inside functions only, and runs the tests against each change.
In Dart it makes only the changes that compile whatever the operands'
types: the relational and equality swaps, `+`/`-`, `&&`/`||`, deleting `!`
and unary `-`, `true`/`false`, `0`/`1`, and `a ?? b` to `b`; not `*`/`/`, as
`int / int` is a `double`, nor `?.` to `.`. A Dart mutant that does not
compile fails its tests and counts as killed, as a Go or Kotlin one does.
`mutation list` lists those changes, the mutation sites, without running any
test. What keeps `mutation run` fast:

- **Differential runs.** Each function's source is hashed, and so is each
  test file that imports the function's file. Killed mutants of unchanged
  functions stay killed while those tests are unchanged too, as do the
  survivors `itos-cc.yaml` excepts; other survivors, changed functions, and
  every function of a file whose tests changed rerun. A survivor that is
  now killed, or with `--mutate-all` a kill that now survives, runs up to
  twice more: if one of those runs agrees with the recording, its tests
  decide it differently with nothing changed, and it is recorded flaky
  (below).
- **Coverage first.** Mutants on lines no test executes are reported as
  uncovered and never run. A line report, coverage.py's or Vitest's, marks
  a statement split over several lines on its first line alone, so a
  mutant on a later line its report does not measure takes the coverage of
  the nearest line above it that it does, no higher than the line its
  statement starts on: uncovered when that statement never ran, and judged
  by the listed tests that ran it. A later line the report measures by
  itself, as Vitest does an arrow function's body, keeps its own answer.
- **Narrow, fail-fast test runs.** The file's own Go package (`-failfast`),
  `vitest related` / `jest --findRelatedTests`, in Python the test files
  that reach the file (named `test_*.py` or `*_test.py`), as
  `pytest -x <files>`, or `python -m unittest <modules>` without pytest,
  and in Kotlin the test classes the test files that reach the file
  declare, as `gradle -p <module> test --fail-fast --tests <class>…`, or
  `mvn -q test -Dtest=<classes> -Dsurefire.failIfNoSpecifiedTests=false`,
  and in Dart the test files under the file's package's `test/` that reach
  it (named `*_test.dart`), as `flutter test --no-pub <files>`, which has no
  fail-fast flag. A Dart test under `integration_test/` or `test_driver/`
  never runs: they need a device.
  Coverage comes from the same tests, so a line only integration or
  end-to-end tests reach is uncovered, not a survivor; a Vitest or Jest
  project's `coverage` script measures mutation run only with `--all-tests`.
  A TypeScript project run by neither Vitest nor Jest (as [crap](#crap)
  decides) runs its test script, which cannot be narrowed: its outcomes are the whole suite's,
  recorded with scope `all-tests` and the whole suite's evidence, so any
  test change makes them stale, as a `--test-command` outcome. A Python,
  Kotlin or Dart file no such test reaches runs no test, and its
  mutants are uncovered (its `--json` `"baseline"` is `"not-run"`). A test reaches code through the helpers it imports
  and, in Python, the `conftest.py` files above it, and in Dart the nearest
  `flutter_test_config.dart` in its folder or above it, but a Python or Kotlin
  test that runs code only through a subprocess, the CLI or reflection
  reaches none of it, so that code's mutants are uncovered too: judge them
  with `--all-tests` or `--test-command`. Every command itos-cc
  composes runs with `PYTHONDONTWRITEBYTECODE=1`, and every pytest one with
  `-p no:cacheprovider`, so measuring and judging write no bytecode and no
  `.pytest_cache` into the project; a `--test-command` or
  `--coverage-command` runs exactly as given.
- **Parallel workers** in private copies of the project, so the real tree is
  never modified while tests run. A copy leaves out history, caches, build
  output and what the committed `.gitignore` files ignore and git does not
  track, a tracked file in an ignored folder kept, so a test's or a coverage
  run's leftovers and stray builds never reach it; it links `node_modules`,
  `.venv`, `venv` and `vendor`, copies what `mutation.copy` names in
  `itos-cc.yaml`, and never copies a folder git does not track that holds
  its own `.git`, another repository's checkout; a submodule's files are
  copied, never its `.git`. A tree in no git repository is copied whole. The
  baseline runs inside a worker, which
  proves the copy works before any mutant does. Every run in a worker, the
  baseline's and each mutant's, starts from the copy as it was made: what a
  test run wrote, rewrote or removed there is put back before the next, so
  one run's leftovers never fail a later mutant. Build output, caches,
  `.dart_tool` and the linked dependencies stay as the runs leave them, and
  putting the copy back is not part of a run's time. A copy of a Dart
  package leaves out `build/` and `coverage/` beside its `pubspec.yaml` and
  a Flutter app's platform folders, keeps the generated Dart its tests
  compile against, even where git ignores it, and holds a pub workspace member's workspace root and
  members. It takes no `.dart_tool` from the project, whose resolution
  points into the project's tree: `flutter pub get --offline` makes the
  copy's own once, before its first run. A copy of a TypeScript package
  that belongs to a workspace, a `pnpm-workspace.yaml` with a `packages`
  key or a `package.json` with a `workspaces` field (npm and yarn) above
  it and within the project root whose globs match it, holds the
  workspace's whole root, its `node_modules` linked, and runs the package
  in its place there, so a `tsconfig.json` that extends one at the root
  loads as in the project; members of one workspace share one copy per
  worker. When a file's baseline fails in a copy, itos-cc runs it once
  more, unmutated, in the project's own folder: when it passes there,
  `mutation.baseline-failed` says the tests pass in the project but fail
  in the worker's copy, which holds that tree alone, and names the first
  five paths git ignores, and checkouts, that the copy left out, its fix naming
  `mutation.copy` with the first as its example. A failing baseline's
  report gives what its tests printed, whole up to 40 lines, else the first
  20 and the last 20 with a line saying how many were left out between, so
  a cause printed first shows as well as the end (`output` in `--json`). A
  mutant times out after the baseline's time times `--timeout-factor` (10
  by default), plus 5 seconds for building the mutated code, and a timeout
  counts as killed. Its output and memory are capped from the baseline's
  too: a mutant whose tests write more than the baseline's output, stdout
  and stderr together, times `--output-factor` (10 by default), plus 16
  MiB, or hold more than the baseline's peak memory times
  `--memory-factor` (4 by default), plus 256 MiB, is killed then, its
  process group joined as at its timeout. Its outcome is `over-limit`, with
  `limit` `output` or `memory` in `--json` and the snapshot, and it counts
  as killed wherever a timeout does, so a test looping on output or memory
  never takes the machine down. Memory is the summed resident memory of
  the tests' process group, sampled every 50 ms on Linux; macOS and
  Windows measure none, so no memory cap holds there, which the run says
  once on stderr.
  Every command a worker starts in its copy, the baselines, the mutants, a
  counted run's trials and the copy's own preparation, such as
  `flutter pub get --offline`, runs
  with `TMPDIR`, `TMP` and `TEMP` naming a temporary folder of that
  worker's own, on every system, so what a test makes, sweeps or names
  there never meets another worker's; it is kept across the worker's runs,
  never emptied between them, so what a tool caches there stays warm. The
  coverage run, and a failing baseline's run in the project's own folder,
  keep the system's.
  The copies live in an `itos-cc-mutate-` directory of the temporary
  directory (`itos-cc-fresh-` for a counted run's trials), beside each
  worker's temporary folder, all removed when the run ends. A run killed before then leaves it, and the next run removes
  it: a run holds a lock on `owner.lock` in its directory while it runs,
  which the OS releases when the process dies, so a run never removes the
  copies of one still going, such as an agent's while a commit hook runs.
  A directory with no `owner.lock`, from an older itos-cc, is removed once
  nothing in it changed for three days.

`--all-tests` runs the whole suite for coverage and for every mutant, so
integration and end-to-end tests anywhere in the build root can kill
mutants. In Go, tests that run the built binary show up in coverage when
the binary is built with `go build -cover` under `GOCOVERDIR` (see
[crap](#crap)), and each mutant's run rebuilds it from the mutated copy, so
their kills count. `--json` says, for each mutant whose line is covered,
which coverage covered it: `"in-process"`, `"integration"`, or both. In
Python, the Python processes tests start show up in coverage too (see
[crap](#crap)), and in TypeScript, under Vitest or Jest with c8 installed,
the Node processes they start, and in Kotlin the JVMs a harness starts
with the JaCoCo agent itos-cc names. In Dart, `--all-tests` runs
`flutter test --no-pub` with no path, the tests under the package's `test/`
alone, and the processes a test starts show up in no coverage. Where such
tests do not show up in coverage, add `--no-coverage` to let them reach code nothing else
covers. It is slow; run
it nightly rather than on every change:

```bash
itos-cc mutation run --changed                               # while working: own tests, fast
itos-cc mutation run --changed --fail-fast                   # while fixing: stop at the first survivor (Linux and macOS)
itos-cc mutation run --since origin/main --fail-uncovered    # a gate: the functions the branch's commits changed
itos-cc mutation run --all-tests                             # nightly, e.g. a scheduled CI job
itos-cc mutation run --all-tests --no-coverage               # nightly, with end-to-end tests that run a binary without coverage
itos-cc mutation list src/billing                            # the mutation sites, without running tests
itos-cc mutation check --since origin/main --fail-uncovered  # a commit hook: cached results, nothing run
itos-cc mutation sample                                      # in CI: do 20 cached results still hold?
itos-cc mutation run --count 20 --since origin/main          # bounded and fresh: 20 committed sites, no cache (Linux and macOS)
itos-cc mutation run --site src/board.ts:3:13                # one mutant a report named, judged alone and fresh (Linux and macOS)
itos-cc mutation except src/board.ts:3:13 --reason '…'       # an equivalent mutant: no test can kill it
itos-cc mutation show '<identity>'                           # where a mutant a report named is and what it changes, running nothing
itos-cc mutation gaps internal/board/board.go                # Go only: each mutant judged by the tests that own its function, never by time
```

A suite that runs the built program, such as end-to-end scenarios that one
test function runs, can be listed in `itos-cc.yaml`, so each mutant runs
only the tests that reach its line rather than the whole suite:

```yaml
mutation:
  tests:
    list: go run ./features/list   # a test a line: its ID, a tab and its file, a tab and its fingerprint; each optional
    run: go test ./features -args -tests={pattern}
    ids_pattern: "{ids}"
    join: {each: "{id}", sep: ","}
    whole: go test ./features      # optional: every test; else run with every ID
    support: ["features/*_test.go"] # optional: files every test depends on
```

The commands run through the platform shell at the project root. When a
mutant has to run, the list command runs once (one that fails is
`tests.list-failed`, exit 1, and nothing is judged), then every listed test
for coverage, with `ITOS_CC_TEST_COVERDIR` set to a directory of the run's
own. A harness that builds the binary with `go build -cover` and gives the
processes each test starts `GOCOVERDIR=<that directory>/<test ID>` splits
the coverage by test in one run (`go test` passes that variable on to its
test binaries, as it does not `GOCOVERDIR`); so does one that gives the
Python processes each test starts
`COVERAGE_FILE=<that directory>/<test ID>/.coverage`, which coverage.py
starts in from the rcfile itos-cc names in `COVERAGE_PROCESS_START`, as
above, and one that gives the Node processes each test starts
`NODE_V8_COVERAGE=<that directory>/<test ID>`, which the project's c8
reports, and one that starts the JVMs each test runs with the JaCoCo agent
writing under `<that directory>/<test ID>/`
(`destfile=$ITOS_CC_TEST_COVERDIR/<test ID>/<name>.exec`), which jacococli
reports. Dart has no such collector: what a listed test runs of Dart shows
up in no coverage, so no listed test reaches a Dart line. Otherwise each test runs alone, every process it starts writing
to a `GOCOVERDIR`, a coverage.py data file, a `NODE_V8_COVERAGE` and an
`ITOS_CC_JACOCO_DESTDIR` of its own, the test runner's own processes
included. A Gradle harness's run command passes `--rerun` to its test
task, so it runs the tests though Gradle deems the task up to date. A mutant runs its file's own tests first
and, only if it survives them, the listed tests that reach its line, in one
run. The first time a mutant needs a selection of listed tests, that
selection runs once without any mutant in the mutant's worker's copy: its
time, times `--timeout-factor`, plus 5 seconds, is the timeout of
every mutant run of it, and its output and memory cap them as a file's
baseline does, so a mutant that hangs one quick scenario waits for
that scenario's time, not the whole suite's. A selection that fails without
a mutant is `tests.selection-failed`, exit 1, with its `ids`: no mutant that
would run it is judged, and the files holding them keep their snapshots, as
with a failing baseline. That outcome has scope `"listed"` and records their
IDs under `tests`, in the snapshot and in `--json`, and `mutation sample`
runs it again the same way, after its selection's own baseline. A coverage run of the listed tests that fails
without any mutant, the run of every test or, when each runs alone, one
test's run, is `tests.coverage-failed`, exit 1, with its `command` and
`exit_code`: nothing is judged and no snapshot is written. The run of
every test sets `ITOS_CC_TEST_COVERDIR` without `GOCOVERDIR`, so a harness
builds its binary with `-cover` only when it gives the processes
`GOCOVERDIR` itself. A line a listed test reaches is never uncovered. Such a kill
rests on files no import names: the snapshot records the hash of the file
each of its tests is defined in, and of every file the `support` globs
match, such as the step code the tests run, and the kill holds while they
are unchanged. `mutation check`, `run`, `sample` and the graph call a
function stale when one changed, naming it; a run then reruns its listed
mutants, own tests first. No list command runs to judge it: deleting a
test changes its file. A list command may print a third column, a
fingerprint of the test's own text that it computes (for a Gherkin
scenario, its steps, tables, `Examples`, `Background` and tags, not its
comments or the scenarios beside it). A kill by a test listed with one is
dated by it, not its file: it holds while the list prints the test with
that fingerprint, wherever the test moved, and is stale, naming the test,
once it changed or the test left the list. Check, run, sample and except
then run the list command only when such a test's file changed, once a
command, and one that fails is `tests.list-failed`. Kills recorded before
itos-cc read fingerprints keep their files' dates until a run records
them again, and the graph dates every listed kill by its file. Only Go programs
report coverage per test so far, and listed tests are not run with
`--no-coverage`, `--all-tests`, `--test-command`, or coverage read from
reports.

A complete run keeps the listed tests' coverage it measured in
`.metrics/coverage/cache`, which git ignores, and a later run reuses it
instead of running the listed tests for coverage again while nothing it
was measured from changed: each measured file's build root as strict
coverage evidence records it (its sources and tests, lock and config files,
`itos-cc.yaml`'s settings but its exceptions, the `support` files, the producer and the
toolchain's environment), what the list command printed, and each listed
test's file. stderr says so, or names what changed and measures again. Any
source edit misses, so the win is a second run over an unchanged tree, such
as one file judged twice, a `--site` run after a complete run of its
commit, or a CI job restoring the folder for a later job of the same
commit. `--count` and `--site` only read it, `--fail-uncovered` reuses it as
evidence of the inputs it records, `--no-coverage-cache` neither reads nor
writes it, and deleting the folder is always safe. An exception never
changes what coverage measures, so `mutation except` leaves the entry
serving, as it leaves strict evidence fresh.

Each file's own tests' coverage is kept there the same way, one entry for
each coverage plan: a language's build root and, for a Python, Kotlin or
Dart file, the tests that reach it. A later run whose plan measures the
same files with the same build root's inputs reuses it in place of the
plan's coverage command, each line's `in-process` and `integration`
sources kept. This matters most where a build root's tests are slow to
run for coverage, as Python's, Kotlin's and Dart's are.

`--since <ref>` judges only the functions the commits since `<ref>`
changed, `git diff <ref>...HEAD`: a branch's own commits, never uncommitted
work, so a gate judges a task by what it committed. A deleted line counts as
a change of the function around it, and paths narrow the range. The other
functions neither run nor change in the snapshot, and only those judged count
in the summary, the problems, and the exit code; `--json` names them in each
file's `judged`. The exception is a file whose tests changed since its
snapshot: its results no longer hold, so the functions not judged lose their
entries, and a later run or check finds them missing. A file the range
changed only outside its functions, such as its imports, has none judged and
is left as it was: neither its snapshot nor its summary comment is written.
`--since` follows renames: a move is no change, so a renamed file judges only
the functions the range edited, and its snapshot moves to the new path, even
when none is judged. Paths narrow the range by the path a file has now.

A snapshot whose source file is gone, as when a run without `--since`, or
one whose paths do not select the new path, follows no rename, is an
orphan: nothing is at its path in the working tree, so a file deleted but
still committed is gone, while a new file at the old path is that path's
file again, whose functions go stale by hash. A file git shows renamed to a
file that exists, in the `--since` range or in the working tree against
`HEAD` (staged, as `git mv` leaves it, or added), is no orphan: its snapshot
stays for the `--since` run over the new path, which moves it. A plain `mv`
with nothing staged is a deletion and an untracked file to git, so its
snapshot is an orphan: stage a move (`git mv`, or `git add` the new file)
before a run. Outside a git repository, or when git fails, no snapshot can
be judged, and none is removed or named. A file outside the project
root has its snapshot named by its absolute path; such a snapshot is judged
by the file it records, not the path that name maps to under the root, so
it is no orphan while the file exists. Each run removes the orphans
under its paths, the working directory when it is given none, keeping
every snapshot whose file exists, and names each one it removed, in
`--json` under `orphans` as `{"file", "snapshot", "why"}`, a key there only
when there is one. The snapshot of a source `itos-cc.yaml` excludes is an
orphan too, though its file is there: `why` is `excluded` for it and `gone`
for the others. `mutation check` names
the orphans under its paths the same way, without judging or failing
anything for them. A `--count` run writes nothing, so it removes nothing.

A Go file only another system builds, such as `probe_windows.go` on Linux,
is not judged here (#18): its name's `_GOOS` or `_GOARCH` suffix, or its
`//go:build` line, rules out the `GOOS` and `GOARCH` that `go env` reports,
whatever its other tags. `mutation run`, `check` and `sample` leave it out
of `files`, say `itos-cc: not built on <goos>/<goarch>, so <file> is not
judged here` on stderr, list it in `--json` under `not_built` as `{"file",
"platform"}`, a key there only when there is one, and fail nothing for it,
`--fail-uncovered` included. Its snapshot, which a run on a system that
builds it writes, is that system's: no run here rewrites it or calls it an
orphan, `mutation check` judges none of its outcomes, a survivor included,
and `mutation sample` draws none of them. A `--count` run selects none of
its sites, and `mutation list` still lists them. A file only a tag of the
project's own leaves out, such as `integration` or `ignore`, is judged as
before, and so is a branch on `runtime.GOOS`: its lines no test here runs
are uncovered, so pass the system to such code as a value instead.

Uncovered mutants never run, so a changed function no test executes passes.
`--fail-uncovered` makes each one a failure: listed like a survivor, a
`mutation.uncovered` problem in `--json`, and exit 1. With `--since`, only the
judged functions' uncovered mutants count. With `--no-coverage`, or where
coverage measured nothing for the language, every mutant runs and none is
uncovered, without `--fail-uncovered`. With it, a TypeScript, Python,
Kotlin or Dart build root with mutants to judge whose coverage tool is missing, or
whose coverage command fails or writes no report, fails closed as Go does:
`coverage.tool-missing` (exit 82) or `coverage.measured-nothing` (exit 1),
naming its language and directory, and the run stops before any mutant
runs; so does a Python build root whose coverage.py does not start in the
processes its tests start, a TypeScript package measured by Vitest or
Jest without c8, or a Kotlin build root whose JVMs wrote `.exec` files
with no jacococli to report them (`coverage.tool-missing`). `--fail-uncovered` is strict in every language: it also requires
fresh measured evidence for every judged Go, Python, TypeScript, Kotlin or
Dart function, including functions with no mutation sites, and fails each
uncovered Go executable block, each line a Python, TypeScript or Dart LCOV
report names executable that no test executed, and each line of a Kotlin JaCoCo or
Kover XML report none of whose instructions ran, as
`mutation.uncovered-statement` without changing mutant counts. A Kotlin
line some of whose instructions ran, such as one a test took one branch of,
is covered: branches are out of scope, as Go has none. So is a Dart line
any of whose code ran. Python's report is
coverage.py's over the tests that reach the file; TypeScript's is Vitest's
v8 or Jest's over its related tests (the whole suite with `--all-tests`), or
c8's over the test script of a package with neither; Kotlin's is Gradle's
`jacocoTestReport` or `koverXmlReport`, or Maven's `jacoco:report`, over
the test classes of the file's module that reach it (the module's whole
suite with `--all-tests` or `--test-command`); Dart's is `flutter test
--coverage`'s over the test files under the package's `test/` that reach
it (the whole suite with `--all-tests` or `--test-command`). A function's lines run from
its body's first statement to its end: a Python `def` line, or a TypeScript
arrow function's declaration, runs when the module is imported, not when
the function is called, and a Kotlin declaration's line holds the bridge
that fills in default arguments, which runs only for a call that omits one.
A Dart function's lines run from its signature line, which the Dart VM
counts at each call. A one-line Kotlin expression body (`fun f(x: Int) = x * 2`) shares that
line, which is covered when any of its instructions ran. A Python file no
test reaches has its executable lines listed by coverage.py's own analysis,
a TypeScript file no test loads by Vitest's v8 provider run with no test,
and a Kotlin file no test reaches by the report of another file of its
module, since JaCoCo and Kover list every class the module compiled, and
all of them are uncovered. Under Jest or c8 such a TypeScript file has no
evidence, nor does a Kotlin file whose module measured no other file in
the run (no report task writes a report without running a test), nor a
Dart library no test loads, which `flutter test`'s report never names, nor
any file a project's own `coverage` script measured (with `--all-tests`,
where it has one): `mutation.coverage-missing`. Empty and comment-only Go and
Kotlin bodies, and Python or TypeScript functions with no executable body
line, have no executable obligation. Strict coverage needs a successful
built-in or listed measurement; `--coverage-report`,
`--use-existing-coverage`, and `--coverage-command` are rejected in every
language. Kotlin evidence rests on its whole build root, every module of a
multi-module build included: the Gradle root its settings mark, or the top
of its Maven reactor. Dart evidence rests on its package, the nearest
`pubspec.yaml`, or for a pub workspace's member on the whole workspace. An active Go workspace or local
replacement outside the inventoried module is refused; set `GOWORK=off` to
disable workspace use. Refused likewise, as `mutation.coverage-unsupported`
for every judged function of its root even when older evidence looks
fresh, are an npm or yarn workspace (a `workspaces` field in a `package.json` from
the package root up to the project root), a `workspace:` dependency, and a
`file:` or `link:` dependency outside the package root, or a pnpm override
(`overrides` in a `pnpm-workspace.yaml` there) whose value is one; under a
`pnpm-workspace.yaml` whose `packages` list members, the workspace's own
root package, and a member that depends on another member by its package
name with a plain or `catalog:` version, which pnpm links as it links a
`workspace:` one. A `pnpm-workspace.yaml` with no `packages` key, or a null
or empty one, holds settings and is no workspace, and a pnpm workspace
member with no such dependency is proven as a package of its own: its
evidence holds what pnpm reads of its workspace root beside it, the root's
config files as a package root's are named, its `.npmrc` and
`.pnpmfile.cjs` and the patch files `patchedDependencies` names, and not
the other members. Refused too are a Python path or editable dependency
outside the build root, as `pyproject.toml` (a `path = "…"` key, as `[tool.uv.sources]` and Poetry
write one, or a `file:` URL), a `requirements*.txt` there (`-e` or
`--editable`, a path, a `file:` URL), or the root's `.venv` or `venv`
editable installs (`.pth` paths, setuptools' `__editable__` finders) name
one; a Gradle `includeBuild` outside the build root, or a Maven
`<module>`, `<subproject>` or parent `<relativePath>` outside the reactor;
and a pub path dependency (under `dependencies`, `dev_dependencies` or
`dependency_overrides`, in a `pubspec.yaml` or a `pubspec_overrides.yaml`
beside one) outside its root, the package or a member's whole workspace. Git and
hosted pub dependencies are pinned by `pubspec.lock` and admitted.
A dependency inside the root is admitted, unless it is reached through a
symbolic link or lies in a nested package or build root, which the
fingerprints leave out. The scopes are read from the root's own files,
lexically: detecting them, itos-cc never reads, lists or follows a path
outside the project root.

With `--since`, `--fail-uncovered=lines` judges coverage only where the
range changed, so old uncovered code beside a change does not fail it:
a Go block or a Python, TypeScript, Kotlin or Dart line counts when it
overlaps a line the commits added or changed (the new side of each hunk of
`git diff --unified=0 <base>...HEAD`, a renamed file's under its new path),
and an uncovered mutant fails only on such a line. A judged function with a
changed line still needs fresh evidence, as missing or stale evidence
leaves its changed lines unjudged; a function the range only deleted lines
from has none to judge. Survivors and exceptions are judged as before, and
evidence is still measured and recorded for whole functions, so a later
plain `--fail-uncovered` check of the same snapshot judges them whole. It
holds in `mutation run`, counted runs and `mutation check` alike.
`--fail-uncovered` alone is `--fail-uncovered=functions`, whole functions;
`=lines` without `--since` is a usage error, exit 80.

```sh
itos-cc mutation run --since origin/main --fail-uncovered=lines    # a gate on the lines a branch changed
itos-cc mutation check --since origin/main --fail-uncovered=lines  # the commit hook to match
```
A Maven parent with no `<relativePath>` is taken from a repository, not
refused. Strict coverage judges each language's files by its
own evidence alone: a Python, TypeScript, Kotlin or Dart file is never
judged for Go evidence, whether or not a `go.mod` sits above it. A counted
run (`--count`) still proves only Go's lines strictly: it does not yet prove
Python, TypeScript, Kotlin or Dart lines.

`--count N` judges at most N mutation sites freshly, without the cache, as
a bounded check of committed work. It resolves the repository and HEAD once
and judges that commit's tracked files in a private frozen copy under the
checkout's git directory (`git rev-parse --git-path itos`; a linked
worktree's own works too), so uncommitted changes play no part; tools and dependencies are used as
installed, from the live project, and nothing is installed or downloaded:
TypeScript's `node_modules` and Python's `.venv` or `venv` (else the
virtualenv `VIRTUAL_ENV` names) at its build roots, the `.fvm/flutter_sdk`
FVM links beside a committed `.fvmrc`, and the Go module, Gradle, Maven and
pub caches, with Go commands run with `GOPROXY=off`, Gradle with
`--offline` and Maven with `-o`. Each Dart package is readied once with
`flutter pub get --offline --enforce-lockfile`, which resolves the commit's
`pubspec.lock` from the pub cache, and its tests run with `--no-pub`. A dependency missing offline fails the
run as `count.preparation-failed`, naming the stage, and so does a scratch
directory replaced by a symlink or a file (stage `scratch`). Only a
language with something to judge is measured, one with an eligible site in
the selection and Go, whose admitted functions strict Go coverage judges,
so a file of another language with no site needs no tool. Sites of the selection (paths, and `--since`) are ranked by
SHA-256 over `--seed TEXT`, the HEAD commit's id by default, and the first N
across every file and function are selected. Coverage, listed reach and
each selected file's clean baseline are measured on the frozen copy, and any
failing command fails the run before a mutant runs. A selected site no test
reaches is uncovered and never redrawn; every other selected site runs its
own tests once, even when the cache holds a kill, and one that survives them
runs the listed tests that reach its line, after their selection's clean
baseline, as a complete run does: both stages are one trial. A site of a
Python, Kotlin or Dart file no own test reaches has no own stage and needs no
clean baseline of its own tests: the listed tests that reach its line judge
it alone, as in a complete run. A selection
whose baseline fails is `tests.selection-failed`, and a site that needs it
is blocked, with no outcome. Exceptions of the functions with a selected
site apply as in a complete run: a valid one excepts its survivor, which is
still drawn and run, and a stale one fails. `--repeat N` runs each trial N
times in the same worker; a site whose outcomes are not all alike (killed,
timeout and over-limit agreeing) is `mutation.flaky`, exit 1, its tests
deciding it differently with nothing changed, counted neither killed nor
survived and taken by no exception, so a per-push proof can ask for it.
`--json` gives `sampling`
(budget, eligible, selected, executed and omitted counts, seed, algorithm
and commit), the `selected` sites with their `state`, outcome and the
stages their trial ran, the judged and omitted `subjects`, and the `stages`
that ran. A counted run writes no snapshot, comment or coverage
cache, and its pass proves only its sampled judgments; `--count` bounds
mutant trials, not discovery, baselines or total time. A range with no site
is reported not applicable. SIGINT or SIGTERM interrupts it, as it does
every command: the active judgment is cancelled with no outcome, every
process it started is stopped within five seconds, and the partial report
says `interrupted`, exit 130 (it exited 75 with `count.interrupted` before
decision 38). It runs on Linux and macOS, where every command it
starts runs in a process group it owns; a command that detaches from its
process group or session is not followed. On Windows it fails with
`count.platform` (#29).

`--site SITE`, repeatable, judges the mutants it names alone, freshly, as a
counted run judges what it draws: SITE is `<file>:<line>:<column>`, every
mutant at that position, or the identity a counted run reports, one mutant,
found even when its function only moved. It judges the HEAD commit, so
commit the test that should kill it first; coverage and listed reach are
measured for the named functions alone, and each mutant runs its own tests,
then the listed tests that reach it, as the nightly does. It exits 0 when
every named mutant is killed or excepted; a survivor or an uncovered one
fails, exit 1, and a site that names no mutant is `site.unmatched`, exit 80,
before anything runs. It writes nothing, refuses `--count`, `--seed`,
`--since` and paths, and runs on Linux and macOS.

`--own-tests`, with `--site`, judges the named mutants by their own tests
alone: no test `mutation.tests` lists runs, nor is its reach measured, so
checking one kill takes the seconds its own tests take. The report says the
listed tests did not run, as a mutant they would kill can show as survived.

`--fail-fast` stops a complete run at the first actionable failure it
observes, in the order judgments finish, for a quick fix-and-retry loop: an
unexcepted survivor, once the listed tests that reach it failed to kill it
too; with `--fail-uncovered`, an uncovered mutant or a strict Go, Python, TypeScript, Kotlin or
Dart coverage finding; a stale exception; a file whose tests fail before any mutant; or a
selection of listed tests that fails without any mutant. It reports that
failure under the rule a run without it reports, and exits as that rule
says. Killed, timed-out, validly excepted and listed-killed mutants never
stop it. A failure planning or coverage already shows stops it before any
baseline or mutant runs; listing and coverage keep their scope, so it bounds
no total time. At the stop no further command starts, each judgment still
running is cancelled with no outcome, never killed or timed out, and every
process the run started is stopped and joined within one shared five-second
deadline from the stop, before its worker copies are removed. A file whose
every selected mutant was decided is written as usual. A file the stop cut
short, or whose mutant a failing selection of listed tests blocked, gets no
comment and keeps its source bytes, but its snapshot keeps every judgment
the run completed or reused, with the scope and freshness evidence that
decided it. A cancelled, blocked or unattempted mutant gets no outcome; it
keeps what the snapshot recorded for it that still holds, if anything, so a
stopped `--mutate-all` rerun never drops a valid result. `mutation check`
still fails a function with a mutant no valid result records, and the next
run reuses what was kept while its inputs hold and runs only the rest.
`--json` adds `stop` (`stopped`, and the failure's `rule` and `subject`) and
`work`, the selected mutants `completed` (run, reused or measured
uncovered), `cancelled`, `unattempted` and `blocked`, disjointly; each file
gets its `state` and `work`, the run's own work on it, `ran` and `reused`
counting what it ran and reused of the file in every state, blocked
included (its completed work less any measured uncovered), its `cache`
(`complete` when its snapshot, as the run leaves it, holds a valid result
for every mutant of its judged functions, else `incomplete`) and its
`baseline` as it ran (`not-run` when it never did), and each mutant its
`state`, with an outcome only when completed. Plain output says the run stopped early and why. It runs on Linux
and macOS, where every command it starts runs in a process group it owns;
on Windows it fails with `fail-fast.platform`, exit 82, before any command
runs (#29). It refuses `--count`, which stays aggregate. Without it, runs
are exactly as before.

`mutation check` gives the verdict a run would give from the cached results
alone, running no test and no coverage command and writing nothing. Run
`mutation run` while working, and check in a commit hook,
`itos-cc mutation check --since <base> --fail-uncovered`: each function the
commits changed needs results for its code as committed. A function with no
entry in `.metrics/mutate/` is `mutation.missing`, one changed since its
entry is `mutation.stale` (a move is not a change), as is every function of
a file whose tests changed (below), and a fresh entry fails
on a recorded survivor, on a recorded flaky mutant as `mutation.flaky`, with
its outcomes and the fix to make its tests deterministic, or on an
uncovered mutant with `--fail-uncovered`; each exits 1. A mutant an entry records at a site its unchanged function no
longer holds, as when a newer itos-cc removes a mutation operator, is not in
the code: `mutation check` leaves it out of the verdict and the counts, and
the next `mutation run` drops it from the entry, reusing the rest; `mutation
check` notes how many it left out, a `left out` line naming the function,
and `left_out` in its `--json` entry, failing nothing. An
exception of such a mutant is stale, as `gone`. A snapshot whose source
file is gone is an orphan, judged by the file it records, so the snapshot
of a file outside the root is none while that file exists, nor is one
whose file git shows renamed to a file that exists: `mutation check`
names an orphan, in `--json` under
`orphans`, and fails nothing for it, and the next `mutation run` over its
directory removes it. It takes `mutation run`'s paths, `--changed`, and `--since`, and
`--json` gives each file's `functions` with their `state`: `fresh`, `stale`,
or `missing`.

For strict Go, Python, TypeScript, Kotlin and Dart coverage, `mutation check` additionally rejects
missing or stale per-function block or line evidence without running tests,
coverage, or list commands. Go evidence fingerprints module Go sources and
tests, module configuration, project config, configured support files,
producer options, and relevant Go build settings. Python evidence
fingerprints every Python file of the build root (the file's reaching tests,
their helpers and `conftest.py` files, and the code they import included),
its `pyproject.toml`, `setup.cfg`, `tox.ini`, `pytest.ini` and `.coveragerc`,
project config, configured support files, the producer and the interpreter
with its environment; a virtualenv, hidden directories and nested build roots
are left out. TypeScript evidence fingerprints every TypeScript and
JavaScript file of the package root (the nearest `package.json`), sources,
tests and Vitest, Jest or Vite configuration alike, its `package.json`,
lockfile, `tsconfig*.json` and JSON Babel, SWC, Vitest and Jest
configuration, project config, configured support files, the producer and
the Node environment; `node_modules`, hidden directories, nested packages
and the root's `dist`, `build`, `out` and `coverage` are left out. Under a
`pnpm-workspace.yaml`, the nearest from the package root up within the
project root, it fingerprints too the config files of that file's folder as
a package root's are named, its `.npmrc` and `.pnpmfile.cjs`, and the patch
files its `patchedDependencies` name. Kotlin
evidence fingerprints its whole build root, the nearest directory with a
`settings.gradle(.kts)`, else the module's, or the top of its Maven reactor:
every module's `.kt`, `.kts` and `.java` sources and tests, Gradle scripts
(`build.gradle(.kts)`, `settings.gradle(.kts)` and the `.gradle` scripts
they apply), `gradle.properties`, version catalogs, the wrapper's
`gradle-wrapper.properties`, every `pom.xml` and `.mvn`'s configuration,
project config, configured support files, the producer, whether Gradle runs
through its wrapper, and `JAVA_HOME`, `GRADLE_OPTS`, `MAVEN_OPTS` and
`JAVA_TOOL_OPTIONS`; each module's `build` and `target` outputs, other
hidden directories and nested Gradle builds (a directory with settings of
its own, other than `buildSrc` or a build the root's settings name) are left
out. Dart evidence fingerprints every Dart file of its package, or of a
member's whole pub workspace, generated Dart included, each `pubspec.yaml`,
`pubspec_overrides.yaml` and `dart_test.yaml` there, the root's
`pubspec.lock`, the nearest `.fvmrc`, project config, configured support
files, the producer, the `flutter` that runs, `FLUTTER_ROOT` and
`PUB_CACHE`; hidden folders, `.dart_tool` among them, `build/`, `coverage/`,
`integration_test/` and `test_driver/` beside a `pubspec.yaml`, a Flutter
app's platform folders and a nested package the workspace does not list are
left out. Project config is `itos-cc.yaml` as itos-cc reads it, every
setting counting but `mutation.exceptions`, so excepting a survivor, or
writing an `x-` key, a comment or another layout, leaves every language's
evidence fresh (decision 64); a file that is not there counts as an empty
one.
Evidence recorded before itos-cc read the file so reads stale once, until
a strict run measures it again. Raw profiles and reports cannot be stamped
with current hashes. `mutation sample` runs a few cached mutants
again, in CI say, and fails with `mutation.mismatch` when an outcome differs
from the one recorded, whichever way: a kill that now survives, or a
survivor now killed. Killed, timeout and over-limit agree. A mutant whose
outcome differs runs up to twice more; if one of those runs agrees with the
recording, its tests decide it differently with nothing changed (unseeded
randomness or timing), and it fails as `mutation.flaky` instead, its
`outcomes` listed in run order, its fix to make the tests deterministic.
`--repeat N` runs each sampled mutant N times, catching a flaky one whose
single run happens to agree: outcomes not all alike are `mutation.flaky`
whatever the recording says, and outcomes alike that disagree with it are
confirmed as above. It draws
`--count` mutants (20 by default) from the fresh entries of its selection,
only those that ran (killed, timeout, over-limit, or survived), so no
coverage runs; stale and missing
results are `mutation check`'s. The draw is seeded with the HEAD commit's
id, so a rerun of one commit samples the same mutants; `--seed` reproduces
another run's. It writes nothing, and takes `mutation check`'s paths,
`--changed`, and `--since`. Each outcome in a snapshot records the scope of
the tests that decided it, the file's own tests, `--all-tests`, or the
`--test-command` line, and keeps it when a later run reuses it, so `mutation
sample` re-runs each mutant in its own scope and a kill only the whole suite
makes is not read as a survivor. `--all-tests` or `--test-command` given to
it overrides the scope of every mutant. A mismatch carries the `scope` its
mutant ran with, and its fix re-runs the file in that scope: `itos-cc
mutation run --mutate-all` with `--all-tests` or `--test-command '<line>'`
where the scope was one of those.

For outcomes recorded with `--all-tests` or `--test-command`, in every
language, cached freshness also depends on every test file beneath the
source's build root and on the files matched by `mutation.tests.support`. The
build root is Go's nearest `go.mod` (every `_test.go` file, build-tagged ones
included); TypeScript's nearest `package.json`; Python's nearest
`pyproject.toml`, `setup.py` or `setup.cfg`; Kotlin's Gradle build root,
which holds `settings.gradle` or `settings.gradle.kts`, or else its Maven
module's `pom.xml`; and Dart's nearest `pubspec.yaml`. A Dart outcome
recorded with `--all-tests` depends only on the test files under its
package's `test/`, those `flutter test` runs with no path; one recorded with
`--test-command` depends on every Dart test file beneath its nearest
`pubspec.yaml`. Test files are those project discovery calls tests, so
`node_modules` and `.venv` are never read and `conftest.py` counts, and a
nested build root of the same language keeps its tests to itself. The
evidence is saved under `suite_evidence`; Go's older `go_evidence` reads the
same. Add feature files and other custom command inputs to those support
globs; arbitrary inputs are not inferred. `mutation check` and the graph
compare saved hashes only and never run tests or the list command. A plain
run retains the recorded scope and evidence when it reuses a broad-scope
outcome; a partial run keeps stale evidence for functions it does not judge.
Older broad-scope outcomes without this evidence, Go's or another
language's, rerun once.

An equivalent mutant changes no behaviour (a `0` set again before it is
ever read, say), so no test can kill it, and it would fail every run. `mutation except <file>:<line>:<column> --reason '…'` excepts it in
`itos-cc.yaml` at the project root, itos-cc's project settings, to commit
and review like the code. The site must be a survivor its fresh snapshot
records. The entry, under `mutation.exceptions`, holds the file, the
function, the function's hash, the site's `line_in_function` (counted from
the function's first line, so a move keeps it) and `column`, the `original`,
the `replacement`, the `reason`, and the site's `line_text`, its line less
the space around it; excepting a site again replaces it. Only the lines of
the entry written change, in block style, after the list's last entry or in
the place of the one it replaces, keeping the comment above it and its
`x-` keys, with their values and the comment lines directly above each,
after the keys itos-cc writes; every other
byte of the file, its other entries included, is kept, so the commit shows
only the exception. A survivor a counted run reports, such as the per-push
code proof's, is excepted from its identity, with no mutation run and no
snapshot: `mutation except
'board/board.go:example.com/fx/board#Count@4:6:b1a8f41702cd975f:35:<><=' --reason '…'`,
the identity copied whole from the survivor's `mutation.survived` problem,
whose message names it and whose fix spells out that command. Its file is
read from the project root, its function found by name and hash, so one that
only moved is still found, and its site by the key the identity ends with;
the entry is the one the site's except writes. To judge the survivor first,
`mutation show '<identity>'` says where it is and what it changes, with its line
before and after, writing nothing and needing no git, toolchain or snapshot.
A function that changed since,
or a file, function or site that is gone, is `exception.identity-stale`, exit
80, naming why; a fresh snapshot that records the mutant killed or uncovered
still refuses it:

```yaml
mutation:
  exceptions:
    - file: src/board.ts
      function: board.Board#count
      hash: 9c1f0e2a7b3d4c5e
      line_in_function: 2
      column: 13
      original: "0"
      replacement: "1"
      reason: c is set again before it is read
      line_text: let c = 0;
```

An excepted survivor fails nothing in `mutation run` and `mutation check`: it
is counted `excepted`, not `survived` (the summary shows `N excepted` only
where there is one; `--json` gives each file `excepted` and the mutant its
reason, its `outcome` still `survived`). It is reused without running, as a
kill is, while its function and the tests that import its file are
unchanged; `--mutate-all` runs it too. The entry no longer holds, and fails
as `mutation.exception-stale` (exit 1) with its `why`, when the mutant, run
again after its tests changed, is now `killed`; when its function `changed`
and still has a site of the entry's change, anywhere in it, and the mutant
is judged as if it had no entry; or when its function, or every site of its
change in it, is `gone`, as `--renew` calls them. With `--since`, only the judged functions' entries count. A
run or check of the whole project (no paths, no `--changed`, no `--since`),
and a `--since` run whose range deleted or renamed an entry's file, judge
the entries of files they do not select: when exactly one source they
select holds a function of the entry's name and hash, the entry has
`moved`, still excepts the mutant at its site there, and fails with
`new_file` naming the file to put in the entry; otherwise its file is
`gone`. An entry those judge whose file `exclude` leaves out is `excluded`.
`mutation except --prune`, run after `mutation run`, removes every entry
stale as `gone`, `killed` or `excluded`, which nothing can mend, judging
each entry as a check of the whole project does, and reports each removal
(`--json` lists them under `pruned`, each with its `why`). It keeps an entry
that `changed` or `moved`, for `--renew` or an edit to mend, and changes
only the removed entries' lines, with the comment lines directly above
each. The fix of an entry stale as `gone`, `killed` or `excluded` names it.
Only `mutation except` writes `itos-cc.yaml`, starting a file it creates
with `version: 1`. An
entry never excuses an uncovered mutant: that needs a test, not a reason, and
`mutation except` refuses an uncovered site on purpose, as
`exception.no-survivor`, its fix naming a test that runs the line, or routing
the branch through code a test already reaches, such as a helper the tests
call. An
`itos-cc.yaml` that cannot be read, one holding an anchor, an alias, a
merge key, a tag JSON does not have, a second document, a `version` it does
not read or a key it does not list, or an entry with no reason, is
`config.invalid`, exit 80, and nothing is written.

A change that leaves an excepted mutant the same, such as a rename, a
literal or comment edit, reformatting or a line added elsewhere in its
function, still makes the entry stale. `mutation except --renew`, run after
`mutation run`, carries such entries across: an entry is renewed when its
function, by name in its file (or, its file gone, by name and hash in one
other file), has fresh results holding exactly one site of its `original`
and `replacement` on a line whose text, spaces aside, is its `line_text`
(an entry without one, from before entries had it, matches the site at its
`line_in_function` and `column`, else the function's only site of that
change), and that mutant survived. The entry then names the function's
current hash, name, place and line text, and keeps its reason and comments,
and its `x-` keys after the keys itos-cc writes, as a replaced entry does;
`--renew` changes only the lines of the entries it renews. Each renewal is reported with its old and
new hash and the site, and each entry left stale stays
`mutation.exception-stale` with why: `killed`, `changed` (its line's text
changed), `gone`, `ambiguous`, `no-results` (no fresh results for its
function) or `uncovered`, exit 1. A setup step can so re-prove a project a
template rendered: `mutation run`, then `mutation except --renew`. The fix
`mutation run` and `mutation check` give an entry stale because its function
`changed` names `mutation except --renew` first, before excepting the mutant
again by hand. Excepting it at its site now re-points the entry when it is
the one stale entry of that file, function, `original` and `replacement`:
the entry is replaced, reported as `excepted again`, and keeps its reason
unless `--reason` gives another, so `--reason` may be left out then.

itos-cc 0.18.0 left comments out of a function's hash, so an entry written
before it for a function holding a comment reads stale though nothing
changed. `mutation except --rehash` carries such entries over, running
nothing, reading no snapshot and needing no toolchain: an entry that no
longer holds whose function, by name in its file, hashed as before 0.18.0,
has the entry's hash, with a site of its change at its place, takes the
function's hash now. Only that hash changes; the entry's other keys, its
`x-` keys and comments, and the file's quoting stay, and no `line_text` is
added. Each rehash is reported with its old and new hash and the site
(`--json` lists `rehashed` and `not_rehashed`), and each entry it cannot
match stays `mutation.exception-stale`, `changed` or `gone`, exit 1; it
looks in no other file. The fix `mutation run`, `mutation check` and
`--renew` give an entry it would carry over names it first. After upgrading
past 0.18.0: `mutation except --rehash`, then `mutation run` on what is
still stale, then `mutation except --renew`, then `mutation except --prune`.

Killed mutants are kept per function in `.metrics/mutate/`, so the day's
runs reuse the night's kills for code that has not changed. A run whose
every mutant is reused says `itos-cc: every mutant reused from
.metrics/mutate, none to run`; one whose selection holds no mutant at all
says `itos-cc: no mutations to test`. Each file's
snapshot also records, under `tests`, the SHA-256 of every test file that
reaches the file, by its path from the project root. In TypeScript, Python,
Kotlin and Dart those are the test files whose imports reach its module, directly
or through other modules of the project (Kotlin's same-package references
included, and in Dart `package:` and relative imports, exports, parts,
every target of a conditional import, and a pub workspace's sibling
members), as `vitest related` and `jest --findRelatedTests` select them.
A test also reaches what the test-support files it imports reach, such as a
helper under `tests/` or `__tests__/`, a Kotlin helper in `src/test` or a
Dart one under `test/`, which are in the set themselves, a Python test what
every `conftest.py` in its directory and those above it, up to its build
root, reaches, and a Dart test what the nearest `flutter_test_config.dart`
in its folder or above it, up to its package, reaches. In Dart the set holds
only what its own tests run: the test files under its package's `test/` and
the support files on their way, so a change under `integration_test/` or
`test_driver/` makes nothing stale. In
Go they are the test files of its package and of the packages that import
it, one hop: a Go test that reaches the package only through another package
is not in the set. That set is the same whichever command ran the mutants
(its own tests, `--all-tests`, or `--test-command`). When a test file is
added to it, changed, or removed, the kills it may have made no longer hold:
the file's mutants all run again, and `mutation check` calls its functions
stale and names the test files. A snapshot written before snapshots recorded
tests is stale too, and so, once, is one written when a TypeScript, Python or
Kotlin file's set held only the tests that import it directly, if a test
reaches it through another module. A test that runs the built binary is not
in the set, so changing it leaves the results as they were. Commit that
directory, and have the nightly job commit it back: CI starts from a fresh
checkout, and without it every night is a first run. This repository's own
nightly job, [`.github/workflows/nightly.yml`](.github/workflows/nightly.yml),
is written to run `itos-cc mutation run --report-only --no-annotate --json` at 09:00 UTC,
so a night whose only findings are survivors is green, and to commit
`.metrics/mutate/` back whether or not the job passes; copy them as a starting
point. The whole repository takes longer than one job may run, so it runs as a
matrix of jobs, each given its own group of paths, and fails when a package
or source is in no group. A last job puts every group's JSON report, `<group>.json`, into
one artifact, `mutation-reports`, and commits their results together. Each job
interrupts its run before the job's time limit, and mutation run keeps what it
finished, so a night with a group cut off commits that, under a subject that
says it is partial (T-46). This repository's
mutants are meant to be killed by its scenarios run in process, which its
[`itos-cc.yaml`](itos-cc.yaml) lists as `mutation.tests` (T-184): a mutant
its package's tests leave alive runs the scenarios that reach its line.
`cmd/itos-cc`'s `TestScenarios`, run with `-cover` under
`ITOS_CC_TEST_COVERDIR`, runs each scenario in a test binary of its own
that writes its coverage under `<that directory>/<scenario ID>`, as a
`go test -cover` binary writes only to its `-test.gocoverdir`
([docs/go.md](docs/go.md), Tests). The nightly runs without `--all-tests`,
so its survivors run them (T-46). Raw coverage under
`.metrics/coverage/` ignores itself and is never committed.

Results go to `.metrics/mutate/<file>.json`, and a summary comment is kept at
the end of each source file (`--no-annotate` turns it off): its counts, each
survivor, each flaky mutant, and each survivor `itos-cc.yaml` excepts,
counted and listed apart with its reason, whichever functions the run
judged. Each line names its
function, a method with its class (`Board#count`) and a function at the
file's top level by its bare name. A flaky mutant, one whose runs in this run disagreed with its
recording and then agreed, is recorded with `"flaky": true` and its
`"outcomes"` in run order, counts as neither killed nor survived, is
listed after the survivors as `flaky … : killed, survived`, and fails as
`mutation.flaky`; no exception takes it. It is never reused: the next run
judges it again, up to three times, and records it without the keys once
all three agree. A surviving
mutant, a flaky one, an uncovered one with `--fail-uncovered`, or tests
that fail before any mutant, exits 1. `--json` lists each file's `mutants` in site order,
each with the keys `mutation list` gives a site, its `outcome` (`killed`,
`survived`, `timeout` or `over-limit`, which count as killed, the latter
with its `limit`, or `uncovered`), and `reused`,
true when the outcome came from the snapshot without running, a flaky one
with `flaky` and its `outcomes`, the file counting them as `flaky`; with
`--since`, only the judged functions' mutants, and none for a file whose
baseline failed. Each file's `baseline` says whether this run ran its own
tests without any mutant: `passed` means they ran and passed in this run,
for it or for another file sharing its command (a Go package's files share
one), `failed` that they failed, and `not-run` that none ran, as for a file
whose mutants were all reused from its snapshot, which said `passed` before,
or one no test reaches. A script that checked for `passed` should accept
`not-run`, or check for `failed` instead.

#### mutation gaps

`mutation gaps [path ...] [--json]` judges the mutants of Go sources only by
the tests that own each one's function, never by the clock, and says what an
agent should do next about every gap. It is report-only like all mutation: it
exits 0 whatever the verdicts, and nonzero only for a usage or config error.
A source that is not Go is refused (`gaps.go-only`, exit 80), and a selection
of other languages as well; `mutation run` judges those. It writes nothing:
`mutation run`'s snapshots, the sources' summary comments and the checkout are
as they were. Its design and the wording of its next steps are borrowed from
oracle-gaps in [TanStack Oracles](https://github.com/TanStack/oracles) (MIT);
its notice is in `THIRD_PARTY_NOTICES`.

An owner is a test that runs the function: the scenarios `mutation.tests`
lists, by ID, first, and a Go unit test of the same package second. A
scenario owns a function when its own run, with `ITOS_CC_TEST_COVERDIR` set as
`mutation run` sets it (a harness that writes each scenario's coverage under
`<dir>/<ID>`), counts a block in it; the lines `mutation.tests` gives list and
run them, and its `whole` line, or else `run` with every ID, measures them
once, in `-covermode=count` (itos-cc adds `-cover`, `-covermode=count` and
`-coverpkg` for the packages of the judged files through `GOFLAGS`). A unit
test owns a function when, run alone with `-run '^TestX$'` and
`-covermode=count`, its profile counts a block in it. A function nothing owns
is `uncovered`, and its mutants run nothing.

A mutant runs only its owners: the scenarios by ID through `mutation.tests`'
`run` line, with `GOFLAGS` carrying `-json`, the count-mode profile and
`-overlay`, and the unit tests by `-run`, one `go test` for each package. The
overlay is a JSON file mapping the source to a mutated copy in a private
temporary folder, so the checkout is never written and nothing is copied.
`go test -cover` instruments the source as the disk holds it and ignores the
overlay, so a counting run goes through a `-toolexec` program, built once
from the Go toolchain's, that hands the cover tool the mutant's file; no other
tool is touched. Each set of owners first runs twice with no mutant. The work
of a run is the sum of the counters of its count-mode profile.

Only `killed` is a kill. One line a mutant, `file:line:column`, its verdict,
the change, the function and the owners, and for every verdict but `killed`
a next step, then one line that counts each verdict (`gaps: 2 killed, 1
survived, ...`):

| verdict | meaning | the next step says |
| --- | --- | --- |
| `killed` | an owning test fails | nothing: a kill |
| `survived` | every owning test passes, with work within the budget | add an assertion that tells the change from the original |
| `extra-work` | every owning test passes, and nothing they observe changed, but their work is above the budget | assert the result is reached without the extra work, or record why it is acceptable |
| `blocked` | an owning test fails with no mutant, in both baseline runs; the mutant is not judged | make that test pass, then check again |
| `crashed` | the code panicked where no test judged it | record the panic as an observation and assert what the input must give |
| `indeterminate` | go's own time limit cut a run, the mutant does not build, an owner is flaky (its result differs between its two baseline runs), or the mutant's result differs on its one rerun | make the owner deterministic, or bound the work |
| `timeout` | the backstop, 30 minutes of the clock, cut a run that never ended | bound the owners' run |
| `uncovered` | no test owns the function; nothing ran | add a test that runs it |

The work budget is the baseline work of the owners times a factor of 1: a
mutant whose owners all pass with their work above their baseline is
`extra-work`; at or below it is `survived`. Count-mode work repeats exactly
for a deterministic test, so the budget needs no allowance. A mutant that was
not cut by a clock or a build runs a second time, and one whose two results
differ is `indeterminate`. `--json` gives one object with `mutants`, each with
`verdict`, `file`, `line`, `column`, `original`, `replacement`, `function`,
`owning_tests`, `work_baseline`, `work_mutant` and `next_step`, and `summary`,
the count of each verdict.

### scrap

Finds the test cases of Vitest/Jest, pytest/unittest, Go `testing`
(including `t.Run` and table loops), JUnit/kotest, and flutter_test and
package:test (`test` and `testWidgets` calls, named under their `group`s,
and a test called in a loop as a table), and scores each one on
size (fixture text and case tables excluded), logic, mocking, and assertions (helpers that
assert count as assertions). Similar examples are clustered with dry's
fingerprints. Each file gets one action: `LEAVE_ALONE`, `AUTO_TABLE_DRIVE`,
`AUTO_REFACTOR`, `MANUAL_SPLIT`, or `REVIEW_FIRST`, plus ranked
recommendations with line ranges. Every run is compared with the previous
snapshot, so rerunning after a refactor says whether it helped.

### tests

`itos-cc tests` decides which tests a project's CI runs, so no project keeps
a planner script of its own. It is language-neutral: tests are Gherkin
scenarios, the `.feature` files under `features/` and their `@ID-...` tags,
and the `@smoke` tag, a commit's trailers and the diff of a range all
name those IDs. What differs by language, how its unit tests are named and
found, is one adapter each; the Go adapter, which reads `_test.go` files with
Go's parser and never runs `go`, is the first, picked when `go.mod` is at the
project root. Its settings are flags: `--features DIR` (default `features`)
and `--smoke-tag TAG` (default `@smoke`).

`itos-cc tests smoke check` holds the smoke set complete and live. The smoke
set is what a push's CI runs in place of every test, and it is marked where
the test lives, in no list. A scenario tagged `@smoke` is in it, with a
comment above the tag saying why if you like:

```gherkin
# the cart's central path
@smoke @ID-CART-01
Scenario: Adding an item
```

So is a Go test function whose doc comment holds the line `//itoscc:smoke`,
a directive like `//go:` or `//nolint:`, with no space after the slashes:

```go
// TestInvoiceTotal checks the sum every invoice rests on.
//itoscc:smoke
func TestInvoiceTotal(t *testing.T) {
```

It fails, naming each problem at once, when a feature file with a live
scenario (not `@wip`) has no live `@smoke` scenario (`smoke.missing`), or a
`@smoke` tag sits on a `@wip` scenario (`smoke.wip`). A project with no
feature file needs a `//itoscc:smoke` test in every package with a unit test.
`--json` prints the counts and the problems. There is no smoke file: itos-cc
reads no `smoke.yaml`. These problems fail the command where `checks.smoke` is
declared and `--report-only` is not given.

`itos-cc tests plan FROM TO [--shards N] [--timings FILE] [--prior-checks FILE]`
plans the tests a change runs, from git alone: the smoke set (every live
`@smoke` scenario, or the tag of `--smoke-tag`, and every Go test whose doc
comment holds the line `//itoscc:smoke`; no file lists it), plus the tests
FROM..TO selects. The `Scenarios:` and `Test: <package> <TestName>` trailers of
its commits name tests, and its diff (`git diff -U0`, read on TO's version of
each file) selects them: a scenario added or changed in a `.feature` file (any
line of it, its tags included); every live scenario of a file whose `Feature`
line or `Background` changed; every live scenario when a Go file of the feature
folder's package (the step definitions) changed, that package never being a unit
job; a `Test` function added or changed in a `_test.go` file; a package's tests
when a `_test.go` change falls outside any test function; and, for a changed
non-test Go file of package P, the tests of P and of every package that imports
it, directly or not, test imports included (`go list -test -deps`), which `--no-importers` turns off, so a pull request plans the smoke set and what its change names (`--full` ignores it, and `--json` says `"importers": false` when it is on). A `sources`
entry names what selected a test: `smoke`, `trailer <sha>` or `diff <path>`.
`itos-cc tests plan --full` plans the whole suite. The plan falls back to the
whole suite, with a reason each, when FROM is no commit git can read, a trailer
names a test it cannot read, an ID is no live scenario, or `go.mod`, `go.sum` or
a file under `.github/workflows/` changed. `--shards N` splits each
kind into N jobs, balanced by `--timings` (longest first, unknown tests at the
median) or by count. `--json` prints the jobs, each with its name, its
scenarios or tests and sources, its `command` (one shell line, run with
`bash -c`) and, for scenarios, the `report` file it writes. The scenario command is a template, set
under `tests.go.scenarios` of `itos-cc.yaml` (default `go test ./features
-godog.tags={tags} -godog.format=cucumber:{report}`; `{tags}` is the smoke tag and
the named IDs, `'@smoke,@ID-CART-07'`, and `{ids}` the IDs without `@`).
Pass `-json` to a job's `go test` in the job's shell, through a function that
wraps it: `go() { if [ "$1" = test ]; then shift; command go test -json "$@";
else command go "$@"; fi; }`. Never pass it through `GOFLAGS`, which reaches
every `go` a test starts (`go env` and `go build` take `-json` too). A flag no
other go command takes, such as `-count=1`, may go in `GOFLAGS`.

`--prior-checks FILE` leaves out the tests that already passed, so a caller can run
exactly the remaining checks. It reads the checks file `tests report --passed` writes
(below) and removes those unit tests and scenarios from the plan, whatever selected
them (smoke, the diff, a trailer, `--full`), before the jobs are balanced and their
commands are written. A package selected whole keeps its other tests, as `go test
-skip` for the ones that passed (the test's `except` in `--json`), and is no job when
every test of it passed; the smoke scenarios run by their IDs, not by the smoke tag,
once one of them is left out; a plan with nothing left has `"jobs": []`. A check the
plan does not select changes nothing, and a file with no checks is as no flag. A file
that is not there or is not a schema 1 checks file is `checks.invalid`.
This command does not know where a check passed: the caller matches each check to the
Git tree it ran on and to an equivalent environment (Go version, GOOS, GOARCH, cgo,
GOFLAGS, `go test` environment and timeout), and gives only the matching ones, as one
file in the same envelope. Static checks, a pull request's smoke validation and
the full CD run stay the caller's: CD simply omits the flag.

`itos-cc tests report [FILE|-]` reads a test run's report, `go test -json` or
a Cucumber JSON report (godog's, Cucumber.js's, behave's, Cucumber-JVM's),
told apart by its first character unless `--format go|cucumber` says. It
prints the log, the skipped tests with their reasons and a timings table,
slowest first. `--timings FILE` merges the run's times, in seconds, into a
timings file and keeps the other tests' times; the step summary, Markdown with
the counts, each failing and skipped test and the 10 slowest, is appended to
`$GITHUB_STEP_SUMMARY` when it is set, and to `--summary FILE`. `itos-cc tests
report --nightly-red JOB=FILE...` prints the issue body of a red nightly, a
`## JOB` section of failing tests for each job. It exits 0 when it read the
report, even with failing tests, and 80 when the input is unreadable or in an
unknown format. Run it in the module's checkout: without a `go.mod` in the
working directory, Go tests are keyed by import path, not the `./pkg` names the
plan uses, so no timing matches; it says so on stderr when it reads
`go test -json` with `--timings`.

`--passed FILE` writes the checks the run passed, the evidence for `tests plan
--prior-checks`: `{"schema":1,"checks":[{"kind":"unit","package":"./pkg","name":"TestA"},
{"kind":"scenario","id":"@ID-X-01"}]}`, replacing the file, for the one report read.
Run it in the checkout the tests ran in. A Go test is a check only as a top-level test
that ended in pass, by its `./` package from the module and its name: no package, no
subtest, no skip, failure or test that never ended. A scenario is a check by its `@ID`
tag only when every row of it passed: a plain scenario is one row, an outline one per
`Examples` row, counted in the checkout's live feature files (`--features DIR`, default
`features`) and told apart by their line in the report. A missing, skipped, failed or
repeated row, and an ID that is no live scenario there, is no check.

`itos-cc tests strategy` reports how a Go project follows the test strategy, and only
warns: no finding changes its exit code (`--report-only` is accepted and changes nothing).
It reads the project's own declarations and code, with no script or manifest of its own:

1. **Scenarios.** Which live example rows both drivers run, and which run only against the
   binary or only in process, from the `godog.TestSuite` tests (those `itos.yaml`'s scenario
   run names), the `@binary-only`, `@in-process-only` and `@wip` tags and a `Deferred` list.
   What a run was seen to do is shown apart from what the harness supports.
2. **Domain packages**, named by a `depguard` rule `domain...` in `.golangci.yml` or a folder
   named `domain`: stateful properties, plain ones or none.
3. **Ports**, the exported interfaces of domain and `port` packages: whether a `...Contract`
   function reaching each is run against the fake, the adapter, both or neither.
4. **Example tests with no doc comment.**
5. **Coverage** from one covered build, per package and in total: scenarios alone, which is
   all a floor judges, and every test. The scenarios run by `coverage.scenario_command`,
   `--scenario-command`, or the binary driver's `go test` with its `..._BINARY_DRIVER`
   variable set.
6. **Lines only example tests cover**, per package, file and line. An empty list marked
   `complete` is the proof that the package's unit tests can go. A sample, a failed run or a
   skipped example test marks it `partial`, and `unavailable` means nothing was compared.

`--scenarios REGEXP` and `--unit-run REGEXP` narrow the runs for a quick look, and label the
report a sample. It compares this system's build, and line level: statements only examples run
on a line another test reaches are not listed. `--json` and `--help` give the whole shape and
the other limits.

## The architecture viewer

`itos-cc serve` watches one or more repositories and publishes their
architecture over HTTP; `viewer/` is a web app (TypeScript, React,
React Flow, ELK) that draws it as a canvas you drill into: repositories →
directories → modules → functions. A release's binary carries the built
viewer and serves it at `/`, so it needs no clone, Node or `--ui`:

```bash
itos-cc serve . ../other-repo          # viewer and API on http://127.0.0.1:7070
```

A binary from `go install` or a checkout's `go build` carries no viewer, and its `/` says so:
build the viewer and pass it with `--ui`, which also replaces a release's own. `npm run dev` is
for working on the viewer.

```bash
(cd viewer && npm ci && npm run build) && itos-cc serve --ui viewer/dist .
cd viewer && npm ci && npm run dev     # viewer on http://localhost:5173, the API on :7070
```

The release builds `viewer/` once and copies `viewer/dist` into `server/ui`, which the binary
embeds (`//go:embed all:ui`; the folder holds only a `.gitignore` in the repository), before
building each archive's binary. The viewer adds about 1.9 MB to the binary (25.9 MB rather than
24.0 MB on Linux amd64, 8%; 0.6 MB, 9.5%, gzipped). To try a build with it from a checkout,
`cp -R viewer/dist/. server/ui/` before `go build`, and `git clean -fdX server/ui` after.

- A module is a file in TypeScript, Python, Kotlin, Dart and Blood, and a
  package in Go.
  Directories with a single child collapse into one box, so a deep
  `src/main/kotlin/com/acme` tree is one click, not five.
- Solid arrows are imports, rolled up to the boxes on the current level;
  boxes sit above what they depend on. Arrows in a dependency cycle are red at
  every level. Kotlin dependencies within a package count even without an
  import, as do the names a Blood file uses, which has no imports, and Python's `importlib.import_module("x")` counts as an import.
- Dashed arrows are HTTP: a request (`fetch`, `EventSource`, axios,
  `requests`, `httpx`, `http.Get`, RestTemplate, WebClient, Ktor client)
  whose path matches a route another module serves (`net/http`, chi, gin,
  echo, Express, Fastify, Hono, Flask, FastAPI, Spring, Ktor). Matching runs
  across every repository served together, so a frontend in one repository
  points at the service it calls in another. Requests whose path is all
  parameters, such as `${base}/${path}`, are too vague to place and are
  skipped.
- Box color runs from red to green and combines CRAP with the mutation
  score; grey means not measured yet. A module is as risky as its worst
  function. A directory or repository is graded by the share of its functions
  that are risky, and by its overall kill rate, so one bad file does not
  paint a whole system red. The bar under each box splits its functions into
  risky, worth a look, low risk, and unmeasured. `mut 100% · 6/53` means every
  mutant run was killed, in the 6 of 53 functions mutation-tested so far.
- TypeScript imports through `tsconfig.json` aliases (`paths`, `baseUrl`,
  `extends`, and Vite-style `references`) resolve to project files.
- Saving a file updates complexity, dependencies, and CRAP (live complexity
  with the last measured coverage) within a second. Rerunning `crap`,
  `mutation run`, or `dry` updates their numbers. A function's mutation
  results are marked stale exactly when `mutation check` calls them stale,
  by check's own rule: the function was edited, or a test file that imports
  its file changed, since its last mutation run; they lack one of its
  sites; or a `mutation run --since` kept them marked stale.
- Click a box for its functions, a function for its source, an arrow for the
  imports behind it. Double-click or Enter opens a box; Esc goes up.

API: `GET /api/graph` (JSON), `GET /api/events` (server-sent events carrying
the graph version), `GET /api/source?repo=&file=` (only files in the graph).
The server listens on localhost only.

`itos-cc graph` writes the same graph, field for field, as
`.metrics/graph.json`, so a viewer or web app reads a file and asks itos-cc
nothing (ADR-0060). It reads the whole project, whatever `exclude` says;
its repository node is named by the git remote origin's repository name
(the last segment of origin's URL, without `.git`), or the folder's without
a remote, so a clone and CI agree; and its `"version"` is the snapshot
format's, 1. The file is sorted and holds no time, so an unchanged project
writes it byte for byte again. `--json` prints the counts it holds:
`"repositories"`, `"modules"`, `"functions"` and `"edges"`, and the lists
below that are not empty.

With `graph.levels`, the report also names the modules no level holds, by id,
and the levels that hold no file, in the order declared, one that earlier
levels shadow entirely included. `graph.json`, `/api/graph` and `--json` hold
them as `"unassigned_modules"` and `"empty_levels"`, each left out when empty.
A level holds a file it is the first to match, whether or not that file places
its module.

Declared levels are held. Those two, and an edge against the levels, are
findings, and any finding makes `itos-cc graph` exit 1 with the problem
`graph.violations`, after the snapshot and the whole report are written.
`--report-only` reports the same findings and succeeds. Without
`graph.levels` or a baseline, `graph` only measures, and succeeds.

The report also lists the import cycles: each group of at least two modules
that each reach the others through imports, its members by id, and the
imports to cut, `cut: from -> to` meaning every import of `to` in `from`.
`graph.json`, `/api/graph` and `--json` hold them as `"cycles"`, each
`{"modules", "cuts": [{"from", "to"}]}`, left out when there is none. Within
a group, imports are kept in ascending (from, to) order and one is cut when
keeping it would close a cycle among those already kept, so taking the cuts
out leaves no cycle; they are not promised to be the fewest. HTTP edges and
external dependencies make no cycle. Without `graph.baseline` a cycle is
measured only and fails nothing.

A project that already has cycles or dependencies against the levels can
refuse only new ones. Run `itos-cc graph --report-only`, copy
`.metrics/graph.json` to a file of your own such as `graph-base.json`, commit
it, and name it in `itos-cc.yaml`:

```yaml
graph:
  baseline: graph-base.json
```

`graph` reads it before writing its own file, never writes it, and ends its
report with what is new against it:

```
compared with graph-base.json
new import cycles: 1
  shop/u, shop/v
    cut: shop/v -> shop/u
new dependencies against the levels: 0
```

A cycle is new when an import between two of its modules was in no cycle in
the baseline, so removing an import or splitting a group is not. A dependency
against the levels is new when the baseline marked no edge of its two modules
and kind, so save the baseline with the levels declared. Modules are compared
without the repository's name, and import counts and level names change
nothing. Only new cycles and new dependencies against the levels then exit 1
for those rules; modules no level holds and levels that hold no file still do.
`--report-only` reports the same and succeeds. `--json` holds `"comparison"`,
`{"baseline", "new_cycles", "new_against_levels"}`; `graph.json` keeps every
finding and no comparison. A baseline that is no path from the project root,
is `.metrics/graph.json`, or is no readable version 1 graph is
`config.invalid`, exit 80, with nothing written. To accept what is new, save
the baseline again.

`graph.components` names the parts a project is made of, and which may
depend on which:

```yaml
graph:
  components:
    - name: shop/orders
      paths: ["internal/orders/**"]
      allow: [shop/money]
    - name: shop/money
      paths: ["internal/money/**"]
      allow: []
```

Each entry has a unique `name`, `paths` (globs as `graph.levels` takes them)
and, optionally, `allow`: without it the component may depend on any other,
with `[]` only on itself. A module belongs to the first component matching its
first matched file, whatever its level; a module none matches stays in the
graph, in no component. The name is only a label and moves no directory. The
report lists the components and each dependency between two, imports and HTTP
edges together, once each:

```
components: 2
  shop/orders: shop/internal/orders
  shop/money: shop/internal/money
dependencies between components: 1
  shop/money -> shop/orders (against policy)
```

`graph.json`, `/api/graph` and `--json` hold them as `"components"`, each
`{"name", "modules", "depends_on"}`, and those `allow` leaves out as
`"against_components"`, each `{"from", "to"}`. One against policy is a finding:
`graph` exits 1 with `graph.violations` after writing everything, with or
without `graph.baseline`, which does not compare components;
`--report-only` reports the same and succeeds.

Both say where each module sits and which matter most. A module node holds
`"layer"`, computed from the import and HTTP edges: 0 for a module that
depends on no other, else one above its deepest direct dependency, the
modules of a cycle sharing one. Beside it, `"level"` is the name of the
module's level in `itos-cc.yaml`'s `graph.levels`, or `null`; without that
key every module's is `null` and no edge is marked `against_levels`.
`"rankings"` lists every module by `"fan_in"` (the modules that depend on it
directly), `"fan_out"` (those it depends on directly), `"blast_radius"` (the
modules that depend on it, directly or through others) and
`"dependency_cone"` (those it depends on, directly or through others), each
`{"id", "count"}`, the largest first and ties by id. Layers and rankings are
measurements: they fail nothing.

To read the modules that matter most without the file, `--rankings` ends the
report with the first five of each ranking, fewer when fewer exist, and
`--json` then holds those shortened lists as `"rankings"`. It cannot be used
with `--show-file`, which reports one file alone.

To ask what one file is held to before changing it, give its path from the
project root:

```
$ itos-cc graph --show-file internal/orders/price.go
internal/orders/price.go
  module: shop/internal/orders
  layer: 1
  level: domain
  component: orders
  may depend on levels: policy, domain
  may depend on components: orders, money
  dependencies: shop/internal/money
  dependents: shop/cmd/shop
  all dependents: shop/cmd/shop
```

The graph is still written whole. A file of a module takes the module's level
and component. A module may depend on its own level and those listed above it,
on its own component and those its `allow` names, and on any unlevelled
module; `any` means no limit. A path no graphed source is at, such as a file
not written yet, has no module and takes the level and component it matches.
Only that file's findings fail: no level holding it when levels are declared,
and its module's own dependencies against the levels or the `allow`, listed
below the report. With `graph.baseline` the report ends with the new import
cycles its module is in and its own new dependencies against the levels, and
only those fail for their rules. `--report-only` shows the same and succeeds.
`--json` holds the report under `"file"`, with the counts and without the
whole project's lists, a `null` allowed list meaning no limit.

## .metrics

Every command writes a JSON snapshot under `.metrics/`: `crap.json`,
`dry.json`, `scrap.json`, `graph.json`, and `mutate/`. `.metrics/` sits at the project
root, the git top level of the working directory (outside a git repository,
the working directory), wherever a command runs, and every path a snapshot
records is relative to that root and slash-separated; paths on the command
line and in output stay relative to the working directory. Commit them: a clone then has the
numbers without rerunning, and mutation results are shared, so nobody reruns
mutants that are already killed. Snapshots carry no timestamps and are
sorted, so an unchanged result is an unchanged file. Raw coverage reports go
to `.metrics/coverage/`, which ignores itself.

## Layout

The Go code is laid out as [decision 29](docs/decisions/) says: shared domains behind ports,
adapters apart from them, and thin slices named for their commands. [docs/go.md](docs/go.md)
describes each package and the import rules `.golangci.yml` holds them to.

| Package | Role |
| --- | --- |
| `cmd/itos-cc` | The command line: `main`, the one kong model of every command, and the wiring of each slice to the adapters, which `tools/bin/assemble` writes into `commands_gen.go` from each slice's declaration |
| `internal/cli` | The UI every command shares: reading the command line, help, problems and exit codes |
| `internal/slices/units`, `internal/slices/dry`, `internal/slices/scrap`, `internal/slices/crap`, `internal/slices/version`, `internal/slices/mutation`, `internal/slices/graph` | The commands' slices, each under `internal/slices` (T-86), a slice's own domain in its `domain` subpackage (`internal/slices/dry/domain`, which finds duplicates, `internal/slices/scrap/domain`, which measures test code's structure, and `internal/slices/crap/domain`, which scores functions by CRAP, and `internal/slices/mutation/domain`, which owns mutation sites, results and their judgment); `internal/slices/graph` builds the architecture graph, its dependencies resolved by `internal/imports`, reaching mutation's judgment through a port of its own (T-208); `serve` alone stays on its legacy handler in `cmd/itos-cc` |
| `internal/slices/hot`, with `domain` and `adapters/git` | The hot command's slice: its own domain, which ranks the files and pairs of a history's changes and measures their overlap, over a `History` port, and the Git adapter of that port |
| `internal/slices/tests`, with `domain`, `adapters/files` and `adapters/golang` | The tests group's slice: its own language-neutral domain (feature files, the smoke set and its check, the `Files` and `Language` ports), the disk adapter of `Files` and the Go adapter of `Language` |
| `internal/selection`, `internal/lang`, `internal/snapshot`, `internal/coverage` | The shared domains, each reaching outside only through its ports |
| `internal/workdir`, `internal/metricsdir`, `internal/coveragetools` | The adapters implementing those ports, `internal/metricsdir` holding the library of the snapshot files beside its `Store` |
| `internal/slices/mutation/adapters/testtools`, `internal/slices/mutation/adapters/testinputs`, `internal/slices/mutation/adapters/worktrees`, `internal/slices/mutation/adapters/githistory`, `internal/slices/mutation/adapters/importgraph`, `internal/slices/mutation/adapters/freshenv`, `internal/slices/mutation/adapters/snapshots`, `internal/slices/mutation/adapters/exceptions`, `internal/slices/mutation/adapters/sources`, `internal/slices/mutation/adapters/settings` | A slice's own adapters, each under `internal/slices/<command>/adapters/<name>` with a rule of its own: the mutation slice's tools, its inputs' fingerprints, its workers, its committed history, its import reach over `internal/imports`, its counted fresh environments, its snapshot codec, its itos-cc.yaml exceptions writer, its source edits, and its settings, reading `itos-cc.yaml` for every command |
| `internal/processes` | The process-ownership engine: the commands mutation and crap run, each in a process group it owns, killed and joined when it ends (ADR-0021) |
| `internal/imports` | The import-resolution engine: each language's imports resolved into dependencies between modules, and the tests that reach each source, for the graph and the mutation slice's import reach |
| `internal/project` | The project and git history engine: finding source and test files, what git says changed, and the disk lang's port asks: reading and parsing a file (`ParseFile`) and finding a project marker above it (`FindUp`) |
| `internal/covrun` | The coverage runner: running each language's coverage tools, their process groups and run folders, and reading LCOV, Go profiles, and JaCoCo |
| `server` | The architecture graph's live HTTP API and the viewer a release embeds, over a builder of its own that cmd binds to the graph slice's |
| `internal/version`, `internal/release` | The build's version, the one source the `version` command prints through cmd, and the library of the release tools in `tools/bin` |
| `features` | The scenarios and their steps, each file of steps declaring its feature file, listed in `steps_gen.go` by `tools/bin/assemble` ([features/README.md](features/README.md)) |
| `viewer/` | The web viewer, a separate npm project |

Adding a language means one file in `internal/lang/` (grammar, units, decisions,
syntax, mutation rules), test-framework rules in `internal/slices/scrap/domain/`, a
coverage plan in `internal/covrun/`, an import resolver in `internal/imports/`, and the mutation
slice's commands, workers and evidence. [docs/architecture.md](docs/architecture.md)'s "Adding
a language" lists each place, with Dart as the worked example.

## Working here

The repository is adopted from the template
[go-template-itos](https://github.com/donvargax/go-template-itos) (stack go, feature cli;
`.itos-template.yaml` records the release), so `itos-template update` can bring its later
releases. Read [AGENTS.md](AGENTS.md) for the project's rules. [docs/CLI.md](docs/CLI.md) holds
the command line's contract and rules, [docs/engineering.md](docs/engineering.md) the shared
engineering rules, [docs/go.md](docs/go.md) Go's, [docs/architecture.md](docs/architecture.md)
the layer boundaries, [docs/security.md](docs/security.md) the trust boundaries,
[docs/upgrading.md](docs/upgrading.md) how to move dependency pins,
[docs/CONFIG.md](docs/CONFIG.md) the rules for a configuration file the project owns,
[features/README.md](features/README.md) the scenarios, and
[docs/decisions/](docs/decisions/) its decision records. The code is laid out as decision 51
says, each command a slice under `internal/slices` over shared engines, as docs/go.md and
docs/architecture.md describe; `serve` alone keeps its legacy handler while it leaves for a web
app of its own. [docs/ownership.md](docs/ownership.md) says who owns each path, slice by slice,
and which paths are shared. The template's sample count app, kept as a reference while porting
(q-48), is gone (T-116).
[CONTRIBUTORS.md](CONTRIBUTORS.md) records where the harvested infrastructure came from. `itos go`
coordinates the work; an implementing agent uses `itos guide work`.

### Hooks

A clone runs four hooks, each declared in its own `.git/config`, so a fresh clone has none until
it declares them, and every worktree of the clone runs what the clone declares. `itos hook
install` declares itos's own, `commit-msg` and `pre-push`. The project's `pre-commit` hook,
[`tools/hooks/pre-commit`](tools/hooks/pre-commit), runs gofmt over the staged version of each Go
file a commit adds, copies, modifies or renames, and names each one gofmt would change. It reads
the index, not the working tree, so it refuses an unformatted staged file whose working copy was
fixed later and accepts a formatted one with unstaged edits beside it. It formats nothing, stages
nothing and skips deleted files; a commit with no staged Go file, prose alone for one, runs no
gofmt. It needs `gofmt` on `PATH`, the Go toolchain's.

The project's `pre-push` hook, [`tools/hooks/pre-push`](tools/hooks/pre-push), runs after
itos's and refuses the push, with vet's output, when `go vet ./...` fails on the working tree:
vet compiles every package and its tests. `itos push` rebases onto the upstream and refuses
tracked changes, so the working tree is the rebased HEAD about to land, and the hook catches two
pushes that each compiled alone but clash together, two files of one package declaring the same
name, before main stops compiling (T-177). It needs `go` on `PATH`, and costs a fraction of a
second with the build cache warm, some seconds after a change to the module. golangci-lint and
the tests stay in CI, so the hook stays that quick. Declare both hooks once in each clone, from
the top of the working tree:

```sh
git config hook.itos-cc-pre-commit.event pre-commit
git config hook.itos-cc-pre-commit.command tools/hooks/pre-commit
git config hook.itos-cc-pre-push.event pre-push
git config hook.itos-cc-pre-push.command tools/hooks/pre-push
```

Check what the clone declares with `git config --get-regexp '^hook\.'`, which lists the four
lines above beside itos's four, `git hook list pre-commit`, which names `tools/hooks/pre-commit`,
and `git hook list pre-push`, which names itos's hook and then `tools/hooks/pre-push`.
`tools/bin/pre-commit-check` proves the first hook itself: it declares it the same way in a
temporary repository of its own and makes real commits there, accepted and refused (T-120).
`go run ./tools/bin/pre-push-check` proves the second: two clones of a local bare remote declare
it, one pushes a helper, the other's helper of the same name compiles alone and is refused once
rebased, with vet's message, and accepted once renamed. Neither proves another clone has
declared them; that clone's `git config` does.

The template, go-template-itos v0.2.0, brought `tools/hooks/pre-commit` running the pinned
golangci-lint and the networked govulncheck over the whole module on every commit that staged
code. This project's version is the staged gofmt check above instead: a commit pays only for the
files it stages, and needs no network. The template's two checks, and gofmt over every tracked Go
file, are steps of `itos.yaml`'s CI plan, which `ci.yml` and `cd.yml` run on every push that
touches code ([docs/go.md](docs/go.md), Quality checks); none was moved or turned off.

## CI

Every push to `main` starts two workflows side by side, as two separate runs, and a pull request
starts `ci.yml` alone, so its checks come back fast and everything on every system waits for
`main` (T-257; [decision 48](docs/decisions/0048-ci-is-a-fast-linux-push-gate-and-cd-runs-the-full-suite-on-every-system-and-cuts-the-release.md)):

- [`ci.yml`](.github/workflows/ci.yml) is the push gate, the run `itos push`, `itos ci watch` and
  `itos work done` wait on. It runs on Linux alone and ends in a few minutes: the commit rules
  and `itos.yaml`'s plan (`itos ci run`, whose one scenario run takes the smoke set and the
  scenarios the push's range names through both drivers), and the Go tests of every package,
  the in-process driver's whole suite among them. It cuts no release.
- [`cd.yml`](.github/workflows/cd.yml) runs on pushes to `main` only, never on a pull request, and
  runs everything: the same commit rules and plan, every
  Go test on Linux, macOS and Windows, every scenario through both drivers, the native mutation
  and snapshot scenario runs, the tests that need the real TypeScript, Python and Kotlin
  tools, and, in its `dart` job on Linux alone, the Dart scenarios with the Flutter the root
  `.fvmrc` pins. On a push to `main`, once all of them pass, it cuts the release
  ([`release.yml`](.github/workflows/release.yml)). It is the only workflow that does, so a
  green `ci.yml` alone never publishes.

The scenarios run through two drivers: in process against the ports' fakes, and against the built
binary. The binary driver runs only where it is opted into
([decision 52](docs/decisions/0052-local-runs-hold-the-scenarios-in-process-against-the-fakes-and-the-built-binary-runs-them-in-ci-and-cd.md)):
every workflow sets `ITOS_CC_FEATURES_BINARY_DRIVER=1`, so the binary runs every scenario in CI
and CD as above. A local `go test ./...` or `itos tests smoke run scenario` runs the scenarios in
process alone, as in-memory end-to-end tests, and `TestFeatures` logs that the binary driver ran
nothing; set `ITOS_CC_FEATURES_BINARY_DRIVER=1` to run it, as an agent working on a
`@binary-only` scenario does ([features/README.md](features/README.md)).

A push whose range touches only prose runs no tests in either workflow and cuts nothing; with no
green run to start from, both run everything. A green `ci.yml` no longer means every test
passed: itos watches `ci.yml` alone until [itos#84](https://github.com/donvargax/itos/issues/84)
lets it watch a second workflow, so the coordinator watches each `cd.yml` run with
`gh run watch <id>` in the background and hands a red one to a fresh agent as repair work, ahead
of new items.

Renovate lands each update on `main` through a pull request of its own
([`.github/renovate.json5`](.github/renovate.json5)). Neither workflow runs on a push to a
`renovate/` branch, so Renovate opens the pull request as soon as it makes the branch, once the
release's 7-day wait is over, and `ci.yml` runs on it. When `main` moves on, Renovate rebases
the branch and the checks run again. Renovate merges the pull request once every check on its head
is green, which is `ci.yml`'s alone (`cd.yml` runs after the merge, on `main`), with GitHub's rebase merge, so the commit
lands on `main` with the message Renovate wrote and its `Task:` footer alone in the last
paragraph. The repository does not allow GitHub's auto-merge, so Renovate's own run does the merge:
an update lands at the first run of the Renovate workflow in donvargax/github-admin after its
checks pass, hourly on Mondays and every four hours the rest of the week.

A push whose range touches Go or the viewer's TypeScript runs `itos.yaml`'s code proof in both
ci jobs, one fresh mutation site of its changed code judged by the itos-cc built from the pushed
tree (T-187), which logs what it judged, as `Code proof summary: judged=1; unit=mutant; …`, or
that it has no summary when the range holds no site; `cd.yml`'s sample job re-runs ten recorded
mutation results on every push that is not prose alone (T-188); and
[`nightly.yml`](.github/workflows/nightly.yml), the nightly mutation run, judges the whole
repository in parallel groups and commits `.metrics/mutate/`, while its snapshots job runs `itos-cc crap`, `dry` and
`scrap` over the whole repository and commits `.metrics/crap.json`, `.metrics/dry.json` and
`.metrics/scrap.json`, with no threshold, so `serve` has them in every clone (T-190).
CI's golangci-lint covers the whole module, `./...`.
[docs/go.md](docs/go.md) lists every configured check.

## License

[GNU Affero General Public License v3.0](LICENSE).
