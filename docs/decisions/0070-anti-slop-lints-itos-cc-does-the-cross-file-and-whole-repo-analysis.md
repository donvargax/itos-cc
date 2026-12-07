---
status: accepted
date: 2026-12-07
---

# anti-slop lints, itos-cc does the cross-file and whole-repo analysis

## Context and Problem Statement

How should code checks be split between anti-slop and itos-cc? The earlier line was "itos-cc measures, anti-slop configures repos and enforces rules", which does not say where a limit on one function goes, such as its length, its conditions or recursion.

Asked as q-109.

## Considered Options

The options are those the question names.

## Decision Outcome

Person 2026-12-07, "we can keep them apart, anti-slop should be about linting, and itos-cc deeper analysis, that split makes sense". anti-slop holds the rules that run inside the linter of each language (golangci-lint analyzers for Go, an Oxlint JS plugin for TypeScript, upstream rules first). itos-cc holds cross-file and whole-repo analysis over its tree-sitter parsers (coverage floors, CRAP, duplication, mutation, test impact). A per-function limit that a linter can hold (function length, conditions, recursion) stays a lint rule, not an itos-cc command.

### Consequences

This refines the earlier line "itos-cc measures, anti-slop configures repos and enforces rules". No code or behavior changes with this record.
