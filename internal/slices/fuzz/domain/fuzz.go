// Package domain is the fuzz command group's application, knowing no UI,
// encoding or exit code: it lists the Fuzz targets of a Go module's packages
// and runs each one alone, through a Toolchain port, never stopping at a
// failing target.
package domain

import (
	"context"
	"time"
)

// Package is a Go package of the module: its import path, and its folder
// from the project's root as a slash path, "." for the root's.
type Package struct {
	Path string
	Dir  string
}

// Input is a failing input a fuzz run wrote: the path of its file from the
// project's root, which a person commits as a regression seed, and what the
// file holds.
type Input struct {
	Path     string `json:"path"`
	Contents string `json:"contents"`
}

// Outcome is what one run of one target did.
type Outcome struct {
	// Failed is whether the run failed: a failing input, or a target that
	// would not build or run.
	Failed bool
	// Inputs are the failing inputs the run wrote.
	Inputs []Input
	// Elapsed is how long the run took.
	Elapsed time.Duration
}

// Toolchain is the go tool, run in the project's folder.
type Toolchain interface {
	// Packages are the packages the patterns name, the module's own for no
	// pattern.
	Packages(ctx context.Context, patterns []string) ([]Package, error)
	// Targets are the Fuzz targets of a package, in the order go lists them.
	Targets(ctx context.Context, pkg Package) ([]string, error)
	// Fuzz runs one target of a package alone for fuzztime. A target that
	// fails is an Outcome that Failed; an error is the tool itself failing.
	Fuzz(ctx context.Context, pkg Package, target string, fuzztime time.Duration) (Outcome, error)
}

// The outcomes of a target's run.
const (
	OK     = "ok"
	Failed = "failed"
)

// Result is one target's run.
type Result struct {
	Package    string  `json:"package"`
	Target     string  `json:"target"`
	Outcome    string  `json:"outcome"`
	DurationMS int64   `json:"duration_ms"`
	Inputs     []Input `json:"inputs"`
}

// Findings is where a run's failing inputs are recorded, a file appended to.
type Findings interface {
	Append(path, text string) error
}

// Run runs every Fuzz target of the packages the patterns name, each alone
// for fuzztime, in the packages' order, and returns every result. Each
// result is handed to each as its target ends. A failing target does not
// stop the next; only the tool failing, or ctx ending, does.
func Run(ctx context.Context, tc Toolchain, patterns []string, fuzztime time.Duration, each func(Result)) ([]Result, error) {
	packages, err := tc.Packages(ctx, patterns)
	if err != nil {
		return nil, err
	}
	results := []Result{}
	for _, pkg := range packages {
		targets, err := tc.Targets(ctx, pkg)
		if err != nil {
			return results, err
		}
		for _, target := range targets {
			outcome, err := tc.Fuzz(ctx, pkg, target, fuzztime)
			if ctx.Err() != nil {
				return results, context.Cause(ctx)
			}
			if err != nil {
				return results, err
			}
			r := Result{Package: pkg.Path, Target: target, Outcome: OK, DurationMS: outcome.Elapsed.Milliseconds(), Inputs: append([]Input{}, outcome.Inputs...)}
			if outcome.Failed {
				r.Outcome = Failed
			}
			results = append(results, r)
			each(r)
		}
	}
	return results, nil
}
