package coverage

import (
	"fmt"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"go.yaml.in/yaml/v4"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/slices/coverage/domain"
)

// ParseSettings reads the coverage key of itos-cc.yaml's text:
// scenario_command, binaries, default_floor and floors, each entry of
// floors holding paths, doublestar globs of a package's folder from the
// module root, and its floor. None for no text or no key. A value out of its
// range, or a glob that is no pattern, is a config.invalid problem naming
// its key.
func ParseSettings(text []byte) (domain.Settings, error) {
	var raw struct {
		Coverage *struct {
			ScenarioCommand *string  `yaml:"scenario_command"`
			Binaries        []string `yaml:"binaries"`
			DefaultFloor    *float64 `yaml:"default_floor"`
			Floors          []struct {
				Paths []string `yaml:"paths"`
				Floor *float64 `yaml:"floor"`
			} `yaml:"floors"`
		} `yaml:"coverage"`
	}
	if err := yaml.Unmarshal(text, &raw); err != nil {
		return domain.Settings{}, invalid("coverage cannot be read: "+err.Error(), "coverage")
	}
	var s domain.Settings
	if raw.Coverage == nil {
		return s, nil
	}
	c := raw.Coverage
	if c.ScenarioCommand != nil {
		s.ScenarioCommand = strings.TrimSpace(*c.ScenarioCommand)
	}
	s.Binaries = c.Binaries
	if c.DefaultFloor != nil {
		if err := checkPercent(*c.DefaultFloor, "coverage.default_floor"); err != nil {
			return s, err
		}
		s.Default = c.DefaultFloor
	}
	for i, f := range c.Floors {
		at := fmt.Sprintf("coverage.floors[%d]", i)
		switch {
		case len(f.Paths) == 0:
			return s, invalid(at+" has no paths", at)
		case f.Floor == nil:
			return s, invalid(at+" has no floor", at)
		}
		if err := checkPercent(*f.Floor, at+".floor"); err != nil {
			return s, err
		}
		for j, p := range f.Paths {
			if !doublestar.ValidatePattern(p) {
				key := fmt.Sprintf("%s.paths[%d]", at, j)
				return s, invalid(key+" is no pattern: "+p, key)
			}
		}
		s.Floors = append(s.Floors, domain.Floor{Paths: f.Paths, Percent: *f.Floor})
	}
	return s, nil
}

func checkPercent(v float64, key string) error {
	if v < 0 || v > 100 {
		return invalid(fmt.Sprintf("%s is %v, which is no percentage", key, v), key)
	}
	return nil
}

// invalid is config.invalid for a coverage key that cannot be used.
func invalid(reason, key string) error {
	return cli.NewProblem(cli.CodeUsage, "config.invalid", "itos-cc.yaml: "+reason,
		"Fix it: coverage takes scenario_command, binaries, default_floor, a percentage, and floors, a list of entries with paths, doublestar globs of a package's folder from the module root, and floor.").
		With("file", "itos-cc.yaml").With("key", key)
}
