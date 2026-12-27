package domain

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/donvargax/itos-cc/internal/lang"
)

// FreshSelectedPaths orders actual selected files before command observation.
func FreshSelectedPaths(plan *FreshPlan) []string {
	var paths []string
	for _, c := range plan.Selected {
		if !slices.Contains(paths, c.Path) {
			paths = append(paths, c.Path)
		}
	}
	sort.Strings(paths)
	return paths
}

func frozenCommand(root, rel string, c Command) error {
	local, err := filepath.Rel(root, c.Dir)
	if err != nil || local == ".." || strings.HasPrefix(local, ".."+string(filepath.Separator)) || filepath.IsAbs(local) {
		return fmt.Errorf("own-test command of %s leaves the frozen root: export path escapes private tree: %q", rel, c.Dir)
	}
	return nil
}

// AddFreshDefinitionBaselines adds the baselines of the selected sites of
// f, the frozen file at rel, whose command c is chosen by definition: one
// for each distinct set of reaching tests, and one with no command for the
// sites no test reaches, which are uncovered.
func AddFreshDefinitionBaselines(ctx context.Context, baselines []FreshBaseline, definitions *Definitions, plan *FreshPlan, f *lang.File, rel string, c Command) ([]FreshBaseline, error) {
	if err := frozenCommand(plan.FrozenRoot, rel, c); err != nil {
		return nil, err
	}
	for _, candidate := range plan.Selected {
		if candidate.Path != rel {
			continue
		}
		tests, err := definitions.Tests(ctx, f, candidate.Site.Unit, c.Dir)
		if err != nil {
			return nil, err
		}
		command := c
		command.PerDefinition = false
		if len(tests) > 0 {
			command = DefinitionCommand(c, tests)
		}
		i := slices.IndexFunc(baselines, func(b FreshBaseline) bool { return len(b.Sites) > 0 && b.Command.Key() == command.Key() })
		if i < 0 {
			i = len(baselines)
			baselines = append(baselines, FreshBaseline{Command: command})
		}
		if !slices.Contains(baselines[i].Paths, rel) {
			baselines[i].Paths = append(baselines[i].Paths, rel)
		}
		baselines[i].Sites = append(baselines[i].Sites, candidate.Identity)
	}
	return baselines, nil
}

// AddFreshBaseline preserves command deduplication after each real observation.
func AddFreshBaseline(baselines []FreshBaseline, root, rel string, c Command) ([]FreshBaseline, error) {
	spec := lang.Detect(rel)
	if spec == nil {
		return nil, fmt.Errorf("selected file %s has no supported language", rel)
	}
	if c.RunsNothing() && (spec.Name == "python" || spec.Name == "kotlin" || spec.Name == "dart") {
		return baselines, nil
	}
	if len(c.Args) == 0 {
		return nil, fmt.Errorf("selected file %s has no own-test command", rel)
	}
	if err := frozenCommand(root, rel, c); err != nil {
		return nil, err
	}
	for i := range baselines {
		if baselines[i].Command.Key() == c.Key() {
			baselines[i].Paths = append(baselines[i].Paths, rel)
			return baselines, nil
		}
	}
	return append(baselines, FreshBaseline{Command: c, Paths: []string{rel}}), nil
}
