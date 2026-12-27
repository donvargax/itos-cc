package domain

import (
	"context"
	"slices"

	"github.com/donvargax/itos-cc/internal/coverage"
	covport "github.com/donvargax/itos-cc/internal/coverage/port"
	"github.com/donvargax/itos-cc/internal/lang"
)

// A Blood mutant runs the tests Blood's runner says reach its definition on
// the original code (slice-117), for its baseline and its mutant alike,
// whatever the edit changes of what reaches what. A definition no test
// reaches is uncovered, and nothing runs; a runner that cannot answer fails
// the run. That reach is static: it is no measure of the lines run.

// Definitions is the coverage domain's: which tests reach each definition.
type Definitions = coverage.Definitions

// NewDefinitions asks runner; a nil one fails the first question.
func NewDefinitions(runner covport.StaticReach) *Definitions { return coverage.NewDefinitions(runner) }

// DefinitionCommand is base run over tests alone, by their exact names.
func DefinitionCommand(base Command, tests []string) Command {
	base.PerDefinition = false
	base.Args = []string{"blood", "test", "--json", "--exact"}
	for _, test := range tests {
		base.Args = append(base.Args, "-k", test)
	}
	return base
}

// commandOf is the command the mutant of site i of s runs: its definition's,
// where the command is chosen by definition.
func (s *Execution) commandOf(i int) Command {
	if s.commands != nil {
		return s.commands[i]
	}
	return s.command
}

// commandsRan are the commands of s's mutants, its one where they share it.
func (s *Execution) commandsRan() []Command {
	if s.commands == nil {
		if s.command.RunsNothing() {
			return nil
		}
		return []Command{s.command}
	}
	return slices.DeleteFunc(slices.Clone(s.commands), Command.RunsNothing)
}

// selectDefinitions gives each pending mutant of a file whose command is
// chosen by definition the command of its definition's tests, or settles it
// uncovered when no test reaches it.
func selectDefinitions(ctx context.Context, states []*Execution, opt Options) error {
	definitions := NewDefinitions(opt.StaticReach)
	for _, s := range states {
		if !s.command.PerDefinition || s.commands != nil {
			continue
		}
		s.commands = make([]Command, len(s.sites))
		for i, outcome := range s.outcomes {
			if outcome != "" {
				continue
			}
			tests, err := definitions.Tests(ctx, s.file, s.sites[i].Unit, s.command.Dir)
			if err != nil {
				return err
			}
			if len(tests) == 0 {
				s.outcomes[i] = Uncovered
				s.tried(i, Uncovered)
				continue
			}
			s.commands[i] = DefinitionCommand(s.command, tests)
		}
	}
	return nil
}

// testHashes are the hashes of the tests the outcomes of path rest on: for
// Blood, whose runner picks them by definition, every test of its package,
// and for another language, those of tests, the test files that reach it.
func testHashes(ctx context.Context, fp Fingerprints, root, path string, tests []string) (map[string]string, error) {
	if spec := lang.Detect(path); spec != nil && spec.Name == "blood" {
		hashes, failure := fp.Suite(ctx, path, root)
		if failure != nil {
			return nil, failure
		}
		return hashes, nil
	}
	hashes, failure := fp.Tests(ctx, root, tests)
	if failure != nil {
		return nil, failure
	}
	return hashes, nil
}
