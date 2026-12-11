---
status: accepted
date: 2026-12-11
---

# Per-package floors count scenario coverage only

## Context and Problem Statement

Should the per-package floors of coverage floors and coverage changed count scenario coverage only, dropping unit-test coverage?

Asked as q-110, about slice-101.

## Considered Options

- Scenario coverage alone: floors and changed read the scenario profile, and run no unit test
- Unit tests and scenarios merged, as before
- Scenario coverage by default, and a flag that adds the unit tests

## Decision Outcome

Person 2026-12-11, "yes, drop unit-test coverage from the per-package floors"; "we are already getting coverage with e2e tests and that is the only one that actually matters". Floors and changed count what the scenarios reach alone; the module unit tests are not run for them. Asked whether to keep a fallback, the person, 2026-12-11: "yes go for it, flag with scenario-only default". The flag is `--count`, a list of `scenarios` (the default) and `units`; `--count scenarios,units` adds the unit run and merges its counters as before, and `--count units` alone counts them only. There is no itos-cc.yaml key for it, and projects made from the templates never set it.

### Consequences

coverage floors and coverage changed refuse to run with scenarios counted and no scenario command (coverage.no-scenario-command, exit 80); coverage.tests-failed is emitted only with `--count` including units; --unit-only is removed, `--count units` doing what it did. A package only its unit tests reach is at 0% against its floor. Unit tests still run in the normal suite. Roles that name the floored packages keep out what no scenario can reach (helpers, generators, tools). Other languages follow in issue 95.
