# Upstream sources

itos-cc is a separate implementation of ideas from Robert C. Martin's tools (see the README). This
file records what each survey read, so the next one starts from these commits and reads only what
came after. A survey is read-only: it recommends, and the person decides before anything is ported.
Recommendations that are worth taking become ideas in `tasks/work-items.yaml`, named in each survey.

## Where the next survey starts

Last survey: 2026-12-23. Earlier surveys: 2026-12-03, 2026-10-21 (its SHAs are in the ideas it
added) and 2026-11-08 (left no record, so 2026-10-21 was the start of this one).

| Repository | Licence (its LICENSE file) | Read up to | Date |
| --- | --- | --- | --- |
| unclebob/crapper | 0BSD | `fdd0c01387e4211c74b23c2cdd11c06d90883838` | 2026-11-26 |
| unclebob/mutator | 0BSD | `264dc965fa79b60942018143e7e323b517635a69` | 2026-11-26 |
| unclebob/dryer | 0BSD | `ad371d460854b937039410d2c3889a4da94a753a` | 2026-11-25 |
| unclebob/scrap | none | `f793b28906d3c60e30b128e1ec08df6269a72b13` | 2026-03-17 |
| unclebob/clj-mutate | none | `cea397da5b10b27372e36b6764728c952058e802` | 2026-09-19 |
| unclebob/uml-viewer | none | `ad6c36d964ef4dab07623ab98122d72010ecb5a6` | 2026-11-10 |
| unclebob/agnesse | CPL 1.0 | `26854c97c2a4f9b92915052eefc0ec64ac351399` | 2026-12-20 |
| unclebob/Acceptance-Pipeline-Specification | none | `accaa33d503340c56513ef387258f8da929ba902` | 2026-06-12 |
| unclebob/negative-test-experiment | none | `faf9df06f381883349650de4f0037a77f5e297af` | 2026-08-17 |
| unclebob/swarm-forge | none | `f4f5fbcae0de6f7dcc26e82400334227647cfdb2` | 2026-09-04 |
| unclebob/bookwriter | 0BSD | `6cd6c7129069150046e59d2bdb1d66a9f2f95175` | 2026-12-19 |
| unclebob/family-and-friends-store | none | `c1a50087cc7c68b2a6698ddf6648d98ed00ddc95` | 2026-12-21 |
| unclebob/ub-mode | MIT | `3da62bf3fcfd2034de41f30d920d2739e566171f` | 2026-11-02 |
| unclebob/fitnesse | CPL 1.0 | `727f1180add2ad9b9b450699950714c309a78cee` | 2026-12-19 |

The 2026-10-21 survey read mutator `a5a0cb8` and clj-mutate `1256a01`.

## Survey of 2026-12-23

The person asked for Uncle Bob's repositories again and a wider search on how others measure and
hold the architecture of code that agents write, permissive licences only. Nothing was ported or
run; files were read through GitHub's API and one source archive.

### Uncle Bob since 2026-12-03

No repository of his is newer than 2026-12-03 (the newest, agnesse, was created on 2026-11-11).
crapper, mutator, dryer, scrap, clj-mutate, uml-viewer, Acceptance-Pipeline-Specification,
negative-test-experiment and swarm-forge have no new commits.

| Repository | What is new | Decision |
| --- | --- | --- |
| agnesse (CPL 1.0) | 35 commits: a mutant page type run with `?mutants`, stacked SetUp and TearDown, page caches | skip: CPL is not a permissive licence; nothing taken |
| fitnesse (CPL 1.0) | upstream maintenance | skip: CPL |
| family-and-friends-store (no licence) | a web store | skip: no licence |
| bookwriter (0BSD) | a writing application | skip: unrelated |
| ub-mode (MIT), first survey | an agent skill that tells an agent to hold CRAP below 10 and duplication below 0.8 and to run mutation, after making the code work | skip: agent instructions are itos's place (`itos guide`), not a measurement |

**Earlier takes came from repositories with no LICENSE file.** uml-viewer (the ideas
`component-policy` and `viewer-dependency-rule`, and `graph-dependency-rule`, built as slice-93) and
Acceptance-Pipeline-Specification (`mutation-gherkin-examples`, `dry-gherkin-steps`) state no
licence, and neither does scrap, which the README credits for ideas. The records describe ideas,
not copied code; whether that is enough under "permissive only" is the person's call. From this
survey on, a repository with no licence gives nothing.

### What `itos-cc graph` has, and lacks

It has the tree, import and HTTP edges, per-module CRAP, mutation and duplication, and, with
`graph.levels` in `itos-cc.yaml`, a mark on each edge from a higher level to a lower one, listed in
its report and drawn red in the viewer (slice-93). Cycles are found only by the viewer
(`viewer/src/model.ts`, `markCycles`): the command neither lists nor writes them. It computes no
layer, fan-in, fan-out or reach. It says nothing about modules that no level holds. It never fails
on any of this (slice-93's decision). This repository declares no `graph.levels`.

As a check of what rankings would show, computed by hand from this checkout's
`.metrics/graph.json`: 84 modules, 241 import edges between them, no cycles, eight layers by
longest dependency path; `internal/lang/port` is reached by 41 modules and `internal/lang` by 37.

### The two starting points

- **tantaman** ([post](https://x.com/tantaman/status/2135392044642365885)): "force it to generate a
  package graph where each package is in a layer and layers must never invert. Then we iterate till
  dependencies and layering make sense." The viewer the person described (23 packages in six
  layers, a cross-layer matrix, three rankings) was not found as a tool in
  [sqlite-mvcc](https://github.com/tantaman/sqlite-mvcc) (MIT, `34c25ca24f6be309c615e026c6cda5af14b68287`),
  and the post's thread could not be read, so what the rankings are is from the person's account.
  Take the method: `graph-rankings`.
- **tomography** (F-ONE-Group, MIT, `8e3d5222f510bb4c132f3beb3e66df3eadec6f0b`; Python and
  TypeScript): a declared map of modules with an allow list of imports each; `init` drafts it from
  the code as it is, for a person to cut down; import cycles are always errors; a file no module
  holds is an error; a baseline file of known errors that may only shrink; per-line exceptions that
  need a reason and fail when stale; `show <path>` says what a file, even one not written yet, is
  held to; its agent skill tells the agent to leave the map, the baseline and the exceptions alone.
  Its size and complexity limits fail nothing. The closest project to what this survey is about.

### The wider search

| Repository (licence, commit read) | What it has that itos-cc lacks | Decision |
| --- | --- | --- |
| import-linter (BSD-2-Clause, `93f7825752b4da23281100dd1dcafd990f3beb36`; Python) | layer contracts that can be `exhaustive` (every package must be in a layer), independence and acyclic-sibling contracts, a suggested set of edges to cut to break cycles | take: `graph-levels-gaps`, `graph-cycles` |
| tach (MIT, `7c27c8162f42e13cd961706abadab879be8e498a`; Python) | layers plus per-module `depends_on`, a report of one module's dependencies and users, unchecked modules | take, as evidence for `graph-show-file` and `component-policy` |
| dependency-cruiser (MIT, `7ba2a9362553a15c2c9ae4ded24b05229adbbf36`; JS/TS) | a known-violations baseline, `--reaches` (a module's transitive dependents), orphan rules, a rule against depending on a less stable module | take: `graph-rankings`, `graph-violations-ratchet`; skip the stability rule |
| go-arch-lint (MIT, `d67ad3eda5a6498d2b06d04bc7ce7690bb61e0a0`), arch-go (MIT, `6cb436f84fc8c3800ab9e4f014813c35e871b3d3`) | declared components with allow lists, Go | evidence for `component-policy` |
| deptrac (MIT, `51f6a91f850241daf258f0c3def610db55b40bc2`; PHP) | layers with a ruleset, uncovered dependencies reported, skipped violations listed | evidence for `graph-levels-gaps` and the ratchet |
| lakos (MIT, `d16eb0bd272d0776d7a826367a5db84070db8843`; Dart) | per-node in and out degree, transitive dependency count and instability; cumulative coupling scores for the whole graph | take the per-node counts (`graph-rankings`); skip the whole-graph scores, one number gives an agent nothing to change |
| goda (MIT, `b7bc747d8003d6619f66aed2027b9a8ff377cd9b`; Go) | queries over dependency sets (`reach`), what cutting a package would remove | the reach count is in `graph-rankings`; skip the query language |
| sentrux (MIT, `6f8ff3c14b0423e4b58f42d1813d4d5f7fdc1d11`) | ordered layers and boundaries, a baseline saved before an agent session and compared after, one 0-10000 quality score over MCP | the before-and-after comparison is `graph-violations-ratchet`; skip the single score and the MCP server |
| archfence (MIT, `cbd752db19f55ab54ff4693a65135f09ed1f3026`) | layer and package bans, cycles, fan-in, fan-out and instability | nothing beyond the above |
| ArchUnit (Apache-2.0, `d13c80f336684e89264e581e4f7d4f0b9f17dfe6`), ArchUnitTS (MIT, `8c970d488abdab52f1cdef7990e5b79e72c9ff46`), konsist (Apache-2.0, `d292a43d7bc25b6558a692bd4bf8a8b2e4042cda`) | architecture rules written as tests | skip: a library inside each language's test suite is a per-language tool |
| ripwire (Apache-2.0, `b9ee0580714e0645477d9a9c389dfd5e1c6c5d76`), codegraph (MIT, `6b9839fe13e62d8ea2836f49dbd043b0ef05b398`), code-review-graph (MIT, `b4e03b7244b1e0d3098f784b2e1ddc8b81666423`) | call graphs that tell an agent what a change can break and which tests reach it; ripwire reports only what got worse | skip: code search for agents; `itos-cc tests` and the graph's module reach cover what is ours |
| codeindex (Apache-2.0, `b5682abc6d334eed80da54124a84caa65610f63c`) | a blast score per file: direct dependents plus half the transitive ones | the counts are in `graph-rankings`; skip the weighting |
| Yggdrasil (MIT, `45d1a51cc6167c0a088382ea0e77f37093eb17c6`), living-architecture (MIT, `42be47027778aeb60a6c185c277831a05c05e612`), birdview (MIT, `5dfc2d31b98a30491207a606f89ea790e80eec69`) | rules and principles in prose or a model beside the code, checked or reviewed by an agent | skip: not measurements |
| emerge (MIT, `9823c45b5a110326710e0c76f74c31e56fc710f1`) | fan-in and fan-out, module clustering, a browser view | nothing beyond the above |

The cycle-cutting suggestion comes from import-linter's graph library, grimp (BSD-2-Clause,
`058037822cd84a2a2ea0cd1fe611348263c30121`).

Skipped for licence, nothing taken: GitNexus (`e33f7ab00a4386154ed3f86dd48dcb0c8ed82d8d`, PolyForm
Noncommercial), code-maat (`50537abb8dffa1b1ba4e91a605ee5c558c01b224`, no LICENSE file),
cargo-modules (`8c0252fb5a2eb7e6908ad92743a71a2673c38e87`, MPL-2.0), skott
(`47e7598fd2d55f4793aaafa08300d8112ca5b844`, no LICENSE file at its root, MIT only in
`packages/skott/LICENSE`).

### For anti-slop, not for here

These are per-file or per-import rules a linter can hold (ADR-0070), for the chief to file on
anti-slop: file, class and function name patterns per folder; a cap on exported classes and
functions per file (tomography's `shape`); files that must not exist, each with its reason; and
third-party packages a folder may not import (tomography's `external_deny`, `tach check-external`;
golangci-lint's depguard already does this for Go).

### For the `viewer-dependency-rule` task

- **It is already built.** slice-93 (`7c408cc8`) gives the viewer the red edge
  (`viewer/src/styles.css`, `.react-flow__edge.against`), the two levels in the edge's tooltip
  (`RoutedEdge.tsx`) and side panel (`SidePanel.tsx`), and a legend entry. Its open question, which
  direction counts as higher, is answered by `graph.levels`, listed highest first.
- What is left, if anything: cycles and against-level edges share one red and one legend swatch, so
  they look the same until hovered; a box does not show its level; with no `graph.levels` (as
  here) nothing is marked and nothing says so.
- Do not rest its spec on uml-viewer, which has no licence. The same ordered layers, higher may
  import lower only, are in tach's layers (MIT) and import-linter's layers contract (BSD-2-Clause).

### The layer recommendation

Keep the declared levels as the rule, and add derived layers as a measurement. A layer computed
from the dependencies (longest path) cannot invert unless there is a cycle, so it proves nothing
alone; its use is to show an agent and a person where each module sits, to draft `graph.levels`,
and to make a module that sinks or climbs between two runs visible. Declare the levels, list what
no level holds, list cycles, and only then decide whether a new violation should fail a check.

### Ideas added

`graph-cycles`, `graph-rankings`, `graph-levels-gaps`, `graph-show-file`,
`graph-violations-ratchet`; notes on `component-policy` and `viewer-dependency-rule`. None starts
without the person's go.

## Survey of 2026-12-03

### Language coverage

Upstream now covers Clojure, Java, Go, TypeScript, Rust, Python and, since 2026-11-25, Swift.
itos-cc covers TypeScript/JavaScript, Python, Kotlin, Dart and Go. The gaps are Java (already the
idea `java-support`), Rust and Swift. Recommendation: skip Rust and Swift until a project that
needs them asks; Java stays as it is.

### The four sources

Since 2026-10-21 crapper, mutator and dryer changed almost only for Swift. scrap and clj-mutate
have no new work (scrap none; clj-mutate two commits since `1256a01`, both about snapshot
bookkeeping for differential runs: `c8c0eed`, `cea397d`). Skipped: itos-cc keeps its own snapshots.

| Source | Change | In itos-cc | Recommendation |
| --- | --- | --- | --- |
| crapper `10c4e43`..`25d6812` (11-25/26) | Swift function CRAP, SwiftPM and Xcode coverage via llvm-cov | No Swift | skip |
| crapper `c757ec7` (11-10), mutator `830ec7e` | Go coverage found by module import path, so a nested module whose name differs from its folder is not scored 0% | `internal/coverage/coverage.go` matches a profile path by its longest tail under the project, then by unique shared tail; it fails only when two files tie (same name, same tail) | skip; revisit if a tie is ever seen |
| crapper `6fd92c4` (10-21) | Python coverage for top-level modules | Not checked against a top-level Python module; the shared tail matcher is the likely cover | skip; check if a Python project scores 0% |
| mutator `b521594`..`4fea247` (11-24/26) | Swift mutation sites, workers, Xcode asset catalogs | No Swift | skip |
| mutator `4fea247` (11-26) | A worker that fails on the unmutated copy is not counted as a kill; the run stops like a failed baseline | The pool's `InProject` run reruns a failed worker baseline in the project, so a worker that cannot run is not a kill | already there |
| mutator `0136cf5` (11-24) | Skip test directories only at the root or under `src/test`, so production fixtures named `test` are mutated | itos-cc skips `testdata` at any depth and recognises test files by file name, not by a `test` folder | already there (different rule, same fix) |
| mutator `29afb42` (11-18) | Retry worker cleanup when Gradle writes after the client exits | Worker cleanup is owned by the pool and runs on a done context (`Close`) | skip; revisit if a Gradle run leaves copies behind |
| dryer `a37f7d1`..`4cef423` (11-25) | Swift comparison, normalisation and test-file skipping | No Swift | skip |

### The newer repositories

- **agnesse** (FitNesse fork for agents: Markdown pages with Slim tables, JSON results, MCP).
  Java and Slim fixtures, a wiki as the test store. itos-cc's acceptance tests are Gherkin files
  in git, which already is a page-per-example store the agent edits and reads. Nothing to take
  except the shape of its run result (one JSON document per run, colours as pass, fail, ignored),
  which `tests report` (slice-87) already covers. Skip.
- **Acceptance-Pipeline-Specification** (feature file, JSON IR, generated entry points, example-value
  mutation). Closest to the tests work. For slices 85-87: its split between a neutral core and
  per-project adapters is the shape slice-86 already has, and its generator metadata with an
  implementation hash (a stale generated test is detected by hash, not by date) is worth a look
  when the adapters are written. Two parts are worth taking as new ideas: mutating the values in
  Gherkin `Examples` tables and running the scenarios to see whether they fail
  (`mutation-gherkin-examples`), and a report of repeated, near-duplicate and possibly synonymous
  step text in feature files (`dry-gherkin-steps`, next to `scrap-gherkin`). Take both.
- **uml-viewer** (Quil UML viewer fed by crap4clj and clj-mutate snapshots). It added a Go scanner
  on 2026-11-10; its metrics join by namespace and function name, as itos-cc's graph does. Worth
  taking: it paints a dependency red when it points from a higher level to a lower one (the
  Dependency Rule), so a layering mistake shows on the graph (`graph-dependency-rule`). Its
  what-if proposals and the agent link are not worth taking now.
- **negative-test-experiment** (eight Hunt the Wumpus runs: three-laws TDD, test-last, one function
  then test, or no tests, each with CRAP off or on, then mutation to grow a second suite). Findings:
  CRAP at 4 or below mostly splits functions and adds tests without changing behaviour; a project
  with no tests passed acceptance anyway, so acceptance alone does not judge the unit tests;
  mutation still found survivors in every run. It supports running crap and mutation together
  and gives nothing to build. Skip.
- **swarm-forge** (agents in git worktrees and tmux sessions, handoffs by commit, a dashboard).
  Orchestration, outside what itos-cc measures. One rule to remember: it asks to split a module that
  mixes jobs, not to chase a mutation-site count. Skip.

### Ideas added

`mutation-gherkin-examples`, `dry-gherkin-steps`, `graph-dependency-rule`.
