package porttest

import (
	"context"
	"path/filepath"
	"slices"

	"github.com/donvargax/itos-cc/internal/coverage/port"
	"github.com/donvargax/itos-cc/internal/lang"
)

// StaticReach is port.StaticReach in memory: what each package's runner
// answers, by the package's folder.
type StaticReach struct{ Packages map[string]Package }

// Package is what one package's runner answers: the tests that reach each
// target it knows, none for one no test reaches, the definitions it names in
// each file, and whether it is installed.
type Package struct {
	Reaching    map[string][]string
	Definitions map[string][]lang.BloodDefinition
	Missing     bool
}

var _ port.StaticReach = StaticReach{}

func (s StaticReach) answer(dir, command string) (Package, error) {
	p, ok := s.Packages[filepath.Clean(dir)]
	switch {
	case !ok:
		return p, port.ReachFailed{Command: command, Reason: "no Blood workspace or package found"}
	case p.Missing:
		return p, port.ReachFailed{Command: command, Reason: `exec: "blood": executable file not found in $PATH`}
	}
	return p, nil
}

// Definitions are the file's declared definitions.
func (s StaticReach) Definitions(_ context.Context, dir, file string) ([]lang.BloodDefinition, error) {
	p, err := s.answer(dir, "blood map --file "+file)
	return slices.Clone(p.Definitions[file]), err
}

// Reaching are target's declared tests.
func (s StaticReach) Reaching(_ context.Context, dir, target string) ([]string, error) {
	command := "blood test --list --all-reaching " + target
	p, err := s.answer(dir, command)
	if err != nil {
		return nil, err
	}
	tests, ok := p.Reaching[target]
	if !ok {
		return nil, port.ReachFailed{Command: command, Reason: "unknown test target"}
	}
	return slices.Clone(tests), nil
}
