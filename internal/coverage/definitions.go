package coverage

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/donvargax/itos-cc/internal/coverage/port"
	"github.com/donvargax/itos-cc/internal/lang"
)

// Definitions asks a StaticReach which tests reach the units of files, each
// package's definitions and each target asked once, one command at a time.
// It is what mutation chooses a Blood mutant's tests by (slice-117) and crap
// counts a definition's test reach by (slice-118).
type Definitions struct {
	runner  port.StaticReach
	names   map[string][]lang.BloodDefinition
	reached map[string]reached
}

type reached struct {
	tests []string
	err   error
}

// NewDefinitions asks runner; a nil one fails the first question.
func NewDefinitions(runner port.StaticReach) *Definitions {
	return &Definitions{runner: runner, names: map[string][]lang.BloodDefinition{}, reached: map[string]reached{}}
}

// Tests are the tests that reach unit of f, whose package's folder is dir. A
// target's failure is its answer too, asked once.
func (d *Definitions) Tests(ctx context.Context, f *lang.File, unit int, dir string) ([]string, error) {
	if d.runner == nil {
		return nil, errors.New("StaticReach binding is missing")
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
			return nil, port.ReachFailed{Command: "blood map --file " + rel, Reason: err.Error()}
		}
	}
	key := dir + "\x00" + name
	answer, ok := d.reached[key]
	if !ok {
		answer.tests, answer.err = d.runner.Reaching(ctx, dir, name)
		d.reached[key] = answer
	}
	return answer.tests, answer.err
}
