package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/donvargax/itos-cc/internal/lang"
	"github.com/donvargax/itos-cc/internal/metricsdir"
	"github.com/donvargax/itos-cc/internal/slices/graph"
	"github.com/donvargax/itos-cc/internal/slices/mutation/adapters/settings"
	"github.com/donvargax/itos-cc/internal/slices/mutation/adapters/snapshots"
	mutation "github.com/donvargax/itos-cc/internal/slices/mutation/domain"
)

// graphMutation binds graph's Mutation port to the judgment the mutation
// slice exports (mutation.Graph), so graph imports nothing of that slice
// and check's rule stays its own (q-95 D1): a snapshot is named as the
// slice's snapshots adapter names it, and a project's listed support files
// are those the settings at its root, read by the slice's settings adapter
// (Settings), list.
type graphMutation struct {
	judge    mutation.Graph
	settings func(ctx context.Context, root string) (*mutation.Config, error)
}

var _ graph.Mutation = graphMutation{}

// newGraphMutation is graph's Mutation port over the snapshot readers, the
// toolchain and the fingerprints cmd chose, reading the settings at each
// project's root from the disk; a missing one is refused.
func newGraphMutation(snapshotReaders func(root string) mutation.MutationSnapshotReader, toolchain mutation.Toolchain, fingerprints mutation.Fingerprints) (graphMutation, error) {
	judge := mutation.Graph{Snapshots: snapshotReaders, Toolchain: toolchain, Fingerprints: fingerprints}
	if err := judge.Bound(); err != nil {
		return graphMutation{}, err
	}
	return graphMutation{judge: judge, settings: settingsAt}, nil
}

// settingsAt is the settings at the project root root, read from the disk.
// Nothing it asks a context could cancel.
func settingsAt(_ context.Context, root string) (*mutation.Config, error) {
	return settings.LoadFrom(root)
}

// GraphMutation is graph's Mutation port for the project the working
// directory is in, a slice's Ports method: mutation's judgment over the
// snapshot reader of the project's root, its toolchain and fingerprints,
// and its settings as mutation reads them; a missing binding is refused.
func (a adapters) GraphMutation() (graph.Mutation, error) {
	m, err := newGraphMutation(func(string) mutation.MutationSnapshotReader { return a.SnapshotReader }, a.Toolchain, a.Fingerprints)
	if err != nil {
		return nil, err
	}
	if a.Settings == nil {
		return nil, errors.New("graph settings binding is missing")
	}
	m.settings = func(ctx context.Context, _ string) (*mutation.Config, error) {
		config, failure := a.Settings.Read(ctx)
		if failure != nil {
			return nil, failure
		}
		return config, nil
	}
	return m, nil
}

// RepositoryOrigin is the URL of the git remote origin of the repository
// at root, "" for none, a slice's Ports method.
func (a adapters) RepositoryOrigin(ctx context.Context, root string) string {
	return a.Origin(ctx, root)
}

// GraphConfig is the text of itos-cc.yaml in the project's folder, nil when there is none,
// a slice's Ports method: graph reads its graph.levels from it.
func (a adapters) GraphConfig(ctx context.Context, _ string) ([]byte, error) {
	if a.Files == nil {
		return nil, errors.New("graph config binding is missing")
	}
	text, _, err := a.Files.Read(ctx, settings.File)
	return text, err
}

// GraphBaseline is the text of the saved graph at name, a path from root, a
// slice's Ports method: graph compares with it. A file that is the graph.json
// the command writes, by a link or another spelling, is refused, so it is
// never written over.
func (a adapters) GraphBaseline(ctx context.Context, root, name string) ([]byte, error) {
	if a.Files == nil {
		return nil, errors.New("graph baseline binding is missing")
	}
	text, found, err := a.Files.Read(ctx, name)
	switch {
	case err != nil:
		return nil, err
	case !found:
		return nil, errors.New("there is no such file")
	case sameFile(filepath.Join(root, filepath.FromSlash(name)), filepath.Join(metricsdir.DirOf(root), "graph.json")):
		return nil, errors.New("it is the graph this command writes")
	}
	return text, nil
}

// sameFile is whether a and b are one file on the disk.
func sameFile(a, b string) bool {
	left, errLeft := os.Stat(a)
	right, errRight := os.Stat(b)
	return errLeft == nil && errRight == nil && os.SameFile(left, right)
}

// Facts is f's facts, as mutation judges them.
func (g graphMutation) Facts(f *lang.File) any { return mutation.GraphFactsOf(f) }

// SnapshotPath is the file under top's .metrics that the snapshots adapter
// reads key's snapshot from.
func (graphMutation) SnapshotPath(top, key string) string {
	return filepath.Join(metricsdir.DirOf(top), snapshots.MutationName(key))
}

// Snapshot is key's snapshot, nil for none.
func (g graphMutation) Snapshot(ctx context.Context, top, key string) (any, error) {
	snap, err := g.judge.Snapshot(ctx, top, key)
	if err != nil {
		return nil, err
	}
	return snap, nil
}

// Support is the hashes of the support files of the tests the settings at
// top list, nil when they list none or cannot be read.
func (g graphMutation) Support(ctx context.Context, top string) map[string]string {
	cfg, err := g.settings(ctx, top)
	if err != nil || cfg.Tests == nil {
		return nil
	}
	return g.judge.Support(ctx, top, cfg.Tests.Support)
}

// Tests is the hashes of tests, as a snapshot records them.
func (g graphMutation) Tests(ctx context.Context, top string, tests []string) (map[string]string, error) {
	hashes, failure := g.judge.Fingerprints.Tests(ctx, top, tests)
	if failure != nil {
		return nil, failure
	}
	return hashes, nil
}

// Judge is mutation check's verdict on each function of file.
func (g graphMutation) Judge(ctx context.Context, file graph.Judged) []graph.UnitMutation {
	snap, _ := file.Snapshot.(*mutation.Snapshot)
	facts, _ := file.Facts.(mutation.GraphFacts)
	verdicts := g.judge.Judge(ctx, file.Top, file.Path, snap, facts, file.Tests, file.Support)
	out := make([]graph.UnitMutation, len(verdicts))
	for i, v := range verdicts {
		out[i] = graph.UnitMutation(v)
	}
	return out
}
