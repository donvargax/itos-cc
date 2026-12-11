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

## Decision Outcome

Person 2026-12-11, "yes, drop unit-test coverage from the per-package floors"; "we are already getting coverage with e2e tests and that is the only one that actually matters". Floors and changed count what the scenarios reach alone; the module unit tests are not run for them.

### Consequences

coverage floors and coverage changed refuse to run with no scenario command (coverage.no-scenario-command, exit 80) and no longer emit coverage.tests-failed; --unit-only is removed. A package only its unit tests reach is at 0% against its floor. Unit tests still run in the normal suite. Roles that name the floored packages keep out what no scenario can reach (helpers, generators, tools). Other languages follow in issue 95.
