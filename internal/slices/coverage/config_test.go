package coverage

import (
	"strings"
	"testing"

	"github.com/donvargax/itos-cc/internal/cli"
)

func TestParseSettingsReadsTheCoverageKey(t *testing.T) {
	s, err := ParseSettings([]byte(`
coverage:
  scenario_command: go test ./features
  binaries: ["./cmd/..."]
  default_floor: 50
  floors:
    - paths: ["a", "internal/**/domain"]
      floor: 80
`))
	if err != nil || s.ScenarioCommand != "go test ./features" || s.Binaries[0] != "./cmd/..." || *s.Default != 50 ||
		len(s.Floors) != 1 || s.Floors[0].Percent != 80 || len(s.Floors[0].Paths) != 2 {
		t.Fatalf("settings %+v, %v", s, err)
	}
	if s, err := ParseSettings(nil); err != nil || s.Default != nil || len(s.Floors) != 0 {
		t.Fatalf("no text: %+v, %v", s, err)
	}
}

func TestParseSettingsRefusesWhatItCannotUse(t *testing.T) {
	for text, key := range map[string]string{
		"coverage:\n  default_floor: 101\n":                          "coverage.default_floor",
		"coverage:\n  floors:\n    - floor: 5\n":                     "coverage.floors[0]",
		"coverage:\n  floors:\n    - paths: [a]\n":                   "coverage.floors[0]",
		"coverage:\n  floors:\n    - paths: [a]\n      floor: -1\n":  "coverage.floors[0].floor",
		"coverage:\n  floors:\n    - paths: ['[']\n      floor: 5\n": "coverage.floors[0].paths[0]",
	} {
		_, err := ParseSettings([]byte(text))
		p, ok := err.(*cli.Problem)
		if !ok || !strings.Contains(p.Message, key) {
			t.Errorf("%q: %v, want a problem naming %s", text, err, key)
		}
	}
}
