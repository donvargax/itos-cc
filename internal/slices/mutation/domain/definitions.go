package domain

import (
	"context"
	"errors"
	"path/filepath"
	"slices"

	covport "github.com/donvargax/itos-cc/internal/coverage/port"
	"github.com/donvargax/itos-cc/internal/lang"
)

// A Blood mutant runs the tests Blood's runner says reach its definition on
// the original code (slice-117), for its baseline and its mutant alike,
// whatever the edit changes of what reaches what. A definition no test
// reaches is uncovered, and nothing runs; a runner that cannot answer fails
// the run. That reach is static: it is no measure of the lines run.

// Definitions asks runner which tests reach the units of files, each
// package's definitions and each target asked once, one command at a time.
type Definitions struct {
	runner  covport.StaticReach
	names   map[string][]lang.BloodDefinition
	reached map[string][]string
}

// NewDefinitions asks runner; a nil one fails the first question.
func NewDefinitions(runner covport.StaticReach) *Definitions {
	return &Definitions{runner: runner, names: map[string][]lang.BloodDefinition{}, reached: map[string][]string{}}
}

// Tests are the tests that reach unit of f, whose package's folder is dir.
func (d *Definitions) Tests(ctx context.Context, f *lang.File, unit int, dir string) ([]string, error) {
	if d.runner == nil {
		return nil, errors.New("mutation StaticReach binding is missing")
	}
	target := lang.BloodTarget(f, f.Units[unit])
	name := target.Name
	if target.Impl != "" {
		rel, err := filepath.Rel(dir, f.Path)
		if err != nil {
			return nil, err
		}
		rel = filepath.ToSlash(rel)
		defs, ok := d.names[dir+"\x00"+rel]
		if !ok {
			found, err := d.runner.Definitions(ctx, dir, rel)
			if err != nil {
				return nil, err
			}
			for _, def := range found {
				defs = append(defs, lang.BloodDefinition(def))
			}
			d.names[dir+"\x00"+rel] = defs
		}
		if name, err = target.ImplName(defs); err != nil {
			return nil, covport.ReachFailed{Command: "blood map --file " + rel, Reason: err.Error()}
		}
	}
	key := dir + "\x00" + name
	tests, ok := d.reached[key]
	if !ok {
		var err error
		if tests, err = d.runner.Reaching(ctx, dir, name); err != nil {
			return nil, err
		}
		d.reached[key] = tests
	}
	return tests, nil
}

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
