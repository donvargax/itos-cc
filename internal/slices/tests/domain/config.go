package domain

import (
	"errors"
	"fmt"
	"regexp"

	"go.yaml.in/yaml/v4"
)

// ConfigFile is the project's settings file, whose tests key the tests
// command reads.
const ConfigFile = "itos-cc.yaml"

// ErrConfig is a tests key of itos-cc.yaml that cannot be read.
var ErrConfig = errors.New("the tests key of itos-cc.yaml cannot be read")

// Config is what itos-cc.yaml says about the tests command: each language's
// scenario command template, by the language's key, "" for the default.
type Config struct {
	Scenarios map[string]string
}

var placeholder = regexp.MustCompile(`\{[^{}]*\}`)

// ParseConfig reads the tests key of itos-cc.yaml's text: tests.<language>.
// scenarios, a template that holds only the placeholders {tags}, {ids} and
// {report}. The rest of the file is for the commands that read it.
func ParseConfig(text []byte) (Config, error) {
	var raw struct {
		Tests map[string]struct {
			Scenarios *string `yaml:"scenarios"`
		} `yaml:"tests"`
	}
	if err := yaml.Unmarshal(text, &raw); err != nil {
		return Config{}, errors.Join(ErrConfig, err)
	}
	c := Config{Scenarios: map[string]string{}}
	for language, set := range raw.Tests {
		if set.Scenarios == nil {
			continue
		}
		for _, p := range placeholder.FindAllString(*set.Scenarios, -1) {
			if p != "{tags}" && p != "{ids}" && p != "{report}" {
				return Config{}, fmt.Errorf("%w: tests.%s.scenarios holds %s, and only {tags}, {ids} and {report} are placeholders", ErrConfig, language, p)
			}
		}
		c.Scenarios[language] = *set.Scenarios
	}
	return c, nil
}
