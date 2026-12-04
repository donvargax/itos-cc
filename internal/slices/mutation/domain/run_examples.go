package domain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"

	"github.com/donvargax/itos-cc/internal/snapshot"
)

// ExamplesLanguage is the language a feature file's snapshot records.
const ExamplesLanguage = "gherkin"

// RunExamples judges the Examples cells of the feature files at paths, each
// absolute: a mutant writes its file's mutated text into a worker's copy and
// runs its outline through opt.Listed, the listed tests, with the outline's
// ID alone. It is killed when that run fails and survives when it passes.
// The outline's run without a mutant is its baseline, which bounds its
// mutants' runs; one that fails leaves the file undecided, as a source's
// does. Each file's snapshot is written once all its mutants are decided.
func RunExamples(ctx context.Context, paths []string, opt Options) ([]FileResult, error) {
	if opt.Listed == nil {
		return nil, errors.New("mutation.tests is not configured")
	}
	pool, failure := opt.WorkerFactory.Open(ctx, MutationRun, max(1, opt.Workers))
	if failure != nil {
		return nil, failure
	}
	var err error
	defer func() {
		if failure := pool.Close(ctx); failure != nil && err == nil {
			err = failure
		}
	}()
	var results []FileResult
	for _, path := range paths {
		var r FileResult
		if r, err = runExamplesFile(ctx, pool, path, opt); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, err
}

type exampleJob struct {
	outline int
	cell    int
}

func runExamplesFile(ctx context.Context, pool WorkerPool, path string, opt Options) (FileResult, error) {
	rel, key := relativeName(opt.Dir, path), snapshot.Key(opt.Root, path)
	src, ok := opt.Surroundings.Read(ctx, path)
	if !ok {
		return FileResult{}, SnapshotReadFailure{Key: key, Cause: errors.New("cannot read " + rel)}
	}
	outlines := ExampleOutlines(src)
	result := FileResult{Rel: rel, Functions: len(outlines), Baseline: "passed"}
	factors := Factors{Timeout: opt.TimeoutFactor, Output: opt.OutputFactor, Memory: opt.MemoryFactor}
	limits := make([]Limits, len(outlines))
	first := pool.Worker(0)
	for i, o := range outlines {
		r, err := first.Run(ctx, opt.Listed.Command([]string{o.Function}), nil, Limits{})
		if err != nil {
			return result, err
		}
		if !r.Passed {
			result.Baseline, result.BaselineFailed, result.BaselineOutput = "failed", true, r.Kept()
			return result, nil
		}
		limits[i] = factors.LimitsOf(r.Usage())
	}
	outcomes := make([][]MutantResult, len(outlines))
	var jobs []exampleJob
	for i, o := range outlines {
		outcomes[i] = make([]MutantResult, len(o.Cells))
		for j := range o.Cells {
			jobs = append(jobs, exampleJob{i, j})
		}
	}
	queue := make(chan exampleJob)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	for w := range max(1, opt.Workers) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			worker := pool.Worker(w)
			for j := range queue {
				o, cell := outlines[j.outline], outlines[j.outline].Cells[j.cell]
				site := Site{Start: cell.Start, End: cell.End, Line: cell.Line, Column: cell.Column, Statement: cell.Line, Original: cell.Original, Replacement: cell.Replacement}
				r, err := worker.Run(ctx, opt.Listed.Command([]string{o.Function}), &Mutation{Path: path, Source: src, Site: site}, limits[j.outline])
				mu.Lock()
				if err != nil && firstErr == nil {
					firstErr = err
				}
				outcomes[j.outline][j.cell] = MutantResult{Site: site, Function: o.Function, Outcome: Judged(r), Limit: r.OverLimit, Scope: ScopeListed, Tests: []string{o.Function}}
				mu.Unlock()
			}
		}()
	}
	for _, j := range jobs {
		select {
		case queue <- j:
		case <-ctx.Done():
		}
	}
	close(queue)
	wg.Wait()
	if firstErr != nil {
		return result, firstErr
	}
	if err := context.Cause(ctx); err != nil {
		return result, err
	}
	snap := Snapshot{Version: snapshot.Version, File: key, Language: ExamplesLanguage, Units: []UnitResult{}}
	for i, o := range outlines {
		sum := sha256.Sum256([]byte(o.Text))
		unit := UnitResult{Name: o.Function, Hash: hex.EncodeToString(sum[:]), StartLine: o.Start, EndLine: o.End, Sites: len(o.Cells)}
		for _, m := range outcomes[i] {
			unit.Mutants = append(unit.Mutants, Mutant{Line: m.Line, Column: m.Column, Offset: int(m.Start), Original: m.Original, Replacement: m.Replacement, Outcome: m.Outcome, Limit: m.Limit, Scope: m.Scope, Tests: m.Tests})
			if Noticed(m.Outcome) {
				unit.Killed++
			} else {
				unit.Survived++
			}
			result.Ran++
			result.Mutants = append(result.Mutants, m)
		}
		snap.Units = append(snap.Units, unit)
	}
	snap.Listed = map[string]string{}
	for _, o := range outlines {
		snap.Listed[o.Function] = ""
	}
	result.Snapshot = snap
	if failure := opt.Store.Write(ctx, key, snap); failure != nil {
		return result, failure
	}
	return result, nil
}
