// Package porttest is the fuzz domain's own fake of its Toolchain port: a
// module's targets declared as data, each run recorded.
package porttest

import (
	"context"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/donvargax/itos-cc/internal/slices/fuzz/domain"
)

// Target is a Fuzz function of a package of the fake module.
type Target struct {
	// Dir is the package's folder from the module root, "." for the root.
	Dir string
	// Name is the target's name.
	Name string
	// Input is what the failing input a run of the target writes holds,
	// "" for a target that passes.
	Input string
	// Elapsed is how long a run of the target takes.
	Elapsed time.Duration
}

// Seed is the name of the failing input's file a fake run writes.
const Seed = "0a1b2c3d"

// Toolchain is a module's go tool: the targets it holds, in the order go
// lists them, and what was run.
type Toolchain struct {
	Module string
	Held   []Target
	// Err is what every call fails with, when set.
	Err error
	// Ran is each run's package, target and fuzztime, as "pkg target 2s".
	Ran []string
}

var _ domain.Toolchain = (*Toolchain)(nil)

func (t *Toolchain) importPath(dir string) string {
	if dir == "." {
		return t.Module
	}
	return t.Module + "/" + dir
}

// Packages are the folders holding a target, sorted as go list does, those
// the patterns name: ./..., ./dir, ./dir/..., or an import path; none is ./....
func (t *Toolchain) Packages(_ context.Context, patterns []string) ([]domain.Package, error) {
	if t.Err != nil {
		return nil, t.Err
	}
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	var dirs []string
	for _, target := range t.Held {
		if !slices.Contains(dirs, target.Dir) {
			dirs = append(dirs, target.Dir)
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return t.importPath(dirs[i]) < t.importPath(dirs[j]) })
	var packages []domain.Package
	for _, dir := range dirs {
		for _, pattern := range patterns {
			if matches(pattern, dir) {
				packages = append(packages, domain.Package{Path: t.importPath(dir), Dir: dir})
				break
			}
		}
	}
	return packages, nil
}

func matches(pattern, dir string) bool {
	pattern = path.Clean(pattern)
	switch {
	case pattern == "...":
		return true
	case strings.HasSuffix(pattern, "/..."):
		root := strings.TrimSuffix(pattern, "/...")
		return root == "." || dir == root || strings.HasPrefix(dir, root+"/")
	}
	return dir == pattern
}

// Targets are the names of the package's targets.
func (t *Toolchain) Targets(_ context.Context, pkg domain.Package) ([]string, error) {
	if t.Err != nil {
		return nil, t.Err
	}
	var names []string
	for _, target := range t.Held {
		if target.Dir == pkg.Dir {
			names = append(names, target.Name)
		}
	}
	return names, nil
}

// Fuzz is the run of one target: a failing one writes its input under the
// package's testdata/fuzz.
func (t *Toolchain) Fuzz(_ context.Context, pkg domain.Package, name string, fuzztime time.Duration) (domain.Outcome, error) {
	if t.Err != nil {
		return domain.Outcome{}, t.Err
	}
	t.Ran = append(t.Ran, pkg.Path+" "+name+" "+fuzztime.String())
	for _, target := range t.Held {
		if target.Dir != pkg.Dir || target.Name != name {
			continue
		}
		out := domain.Outcome{Elapsed: target.Elapsed}
		if target.Input != "" {
			out.Failed = true
			out.Inputs = []domain.Input{{Path: path.Join(pkg.Dir, "testdata", "fuzz", name, Seed), Contents: target.Input}}
		}
		return out, nil
	}
	return domain.Outcome{}, nil
}
