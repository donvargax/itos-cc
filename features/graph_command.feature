# slice-56, graph-snapshot's second item (q-86, q-95, ADR-0060; the person
# 2026-10-24): itos-cc graph writes the architecture graph, what serve's
# /api/graph returns today, as .metrics/graph.json through the snapshot
# store, so a viewer or web app reads files alone. Decided:
# 1. The command is graph, a vertical slice in internal/slices/graph
#    (ADR-0051). T-208's move of graph/ there lands in the same push, its
#    refactor commits first (assemble's gate refuses a slice folder that
#    declares no command, so the move cannot land alone; the coordinator's
#    call, 2026-10-24). Mutation freshness reaches graph through a port graph
#    owns, bound in cmd to a function the mutation slice exports, so
#    mutation check's rule stays mutation's.
# 2. The whole project, with no selection flags; exclude leaves nothing out
#    of the graph (README says so for serve today).
# 3. One project per file. The repository node is named by the git remote's
#    repository name (origin's URL, its last path segment without .git), the
#    folder's name when there is no remote, so a local clone and CI agree.
# 4. "version" is the snapshot format version, 1, not a rebuild counter. The
#    file is sorted and holds no time, so a rerun on unchanged input writes
#    it byte for byte as before. Its shape is otherwise /api/graph's, field
#    for field, so the viewer needs no type change.
# 5. --json prints one object with "schema": 1, "ok", and the counts
#    "repositories", "modules", "functions" and "edges", not the graph.
#    Exit 0 whatever the graph holds; config, environment and an unwritable
#    snapshot keep their usual exits.
# serve and the viewer are unchanged by this item (the viewer reading the
# file is parked with serve's rework, serve-static-on-kong). The nightly
# committing the file is graph-nightly. Before this item every scenario
# fails at its When: itos-cc has no graph command.
Feature: The architecture graph as a snapshot
  "What depends on what, and where is it risky?", written once to a file that
  any viewer can read without asking itos-cc.

  # smoke: the graph written as a snapshot, its repository, modules and import edge, the file a viewer reads
  @slice-56 @ID-GRAPH-41 @smoke
  Scenario: The graph is written as a snapshot
    Given a Go module with the packages app and app/store, app importing app/store
    When I run "itos-cc graph"
    Then the exit code is 0
    And .metrics/graph.json holds "version": 1, nodes and edges
    And in .metrics/graph.json the repository is a repo node, app and app/store are module nodes, and app imports app/store

  @slice-56 @ID-GRAPH-42
  Scenario: The repository node is named by the git remote's repository name
    Given a Go module with the packages app and app/store, app importing app/store
    And its git remote origin is "https://example.com/acme/shop.git" while its folder is named "checkout"
    When I run "itos-cc graph"
    Then in .metrics/graph.json the repo node is named "shop"

  @slice-56 @ID-GRAPH-43
  Scenario: A function's mutation state is mutation check's
    Given a Go module with the packages app and app/store, app importing app/store
    And .metrics/mutate holds a fresh snapshot for one function of app and a stale one for another
    When I run "itos-cc graph"
    Then each function in .metrics/graph.json is marked stale exactly when "itos-cc mutation check" calls it stale

  @slice-56 @ID-GRAPH-44
  Scenario: The graph sees every file, whatever exclude says
    Given a Go module with the packages app and app/store, app importing app/store
    And itos-cc.yaml holds 'exclude: ["app/store/**"]'
    When I run "itos-cc graph"
    Then in .metrics/graph.json app/store is a module node

  @slice-56 @ID-GRAPH-45
  Scenario: An unchanged project writes the same file
    Given a Go module with the packages app and app/store, app importing app/store
    And "itos-cc graph" has written .metrics/graph.json
    When I run "itos-cc graph" again
    Then .metrics/graph.json is byte for byte as it was

  @slice-56 @ID-GRAPH-46
  Scenario: The summary for a script
    Given a Go module with the packages app and app/store, app importing app/store
    When I run "itos-cc graph --json"
    Then stdout is one object with "schema": 1, "ok", "repositories", "modules", "functions", and "edges"
    And the exit code is 0

  # slice-93 (the person, 2026-12-03): graph marks a dependency that points
  # from a higher architectural level to a lower one (the Dependency Rule),
  # as a mark in the graph and its report, never a check that fails a
  # build: graph's exit codes do not change. Decided:
  # 1. The levels come from itos-cc.yaml's graph.levels, listed from the
  #    highest (policy, the most abstract) to the lowest (details), each
  #    with a name and paths, for example
  #    graph: {levels: [{name: domain, paths: ["internal/**/domain/**"]},
  #    {name: adapters, paths: ["internal/**/adapters/**"]}, {name: entry,
  #    paths: ["cmd/**"]}]}.
  # 2. paths are doublestar globs from the project root, as exclude's are. A
  #    file takes the first level whose glob matches it, and a module takes
  #    the level of its first file that has one.
  # 3. The key is listed in the config format (ADR-0068 refuses unknown
  #    keys) and docs/CONFIG.md. A level with no name, or with no paths, is
  #    config.invalid.
  # 4. An edge whose source is at a higher level than its target is marked:
  #    in graph.json, an additive "against_levels": {"from": ..., "to": ...}
  #    on the edge, and in graph's text report, a section listing each such
  #    edge. The viewer draws it red, with the two levels in its tooltip and
  #    side panel.
  # 5. An edge with an unlevelled end, or within one level, is not marked.
  #    With no graph.levels the output is what it was.
  # Before this item the first and the last two fail at their Then.
  # Superseded in part (slice-105, the person, 2026-12-26, decisions.md:922):
  # an edge against the levels now fails the run unless --report-only.
  @slice-93 @ID-GRAPH-47
  Scenario: A dependency from a higher level to a lower one is marked
    Given a Go module with the packages app and app/store, app importing app/store
    And itos-cc.yaml holds 'graph: {levels: [{name: domain, paths: ["app/*.go"]}, {name: adapters, paths: ["app/store/**"]}]}'
    When I run "itos-cc graph"
    Then the exit code is 1
    And the problem is "graph.violations"
    And in .metrics/graph.json the edge from app to app/store is marked against the levels "domain" to "adapters"
    And its report lists the dependency from app (domain) to app/store (adapters)

  @slice-93 @ID-GRAPH-48
  Scenario: A dependency from a lower level to a higher one is not marked
    Given a Go module with the packages app and app/store, app importing app/store
    And itos-cc.yaml holds 'graph: {levels: [{name: domain, paths: ["app/store/**"]}, {name: adapters, paths: ["app/*.go"]}]}'
    When I run "itos-cc graph"
    Then the exit code is 0
    And in .metrics/graph.json the edge from app to app/store is not marked against the levels
    And its report lists no dependency against the levels

  @slice-93 @ID-GRAPH-49
  Scenario: A dependency with an unlevelled end is not marked
    Given a Go module with the packages app and app/store, app importing app/store
    And itos-cc.yaml holds 'graph: {levels: [{name: domain, paths: ["app/*.go"]}]}'
    When I run "itos-cc graph"
    Then the exit code is 1
    And the problem is "graph.violations"
    And in .metrics/graph.json the edge from app to app/store is not marked against the levels
    And its report lists no dependency against the levels

  @slice-93 @ID-GRAPH-50
  Scenario: Without graph.levels the output is as it was
    Given a Go module with the packages app and app/store, app importing app/store
    When I run "itos-cc graph"
    Then its standard output is one line
    And in .metrics/graph.json the edge from app to app/store is not marked against the levels

  @slice-93 @ID-GRAPH-51
  Scenario Outline: A level with no <missing> is a config error
    Given a Go module with the packages app and app/store, app importing app/store
    And itos-cc.yaml holds '<yaml>'
    When I run "itos-cc graph"
    Then the problem is "config.invalid", with key "<key>"
    And the exit code is 80

    Examples:
      | missing | yaml                                                   | key                |
      | name    | graph: {levels: [{paths: ["app/**"]}]}                 | graph.levels[0]    |
      | paths   | graph: {levels: [{name: domain}]}                      | graph.levels[0]    |

  # slice-104 (the person, 2026-12-03, extended 2026-12-23): the graph's
  # data itself says where each module sits and what matters most in it, so
  # an agent, the command line and any frontend read the same numbers.
  # Report only: nothing here changes graph's report or exit codes, or
  # refuses anything. The built-in viewer is unchanged. Decided:
  # 1. Each module node has "layer", a number computed from the resolved
  #    module dependencies (import and HTTP), with or without graph.levels:
  #    0 for a module that depends on no other, else one above its deepest
  #    direct dependency. Modules in a cycle count as one group, so they
  #    share a layer.
  # 2. Each module node has "level", the name of its declared level, apart
  #    from its layer: the first level of graph.levels, listed highest first,
  #    that matches the module's first matched file, or null when none does,
  #    which is every module when no levels are declared. A level is never
  #    guessed, and only declared levels mark an edge "against_levels".
  # 3. A repository or directory node has neither.
  # 4. graph.json has "rankings": "fan_in" (the other modules that depend on
  #    it directly), "blast_radius" (those that depend on it directly or
  #    through others) and "dependency_cone" (those it depends on directly or
  #    through others). Each lists every module, {"id", "count"}, by
  #    descending count and then ascending id. A module counts once however
  #    many paths or imports lead to it, and never counts itself.
  # 5. /api/graph carries the same data, and an unchanged project still
  #    writes graph.json byte for byte again.
  # Superseded in part (slice-105, decisions.md:922): the report-only rule
  # above covers layers and rankings. Findings against declared levels fail.
  # Before this item every scenario fails at its first Then about layers,
  # levels or rankings.
  @slice-104 @ID-GRAPH-52
  Scenario: Each module says its layer and its declared level
    Given a Go module with the packages app and app/store, app importing app/store
    And itos-cc.yaml holds 'graph: {levels: [{name: domain, paths: ["app/*.go"]}, {name: later, paths: ["app/app.go"]}]}'
    When I run "itos-cc graph"
    Then the exit code is 1
    And the problem is "graph.violations"
    And in .metrics/graph.json the modules' layers and levels are:
      | module    | layer | level  |
      | app       | 1     | domain |
      | app/store | 0     | -      |

  @slice-104 @ID-GRAPH-53
  Scenario: Layers are computed when no levels are declared
    Given a Go module where a imports b and c, b and c import d, and e imports nothing
    When I run "itos-cc graph"
    Then in .metrics/graph.json the modules' layers and levels are:
      | module | layer | level |
      | a      | 2     | -     |
      | b      | 1     | -     |
      | c      | 1     | -     |
      | d      | 0     | -     |
      | e      | 0     | -     |

  @slice-104 @ID-GRAPH-54
  Scenario: Every module is ranked, ties by id, and the file stays the same
    Given a Go module where a imports b and c, b and c import d, and e imports nothing
    And "itos-cc graph" has written .metrics/graph.json
    When I run "itos-cc graph" again
    Then .metrics/graph.json is byte for byte as it was
    And .metrics/graph.json ranks the modules by fan-in as "d 2, b 1, c 1, a 0, e 0"
    And .metrics/graph.json ranks the modules by blast radius as "d 3, b 1, c 1, a 0, e 0"
    And .metrics/graph.json ranks the modules by dependency cone as "a 3, b 1, c 1, d 0, e 0"

  @slice-104 @ID-GRAPH-55
  Scenario: A cycle shares a layer, and repeated imports count once
    Given a Go module where x and y import each other and z, and w imports x in two files
    When I run "itos-cc graph"
    Then in .metrics/graph.json the modules' layers and levels are:
      | module | layer | level |
      | w      | 2     | -     |
      | x      | 1     | -     |
      | y      | 1     | -     |
      | z      | 0     | -     |
    And .metrics/graph.json ranks the modules by fan-in as "x 2, z 2, y 1, w 0"
    And .metrics/graph.json ranks the modules by blast radius as "z 3, x 2, y 2, w 0"
    And .metrics/graph.json ranks the modules by dependency cone as "w 3, x 2, y 2, z 0"

  @slice-104 @ID-GRAPH-56
  Scenario: A dependency against the levels is reported beside the layers, and fails the run
    Given a Go module where a imports b and c, b and c import d, and e imports nothing
    And itos-cc.yaml holds 'graph: {levels: [{name: domain, paths: ["a/**"]}, {name: adapters, paths: ["b/**"]}]}'
    When I run "itos-cc graph"
    Then the exit code is 1
    And the problem is "graph.violations"
    And its report lists the dependency from a (domain) to b (adapters)
    And in .metrics/graph.json the modules' layers and levels are:
      | module | layer | level    |
      | a      | 2     | domain   |
      | b      | 1     | adapters |
      | c      | 1     | -        |
      | d      | 0     | -        |
      | e      | 0     | -        |

  # serve runs as a process of its own, on a port, which only the binary
  # driver has.
  @slice-104 @ID-GRAPH-57 @binary-only
  Scenario: serve sends the data graph writes
    Given a Go module where a imports b and c, b and c import d, and e imports nothing
    And "itos-cc graph" has written .metrics/graph.json
    When I request serve's graph
    Then serve's graph has the nodes, edges and rankings of .metrics/graph.json
    And .metrics/graph.json ranks the modules by fan-in as "d 2, b 1, c 1, a 0, e 0"

  # slice-105 (the person, 2026-12-26): graph says what graph.levels does not
  # cover, so a new folder cannot escape the Dependency Rule unseen. The idea
  # is import-linter's exhaustive layers (BSD-2-Clause) and tomography's
  # unmapped files (MIT).
  # Decided (the person, 2026-12-26, decisions.md:922, which withdraws the
  # report-only limit this item began with: declared levels are held):
  # 1. With a nonempty graph.levels, the report names the modules no level
  #    holds, under "modules no level holds: N", by full id, ascending; and
  #    the levels that hold no file, under "levels that hold no file: N", by
  #    name, in declaration order.
  # 2. graph --json and the root of graph.json and of /api/graph hold the same
  #    lists as "unassigned_modules" and "empty_levels".
  # 3. A module is unassigned exactly when its "level" is null. A level holds
  #    a file when it is the first to match it, for any graphed module file,
  #    even one that does not place its module. So a level that earlier levels
  #    shadow entirely is empty. Two levels of one name are told apart.
  # 4. An empty list and its heading are omitted. Without levels, [] included,
  #    the output is as it was. Counts, order and byte stability are
  #    unchanged.
  # 5. A finding is a module no level holds, a level that holds no file, or
  #    an edge against the levels. By default, any finding ends the run with
  #    the problem "graph.violations", exit 1, after graph.json and the whole
  #    report or object are written.
  # 6. --report-only, the only switch that warns, reports the same findings
  #    and succeeds. Without levels graph only measures, and succeeds.
  # Before this item ID-GRAPH-58 and 59 fail at their first Then about the
  # gaps; ID-GRAPH-60 guards what already holds.
  @slice-105 @ID-GRAPH-58
  Scenario: Modules no level holds and levels that hold no file are reported, and fail the run
    Given a Go module where a imports b and c, b and c import d, and e imports nothing
    And itos-cc.yaml holds 'graph: {levels: [{name: domain, paths: ["a/**"]}, {name: adapters, paths: ["b/**"]}, {name: shadow, paths: ["a/a.go"]}, {name: absent, paths: ["missing/**"]}]}'
    When I run "itos-cc graph"
    Then the exit code is 1
    And the problem is "graph.violations"
    And its report names the modules no level holds as "c, d, e"
    And its report names the levels that hold no file as "shadow, absent"
    And its report lists the dependency from a (domain) to b (adapters)
    And .metrics/graph.json names the unassigned modules "c, d, e" and the empty levels "shadow, absent"
    When I run "itos-cc graph --json"
    Then the exit code is 1
    And the problem is "graph.violations"
    And its object names the unassigned modules "c, d, e" and the empty levels "shadow, absent"

  @slice-105 @ID-GRAPH-59
  Scenario: A level holds a file that does not place its module
    Given a Go module where x and y import each other and z, and w imports x in two files
    And itos-cc.yaml holds 'graph: {levels: [{name: first, paths: ["w/more.go"]}, {name: second, paths: ["w/w.go"]}]}'
    When I run "itos-cc graph"
    Then the exit code is 1
    And the problem is "graph.violations"
    And its report names the modules no level holds as "x, y, z"
    And its report names no level that holds no file
    And .metrics/graph.json names the unassigned modules "x, y, z" and the empty levels ""
    And in .metrics/graph.json the modules' layers and levels are:
      | module | layer | level |
      | w      | 2     | first |
      | x      | 1     | -     |
      | y      | 1     | -     |
      | z      | 0     | -     |

  @slice-105 @ID-GRAPH-60
  Scenario Outline: With <case>, no gap is named
    Given a Go module where a imports b and c, b and c import d, and e imports nothing
    And itos-cc.yaml, if any, holds '<yaml>'
    When I run "itos-cc graph"
    Then the exit code is 0
    And its standard output is one line
    And .metrics/graph.json names the unassigned modules "" and the empty levels ""
    When I run "itos-cc graph --json"
    Then its object names the unassigned modules "" and the empty levels ""

    Examples:
      | case                  | yaml                                             |
      | no config             |                                                  |
      | an empty list         | graph: {levels: []}                              |
      | every module levelled | graph: {levels: [{name: all, paths: ["**/*"]}]}  |

  @slice-105 @ID-GRAPH-80
  Scenario Outline: By default <finding> fails the run, the graph written all the same
    Given a Go module where a imports b and c, b and c import d, and e imports nothing
    And itos-cc.yaml holds 'graph: {levels: [<levels>]}'
    When I run "itos-cc graph"
    Then the exit code is 1
    And the problem is "graph.violations"
    And its report and .metrics/graph.json are those of "itos-cc graph --report-only"

    Examples:
      | finding                 | levels                                                                                     |
      | a module no level holds | {name: all, paths: ["a/**", "b/**", "c/**", "d/**"]}                                       |
      | a level that holds none | {name: all, paths: ["**/*"]}, {name: absent, paths: ["missing/**"]}                        |
      | an edge against a level | {name: domain, paths: ["a/**"]}, {name: adapters, paths: ["b/**", "c/**", "d/**", "e/**"]} |

  @slice-105 @ID-GRAPH-81
  Scenario: A failing run gives a script the whole object, not ok, with the problem
    Given a Go module where a imports b and c, b and c import d, and e imports nothing
    And itos-cc.yaml holds 'graph: {levels: [{name: domain, paths: ["a/**"]}, {name: adapters, paths: ["b/**"]}, {name: absent, paths: ["missing/**"]}]}'
    When I run "itos-cc graph --json"
    Then the exit code is 1
    And the problem is "graph.violations"
    And its object is that of "itos-cc graph --report-only --json", but not ok and with the problem

  @slice-105 @ID-GRAPH-82
  Scenario: --report-only reports every finding and succeeds
    Given a Go module where a imports b and c, b and c import d, and e imports nothing
    And itos-cc.yaml holds 'graph: {levels: [{name: domain, paths: ["a/**"]}, {name: adapters, paths: ["b/**"]}, {name: absent, paths: ["missing/**"]}]}'
    When I run "itos-cc graph --report-only"
    Then the exit code is 0
    And its report lists the dependency from a (domain) to b (adapters)
    And its report names the modules no level holds as "c, d, e"
    And its report names the levels that hold no file as "absent"
    And .metrics/graph.json names the unassigned modules "c, d, e" and the empty levels "absent"

  # slice-106 (the person, 2026-12-26): graph lists the groups of modules
  # that import each other, and imports whose removal would break every
  # cycle in each, so an agent reading the report or graph.json sees them.
  # The idea is import-linter's and grimp's (BSD-2-Clause) and tomography's
  # (MIT). Decided:
  # 1. Only resolved imports between modules count. Repeated imports are one
  #    directed edge. HTTP edges, external dependencies and imports within a
  #    module count for nothing here.
  # 2. A group is a maximal set of at least two modules that each reach the
  #    others. Module ids are in ascending order, the groups by their first.
  # 3. A cut is every import along one directed module edge. Within a group,
  #    edges are kept in ascending (from, to) order, and one is cut exactly
  #    when keeping it would close a cycle among those kept before it. The
  #    cuts, in that order, suffice; they are not promised to be the fewest.
  # 4. The report lists them under "import cycles: N", one line of members
  #    and one "cut: from -> to" line per cut. graph --json and the root of
  #    graph.json and of /api/graph hold "cycles", each {"modules", "cuts":
  #    [{"from", "to"}]}. With no cycle, the key and the heading are left out.
  # 5. With no declared rule a cycle is measured only: the run succeeds. The
  #    findings against graph.levels fail as before (slice-105), and the
  #    graph, ranks, layers and counts are unchanged.
  # Before this item ID-GRAPH-61 to 63 fail at their first Then about the
  # cycles; ID-GRAPH-64 guards what already holds.
  @slice-106 @ID-GRAPH-61
  Scenario: A cycle is listed with the import to cut, and succeeds
    Given a Go module where x and y import each other and z, and w imports x in two files
    When I run "itos-cc graph"
    Then the exit code is 0
    And its report lists the import cycles:
      | modules | cuts   |
      | x, y    | y -> x |
    And .metrics/graph.json holds the import cycles:
      | modules | cuts   |
      | x, y    | y -> x |
    When I run "itos-cc graph --json"
    Then the exit code is 0
    And its object holds the import cycles:
      | modules | cuts   |
      | x, y    | y -> x |

  @slice-106 @ID-GRAPH-62
  Scenario: Each group is listed apart, and a one-way import between groups is never cut
    Given a Go module where a and b import each other, b and c import each other, x and y import each other, and c imports x
    When I run "itos-cc graph"
    Then the exit code is 0
    And its report lists the import cycles:
      | modules | cuts           |
      | a, b, c | b -> a, c -> b |
      | x, y    | y -> x         |
    And .metrics/graph.json holds the import cycles:
      | modules | cuts           |
      | a, b, c | b -> a, c -> b |
      | x, y    | y -> x         |
    Given "itos-cc graph" has written .metrics/graph.json
    When I run "itos-cc graph" again
    Then .metrics/graph.json is byte for byte as it was
    When I run "itos-cc graph --json"
    Then its object holds the import cycles:
      | modules | cuts           |
      | a, b, c | b -> a, c -> b |
      | x, y    | y -> x         |

  @slice-106 @ID-GRAPH-63
  Scenario: Only imports make a cycle, never an HTTP request
    Given a Go module where x and y import each other, a imports b, and b requests a route a serves
    When I run "itos-cc graph"
    Then the exit code is 0
    And .metrics/graph.json holds an http edge from b to a
    And its report lists the import cycles:
      | modules | cuts   |
      | x, y    | y -> x |
    And .metrics/graph.json holds the import cycles:
      | modules | cuts   |
      | x, y    | y -> x |

  @slice-106 @ID-GRAPH-64
  Scenario: Without a cycle nothing names one
    Given a Go module where a imports b and c, b and c import d, and e imports nothing
    When I run "itos-cc graph"
    Then the exit code is 0
    And its standard output is one line
    And .metrics/graph.json names no import cycle
    When I run "itos-cc graph --json"
    Then its object names no import cycle

  # slice-109 (the person, 2026-12-26, decisions.md:922): a project with
  # cycles and inversions saves its graph, and graph then refuses only new
  # ones. The idea is dependency-cruiser's known-violations baseline and
  # sentrux's before-and-after gate (MIT). Decided:
  # 1. graph.baseline in itos-cc.yaml names a saved version 1 graph.json by a
  #    path from the project root, such as graph-base.json. It is read before
  #    .metrics/graph.json is written, and never written.
  # 2. A baseline that cannot be used is config.invalid, key graph.baseline,
  #    exit 80, with nothing written: an empty, absolute or leaving path, the
  #    output itself, no such file, or no version 1 graph with nodes and
  #    edges. It is never read as an empty graph.
  # 3. Modules are compared by their ids less the repository's name.
  # 4. An import edge is cyclic when it joins two modules of one import
  #    cycle, computed from the saved edges, so a baseline needs no "cycles".
  #    A cycle is new when any cyclic edge in it was not cyclic in the
  #    baseline: a removed edge or a split group alone is not.
  # 5. A dependency against the levels is new when the baseline marks no edge
  #    of its two modules and kind against them. Import counts and level
  #    names change nothing.
  # 6. The report ends with "compared with <baseline>", "new import cycles:
  #    N" and "new dependencies against the levels: N", each listed in graph
  #    order. graph --json holds "comparison": {"baseline", "new_cycles",
  #    "new_against_levels"}, the lists empty when nothing is new. graph.json
  #    keeps every finding and holds no comparison.
  # 7. With a baseline, only new cycles and new dependencies against the
  #    levels fail for their rules: graph.violations, exit 1, after the full
  #    report. --report-only warns and succeeds. Modules no level holds and
  #    levels that hold no file fail as before (slice-105).
  # Before this item ID-GRAPH-75 to 79 fail: 75 at its first exit code, 76 to
  # 78 at the comparison, 79 at its exit code.
  @slice-109 @ID-GRAPH-75
  Scenario: Known cycles and dependencies against the levels do not fail a comparison
    Given a Go module where x and y import each other and z, and w imports x in two files
    And itos-cc.yaml holds 'graph: {levels: [{name: domain, paths: ["x/**"]}, {name: rest, paths: ["**/*"]}]}'
    And the graph is saved as graph-base.json
    And itos-cc.yaml holds 'graph: {baseline: graph-base.json, levels: [{name: domain, paths: ["x/**"]}, {name: rest, paths: ["**/*"]}]}'
    When I run "itos-cc graph"
    Then the exit code is 0
    And its report ends with the comparison:
      """
      compared with graph-base.json
      new import cycles: 0
      new dependencies against the levels: 0
      """
    And its report lists the dependency from x (domain) to y (rest)
    And .metrics/graph.json holds the import cycles:
      | modules | cuts   |
      | x, y    | y -> x |
    And graph-base.json is byte for byte as saved
    When I run "itos-cc graph --json"
    Then the exit code is 0
    And its object holds the comparison:
      """
      {"baseline": "graph-base.json", "new_cycles": [], "new_against_levels": []}
      """

  @slice-109 @ID-GRAPH-76
  Scenario: A new cycle fails beside a known one, and --report-only warns
    Given a Go module where x and y import each other and z, and w imports x in two files
    And itos-cc.yaml holds 'graph: {levels: [{name: domain, paths: ["x/**"]}, {name: rest, paths: ["**/*"]}]}'
    And the graph is saved as graph-base.json
    And itos-cc.yaml holds 'graph: {baseline: graph-base.json, levels: [{name: domain, paths: ["x/**"]}, {name: rest, paths: ["**/*"]}]}'
    And u/u.go now imports "v"
    And v/v.go now imports "u"
    When I run "itos-cc graph"
    Then its report ends with the comparison:
      """
      compared with graph-base.json
      new import cycles: 1
        {repo}/u, {repo}/v
          cut: {repo}/v -> {repo}/u
      new dependencies against the levels: 0
      """
    And the exit code is 1
    And the problem is "graph.violations"
    And .metrics/graph.json holds the import cycles:
      | modules | cuts   |
      | u, v    | v -> u |
      | x, y    | y -> x |
    And graph-base.json is byte for byte as saved
    When I run "itos-cc graph --report-only"
    Then the exit code is 0
    And its report ends with the comparison:
      """
      compared with graph-base.json
      new import cycles: 1
        {repo}/u, {repo}/v
          cut: {repo}/v -> {repo}/u
      new dependencies against the levels: 0
      """
    When I run "itos-cc graph --json"
    Then the exit code is 1
    And its object holds the comparison:
      """
      {"baseline": "graph-base.json", "new_cycles": [{"modules": ["{repo}/u", "{repo}/v"], "cuts": [{"from": "{repo}/v", "to": "{repo}/u"}]}], "new_against_levels": []}
      """

  @slice-109 @ID-GRAPH-77
  Scenario: A new dependency against the levels fails beside known ones
    Given a Go module where x and y import each other and z, and w imports x in two files
    And itos-cc.yaml holds 'graph: {levels: [{name: domain, paths: ["x/**"]}, {name: rest, paths: ["**/*"]}]}'
    And the graph is saved as graph-base.json
    And itos-cc.yaml holds 'graph: {baseline: graph-base.json, levels: [{name: domain, paths: ["x/**"]}, {name: rest, paths: ["**/*"]}]}'
    And t/t.go now imports ""
    And x/more.go now imports "t"
    When I run "itos-cc graph"
    Then its report ends with the comparison:
      """
      compared with graph-base.json
      new import cycles: 0
      new dependencies against the levels: 1
        {repo}/x (domain) -> {repo}/t (rest)
      """
    And the exit code is 1
    And the problem is "graph.violations"
    And in .metrics/graph.json the edge from x to y is marked against the levels "domain" to "rest"
    When I run "itos-cc graph --report-only"
    Then the exit code is 0
    When I run "itos-cc graph --json"
    Then the exit code is 1
    And its object holds the comparison:
      """
      {"baseline": "graph-base.json", "new_cycles": [], "new_against_levels": [{"from": "{repo}/x", "from_level": "domain", "to": "{repo}/t", "to_level": "rest"}]}
      """

  @slice-109 @ID-GRAPH-78
  Scenario Outline: After <change>, <count> cycle is new
    Given a Go module where a imports b, b imports c, and c imports a
    And the graph is saved as graph-base.json
    And itos-cc.yaml holds 'graph: {baseline: graph-base.json}'
    And <change>
    When I run "itos-cc graph"
    Then its report ends with the comparison:
      """
      compared with graph-base.json
      new import cycles: <count><listed>
      new dependencies against the levels: 0
      """
    And the exit code is <exit>
    And graph-base.json is byte for byte as saved

    Examples:
      | change                                   | count | exit | listed                                                                                    |
      | b/more.go now imports "a"                | 1     | 1    | \n  {repo}/a, {repo}/b, {repo}/c\n    cut: {repo}/b -> {repo}/a\n    cut: {repo}/c -> {repo}/a |
      | a/more.go now imports "b"                | 0     | 0    |                                                                                           |
      | c/c.go now imports ""                    | 0     | 0    |                                                                                           |
      | graph-base.json loses its "cycles"       | 0     | 0    |                                                                                           |
      | its git remote origin becomes "u/renamed" | 0    | 0    |                                                                                           |

  @slice-109 @ID-GRAPH-79
  Scenario Outline: A baseline that is <case> is a config error, and nothing is written
    Given a Go module where a imports b, b imports c, and c imports a
    And the graph is saved as graph-base.json
    And old.json holds '<text>'
    And itos-cc.yaml holds 'graph: {baseline: <path>}'
    And d/d.go now imports ""
    When I run "itos-cc graph"
    Then the exit code is 80
    And the problem is "config.invalid", with key "graph.baseline"
    And .metrics/graph.json is byte for byte as it was
    And graph-base.json is byte for byte as saved

    Examples:
      | case             | path                     | text                                     |
      | missing          | absent.json              |                                          |
      | empty            | ""                       |                                          |
      | not JSON         | old.json                 | not json                                 |
      | a newer version  | old.json                 | {"version": 2, "nodes": [], "edges": []} |
      | without edges    | old.json                 | {"version": 1, "nodes": []}              |
      | the output       | .metrics/graph.json      |                                          |
      | outside the root | ../graph-base.json       |                                          |
      | absolute         | /graph-base.json         |                                          |

  # bug-21: beside ID-GRAPH-79, a saved graph whose nodes are no list of
  # nodes was accepted as a graph that knows nothing, and graph.json was
  # written over.
  @bug-21 @ID-GRAPH-83
  Scenario: A baseline with malformed nodes is a config error, and nothing is written
    Given a Go module where a imports b, b imports c, and c imports a
    And the graph is saved as graph-base.json
    And old.json holds '{"version": 1, "nodes": "broken", "edges": []}'
    And itos-cc.yaml holds 'graph: {baseline: old.json}'
    And d/d.go now imports ""
    When I run "itos-cc graph"
    Then the exit code is 80
    And the problem is "config.invalid", with key "graph.baseline"
    And .metrics/graph.json is byte for byte as it was
    And old.json still holds '{"version": 1, "nodes": "broken", "edges": []}'

  # slice-107 (the person, 2026-12-26, decisions.md:922): a project names the
  # components its modules form, and which may depend on which. The idea is
  # tomography's and tach's (MIT) and import-linter's (BSD-2-Clause).
  # Decided:
  # 1. graph.components in itos-cc.yaml is an ordered list of entries, each
  #    with a unique nonblank "name", "paths" (one or more globs as
  #    graph.levels') and an optional "allow", the names of the components it
  #    may depend on. A malformed entry, a repeated name or an unknown name is
  #    config.invalid with the offending key, exit 80. A name may be declared
  #    later in the list. Without "allow" a component is unrestricted; with []
  #    it may depend only on itself. A name such as shop/orders is a label and
  #    moves no module.
  # 2. A module belongs to the first component matching its first matched
  #    file, levels aside. A module none matches stays in the graph, in no
  #    component.
  # 3. graph.json, /api/graph and graph --json hold "components", in
  #    declaration order, each {"name", "modules", "depends_on"}: its full
  #    module ids, sorted, and the components its modules' imports and HTTP
  #    requests reach, by name, once each. A dependency within a component, or
  #    with a module of none at either end, is left out. The report lists the
  #    same under "components: N" and "dependencies between components: N".
  # 4. A dependency "allow" leaves out is against policy: the report marks its
  #    line "(against policy)", and graph.json, /api/graph and --json hold it
  #    in "against_components", each {"from", "to"}, left out when there is
  #    none.
  # 5. It is a finding: graph.violations, exit 1, after graph.json and the
  #    whole report are written, with or without graph.baseline, which does
  #    not compare components. --report-only, the only switch that warns,
  #    reports the same and succeeds. Membership alone is no finding.
  # 6. Without components, [] included, the output is as it was.
  # Before this item graph ignored the key, so ID-GRAPH-65, 67 and 69 fail at
  # their first exit code, 66 at its first report of the components and 68 at
  # the problem.
  @wip @slice-107 @ID-GRAPH-65
  Scenario: A dependency between components that policy does not allow fails the run
    Given a Go module where a imports b and c, b and c import d, and e imports nothing
    And itos-cc.yaml holds 'graph: {components: [{name: entry, paths: ["a/**"], allow: [service]}, {name: service, paths: ["b/**", "c/**"], allow: []}, {name: data, paths: ["d/**"]}]}'
    When I run "itos-cc graph"
    Then the exit code is 1
    And the problem is "graph.violations"
    And its report holds the components:
      """
      components: 3
        entry: {repo}/a
        service: {repo}/b, {repo}/c
        data: {repo}/d
      dependencies between components: 2
        entry -> service
        service -> data (against policy)
      """
    And .metrics/graph.json holds the components:
      """
      {"components": [
        {"name": "entry", "modules": ["{repo}/a"], "depends_on": ["service"]},
        {"name": "service", "modules": ["{repo}/b", "{repo}/c"], "depends_on": ["data"]},
        {"name": "data", "modules": ["{repo}/d"], "depends_on": []}],
       "against_components": [{"from": "service", "to": "data"}]}
      """
    When I run "itos-cc graph --json"
    Then the exit code is 1
    And the problem is "graph.violations"
    And its object holds the components:
      """
      {"components": [
        {"name": "entry", "modules": ["{repo}/a"], "depends_on": ["service"]},
        {"name": "service", "modules": ["{repo}/b", "{repo}/c"], "depends_on": ["data"]},
        {"name": "data", "modules": ["{repo}/d"], "depends_on": []}],
       "against_components": [{"from": "service", "to": "data"}]}
      """

  @wip @slice-107 @ID-GRAPH-66
  Scenario: --report-only warns, a baseline accepts nothing, and allowing the dependency clears it
    Given a Go module where a imports b and c, b and c import d, and e imports nothing
    And itos-cc.yaml holds 'graph: {components: [{name: entry, paths: ["a/**"], allow: [service]}, {name: service, paths: ["b/**", "c/**"], allow: []}, {name: data, paths: ["d/**"]}]}'
    When I run "itos-cc graph --report-only"
    Then the exit code is 0
    And its report holds the components:
      """
      components: 3
        entry: {repo}/a
        service: {repo}/b, {repo}/c
        data: {repo}/d
      dependencies between components: 2
        entry -> service
        service -> data (against policy)
      """
    When I run "itos-cc graph --report-only --json"
    Then the exit code is 0
    And its object holds the components:
      """
      {"components": [
        {"name": "entry", "modules": ["{repo}/a"], "depends_on": ["service"]},
        {"name": "service", "modules": ["{repo}/b", "{repo}/c"], "depends_on": ["data"]},
        {"name": "data", "modules": ["{repo}/d"], "depends_on": []}],
       "against_components": [{"from": "service", "to": "data"}]}
      """
    Given the graph is saved as graph-base.json
    And itos-cc.yaml holds 'graph: {baseline: graph-base.json, components: [{name: entry, paths: ["a/**"], allow: [service]}, {name: service, paths: ["b/**", "c/**"], allow: []}, {name: data, paths: ["d/**"]}]}'
    When I run "itos-cc graph"
    Then the exit code is 1
    And the problem is "graph.violations"
    Given itos-cc.yaml holds 'graph: {components: [{name: entry, paths: ["a/**"], allow: [service]}, {name: service, paths: ["b/**", "c/**"], allow: [data]}, {name: data, paths: ["d/**"]}]}'
    When I run "itos-cc graph"
    Then the exit code is 0
    And its report holds the components:
      """
      components: 3
        entry: {repo}/a
        service: {repo}/b, {repo}/c
        data: {repo}/d
      dependencies between components: 2
        entry -> service
        service -> data
      """
    And .metrics/graph.json holds the components:
      """
      {"components": [
        {"name": "entry", "modules": ["{repo}/a"], "depends_on": ["service"]},
        {"name": "service", "modules": ["{repo}/b", "{repo}/c"], "depends_on": ["data"]},
        {"name": "data", "modules": ["{repo}/d"], "depends_on": []}]}
      """
    Given itos-cc.yaml holds 'graph: {components: []}'
    When I run "itos-cc graph"
    Then the exit code is 0
    And its standard output is one line
    And .metrics/graph.json holds the components:
      """
      {}
      """

  @wip @slice-107 @ID-GRAPH-67
  Scenario: The first component matching a module's first file holds it, and each pair of components is one dependency
    Given a Go module where a imports b and c in two files and requests a route b serves, b and c import d, and e imports nothing
    And "itos-cc graph" has written .metrics/graph.json
    And itos-cc.yaml holds 'graph: {components: [{name: tail, paths: ["a/z.go"]}, {name: shop/entry, paths: ["a/**"], allow: []}, {name: shop/service, paths: ["a/**", "b/**", "c/**"]}, {name: data, paths: ["d/**"]}, {name: absent, paths: ["missing/**"]}]}'
    When I run "itos-cc graph"
    Then the exit code is 1
    And the problem is "graph.violations"
    And .metrics/graph.json holds an http edge from a to b
    And .metrics/graph.json holds the nodes it held
    And its report holds the components:
      """
      components: 5
        tail: (no modules)
        shop/entry: {repo}/a
        shop/service: {repo}/b, {repo}/c
        data: {repo}/d
        absent: (no modules)
      dependencies between components: 2
        shop/entry -> shop/service (against policy)
        shop/service -> data
      """
    And .metrics/graph.json holds the components:
      """
      {"components": [
        {"name": "tail", "modules": [], "depends_on": []},
        {"name": "shop/entry", "modules": ["{repo}/a"], "depends_on": ["shop/service"]},
        {"name": "shop/service", "modules": ["{repo}/b", "{repo}/c"], "depends_on": ["data"]},
        {"name": "data", "modules": ["{repo}/d"], "depends_on": []},
        {"name": "absent", "modules": [], "depends_on": []}],
       "against_components": [{"from": "shop/entry", "to": "shop/service"}]}
      """

  @wip @slice-107 @ID-GRAPH-68
  Scenario Outline: A component with <case> is a config error
    Given a Go module with the packages app and app/store, app importing app/store
    And itos-cc.yaml holds 'graph: {components: [<components>]}'
    When I run "itos-cc graph"
    Then the problem is "config.invalid", with key "<key>"
    And the exit code is 80

    Examples:
      | case             | components                                                  | key                           |
      | no name          | {paths: ["app/**"]}                                         | graph.components[0]           |
      | a blank name     | {name: " ", paths: ["app/**"]}                              | graph.components[0]           |
      | no paths         | {name: a}                                                   | graph.components[0]           |
      | a broken pattern | {name: a, paths: ["app/[x"]}                                | graph.components[0].paths[0]  |
      | a repeated name  | {name: a, paths: ["app/*"]}, {name: a, paths: ["x/**"]}     | graph.components[1].name      |
      | an unknown name  | {name: a, paths: ["app/**"], allow: [a, b]}                 | graph.components[0].allow[1]  |

  # serve runs as a process of its own, on a port, which only the binary
  # driver has.
  @wip @slice-107 @ID-GRAPH-69 @binary-only
  Scenario: serve sends the components graph writes
    Given a Go module where a imports b and c, b and c import d, and e imports nothing
    And itos-cc.yaml holds 'graph: {components: [{name: entry, paths: ["a/**"], allow: [service]}, {name: service, paths: ["b/**", "c/**"], allow: []}, {name: data, paths: ["d/**"]}]}'
    When I run "itos-cc graph"
    Then the exit code is 1
    When I request serve's graph
    Then serve's graph has the nodes, edges and rankings of .metrics/graph.json
    And serve's graph holds the components:
      """
      {"components": [
        {"name": "entry", "modules": ["{repo}/a"], "depends_on": ["service"]},
        {"name": "service", "modules": ["{repo}/b", "{repo}/c"], "depends_on": ["data"]},
        {"name": "data", "modules": ["{repo}/d"], "depends_on": []}],
       "against_components": [{"from": "service", "to": "data"}]}
      """
