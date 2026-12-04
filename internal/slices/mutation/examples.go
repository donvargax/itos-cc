package mutation

import (
	"context"
	"path/filepath"
	"strings"

	mutants "github.com/donvargax/itos-cc/internal/slices/mutation/domain"
)

// splitFeatures separates the feature files from the other paths a run is
// given, in their order.
func splitFeatures(paths []string) (features, others []string) {
	for _, path := range paths {
		if strings.EqualFold(filepath.Ext(path), ".feature") {
			features = append(features, path)
		} else {
			others = append(others, path)
		}
	}
	return features, others
}

// runExamples judges the Examples values of the feature files a run was
// given, after the sources it was given beside them, if any: the sources'
// run is Run's own, the feature files' mutants run through mutation.tests
// (mutants.RunExamples). A project without it cannot judge a feature file.
func (h Handler) runExamples(ctx context.Context, q RunQuery, cfg *mutants.Config, features, others []string) (RunFound, error) {
	if cfg.Tests == nil {
		return RunFound{Root: cfg.Selection.Root}, ExamplesNeedTests{Path: features[0]}
	}
	found := RunFound{Root: cfg.Selection.Root, Ran: true}
	if len(others) > 0 {
		q.Paths = others
		var err error
		if found, err = h.Run(ctx, q); err != nil || found.Gaps != nil || found.Interrupted != nil {
			return found, err
		}
		found.Ran = true
	}
	if err := h.runBound(q); err != nil {
		return found, err
	}
	paths := make([]string, len(features))
	for i, path := range features {
		paths[i] = sourcePath(h.Dir, path)
	}
	results, err := mutants.RunExamples(ctx, paths, mutants.Options{
		Store: h.Snapshots, Tree: h.Tree, Surroundings: h.Surroundings, Root: found.Root, Dir: h.Dir,
		WorkerFactory: h.Workers, Workers: q.Workers,
		TimeoutFactor: q.TimeoutFactor, OutputFactor: q.OutputFactor, MemoryFactor: q.MemoryFactor,
		Progress: q.Progress,
		Listed:   &mutants.Listed{Root: found.Root, List: cfg.Tests.List, All: cfg.Tests.All, Select: cfg.Tests.Select},
	})
	if err != nil {
		return found, ranInto(err)
	}
	found.Results = append(found.Results, results...)
	return found, nil
}
