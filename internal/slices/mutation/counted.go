package mutation

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/donvargax/itos-cc/internal/coverage"
	covport "github.com/donvargax/itos-cc/internal/coverage/port"
	"github.com/donvargax/itos-cc/internal/lang"
	mutants "github.com/donvargax/itos-cc/internal/slices/mutation/domain"
)

// CountedQuery carries a counted run's domain values once: the paths, the
// --since ref and the seed as written, "" when omitted, the budget, or the
// sites named instead of a draw (--site), a position's file as written,
// whether they are judged by their own tests alone (--own-tests), how many
// times each trial runs (--repeat), the scope its trials run, how
// uncovered sites judge and the run's limits. Progress is where its
// observations go as they happen, its report among them.
type CountedQuery struct {
	Paths        []string
	Since, Seed  string
	Count        int
	Sites        []mutants.FreshSite
	OwnTestsOnly bool
	// NoCoverageCache measures the listed tests' reach with no entry of
	// the cache read.
	NoCoverageCache          bool
	Repeat                   int
	AllTests                 bool
	FailUncovered, LinesOnly bool
	Workers                  int
	TimeoutFactor            float64
	OutputFactor             float64
	MemoryFactor             float64
	Progress                 CountedProgress
}

// CountedProgress receives a counted run's observations while it works:
// each run event, the inputs whose uncommitted changes it leaves unjudged
// once it has frozen commit, when there are any, and its report once it is
// as complete as it gets, under the run's own context, while the run still
// owns its frozen inputs.
type CountedProgress interface {
	mutants.Progress
	Unjudged(commit string, paths []string)
	// NotBuilt receives the committed Go sources only another system
	// builds, whose sites the run selects none of, once it has planned.
	NotBuilt(files []mutants.NotBuilt)
	Counted(ctx context.Context, found CountedFound)
}

// CountedFound is a counted run's report and what stopped it: an interrupt
// (its cause) before any trial, preparation failing at a stage, the
// integration coverage strict coverage could not measure, or, once its
// trials ran, the stale exceptions and the plan and preparation strict Go
// coverage is judged by.
type CountedFound struct {
	Report             *countedResult
	Interrupted        error
	PreparationStage   string
	PreparationFailure mutants.FreshFailure
	Integration        []coverage.Unmeasured
	Judged             bool
	Stale              []mutants.StaleException
	Plan               *mutants.FreshPlan
	Prep               *mutants.FreshPreparation
	Strict, StrictGo   bool
	LinesOnly          bool
	// Uncovered is what the run judged uncovered by, "" for none.
	Uncovered string
	// Named is whether the sites were named (--site): an uncovered one
	// fails the run, strict or not.
	Named bool
}

// Counted judges at most Count committed sites freshly, drawn with the seed
// from the HEAD commit's inputs. It writes no snapshot, annotation or
// coverage cache. It observes in the cmd handler's order: the repository's
// top level, the paths from the working directory, then under its own
// context, which an interrupt cancels, the plan, preparation, strict
// integration coverage, the exceptions and the trials. A refusal is a
// Failure the UI words; the report reaches Progress before the frozen
// inputs are released.
func (h Handler) Counted(ctx context.Context, q CountedQuery) error {
	result := &countedResult{Selected: []countedSite{}, Subjects: countedSubjects{Judged: []countedSubject{}, Omitted: []countedSubject{}},
		Stages: []preparationStage{}, OwnTests: q.OwnTestsOnly}
	if h.Repository == nil {
		return errors.New("mutation repository binding is missing")
	}
	named := len(q.Sites) > 0
	flag, bounds := "--count", countedBounds
	if named {
		flag, bounds = "--site", namedBounds
	}
	root, err := h.Repository(ctx)
	if err != nil {
		return CountedNoGit{Cause: err, Flag: flag}
	}
	paths, err := h.countedPaths(ctx, root, q.Paths)
	if err != nil {
		return err
	}
	sites, err := h.namedSites(ctx, root, q.Sites)
	if err != nil {
		return err
	}
	fresh := h.Fresh
	if fresh == nil {
		return errors.New("mutation Fresh binding is missing")
	}
	plan, planFailure := fresh.Plan(ctx, mutants.FreshRequest{Root: root, Paths: paths, Since: q.Since, Count: q.Count, Seed: q.Seed, Sites: sites, OwnTestsOnly: q.OwnTestsOnly})
	if planFailure != nil {
		if ctx.Err() != nil {
			result.Sampling = countedSampling{Budget: q.Count, Assurance: "sampled", Completion: "interrupted",
				Stop: "interrupted while planning the selection", Bounds: bounds, Uncommitted: []string{}}
			q.present(ctx, CountedFound{Report: result, Interrupted: context.Cause(ctx)})
			return nil
		}
		return CountedPlanFailed{Since: q.Since, Failure: planFailure, Flag: flag}
	}
	defer fresh.Release(ctx, plan)
	if !q.NoCoverageCache && h.CoverageCache != nil {
		// A counted run reads what a complete run of the same inputs
		// measured of the listed tests, and writes nothing (MUT-185).
		var progress mutants.Progress
		if q.Progress != nil {
			progress = q.Progress
		}
		plan.ListedReuse = &mutants.ListedReuse{Cache: h.CoverageCache, Progress: progress}
	}
	s := &result.Sampling
	budget := q.Count
	if named {
		budget = len(plan.Selected)
	}
	*s = countedSampling{Budget: budget, Eligible: len(plan.Eligible), Selected: len(plan.Selected), Omitted: len(plan.Omitted),
		Seed: plan.Seed, Algorithm: plan.Algorithm, Commit: plan.Commit, Since: plan.SinceRef, SinceBase: plan.SinceBase,
		Assurance: "sampled", Completion: "completed", Bounds: bounds, Uncommitted: plan.UncommittedInputs()}
	for _, n := range plan.Named {
		result.Named = append(result.Named, countedNamed{Argument: n.Argument, Identities: n.Identities})
	}
	if len(s.Uncommitted) > 0 && q.Progress != nil {
		q.Progress.Unjudged(plan.Commit, s.Uncommitted)
	}
	for _, f := range plan.NotBuilt {
		result.NotBuilt = append(result.NotBuilt, notBuiltFile{File: f.Path, Platform: f.Platform.String()})
	}
	if len(plan.NotBuilt) > 0 && q.Progress != nil {
		q.Progress.NotBuilt(plan.NotBuilt)
	}
	result.Subjects = countedSubjectsOf(plan)
	for _, c := range plan.Selected {
		result.Selected = append(result.Selected, countedSite{Identity: c.Identity, File: c.Path, Line: c.Site.Line, Column: c.Site.Column,
			Function: c.Function, Original: c.Site.Original, Replacement: c.Site.Replacement, State: "unattempted"})
	}
	uncovered := plan.Checks.UncoveredFor(uncoveredFlag(q.FailUncovered, q.LinesOnly), q.Since != "")
	q.FailUncovered, q.LinesOnly = uncovered != "", uncovered == mutants.UncoveredLines
	strict := q.FailUncovered
	strictGo := strict && hasGoUnit(plan.Units)
	if len(plan.Eligible) == 0 {
		s.Assurance, s.Completion = "not-applicable", "not-applicable"
	}
	if len(plan.Eligible) == 0 && !strictGo {
		result.Stages = append(result.Stages, preparationStage{Name: "preparation", State: "skipped"})
		q.present(ctx, CountedFound{Report: result})
		return nil
	}

	scope := covport.OwnTests
	if q.AllTests {
		scope = covport.AllTests
	}
	// One owner, so preparation and trials share one run-abort cleanup
	// deadline.
	prep, prepFailure := fresh.Prepare(ctx, plan, scope)
	if prep != nil {
		for _, stage := range prep.Stages {
			result.Stages = append(result.Stages, preparationStage{Name: stage.Name, State: stage.State, Error: stage.Error})
		}
	}
	if prepFailure != nil {
		failed := "preparation"
		if prep != nil && len(prep.Stages) > 0 {
			failed = prep.Stages[len(prep.Stages)-1].Name
		}
		if ctx.Err() != nil {
			s.Completion, s.Stop = "interrupted", "interrupted during preparation, at "+failed
			q.present(ctx, CountedFound{Report: result, Interrupted: context.Cause(ctx)})
			return nil
		}
		if s.Completion != "not-applicable" {
			s.Completion = "stopped"
		}
		s.Stop = "preparation failed at " + failed
		q.present(ctx, CountedFound{Report: result, PreparationStage: failed, PreparationFailure: prepFailure})
		return nil
	}
	mutants.ReportFreshBaselines(q.Progress, prep.Baselines, mutants.Factors{Timeout: q.TimeoutFactor, Output: q.OutputFactor, Memory: q.MemoryFactor})

	if strict {
		// A collector that could not measure the processes the tests
		// start fails a strict run where its language has a mutant to
		// judge, as a complete run does (integrationToJudge).
		var files []string
		for _, c := range plan.Selected {
			files = append(files, filepath.Join(plan.FrozenRoot, filepath.FromSlash(c.Path)))
		}
		if gaps := h.integrationToJudge(prep.Report, files); len(gaps) > 0 {
			s.Completion, s.Stop = "stopped", "integration coverage could not be measured"
			q.present(ctx, CountedFound{Report: result, Integration: gaps})
			return nil
		}
	}

	exceptions, exceptionErr := mutants.PlanExceptions(ctx, plan, prep.Exceptions, h.Tree, h.Surroundings)
	if exceptionErr != nil {
		return exceptionErr
	}
	stale := slices.Clone(exceptions.Stale)
	if err := h.trials(ctx, q, plan, prep, exceptions, result, &stale); err != nil {
		return err
	}
	interrupted := ctx.Err() != nil
	found := CountedFound{Report: result, Judged: true, Stale: stale, Plan: plan, Prep: prep, Strict: strict, StrictGo: strictGo, LinesOnly: q.LinesOnly, Uncovered: uncovered, Named: named}
	if interrupted {
		s.Completion, s.Stop = "interrupted", "interrupted while selected sites were judged"
		found.Interrupted = context.Cause(ctx)
	}
	for _, site := range result.Selected {
		switch {
		case s.Stop != "":
		case site.State == "failed" || site.State == "unattempted":
			s.Completion, s.Stop = "stopped", "a selected trial could not run"
		case site.State == "blocked":
			s.Completion, s.Stop = "stopped", "the listed tests a selected site needs fail without any mutant"
		}
	}
	q.present(ctx, found)
	return nil
}

// present hands found to Progress, when there is one.
func (q CountedQuery) present(ctx context.Context, found CountedFound) {
	if q.Progress != nil {
		q.Progress.Counted(ctx, found)
	}
}

// trials judges each selected site that has a clean baseline and is not
// uncovered, recording each site's state, its stages and the stale
// exceptions its outcome makes in result and stale.
func (h Handler) trials(ctx context.Context, q CountedQuery, plan *mutants.FreshPlan, prep *mutants.FreshPreparation, exceptions *mutants.FreshExceptions, result *countedResult, stale *[]mutants.StaleException) error {
	s := &result.Sampling
	var listed *mutants.Listed
	if prep.Tests != nil {
		listed = &mutants.Listed{Root: plan.FrozenRoot, Select: prep.Tests.Select}
	}
	var trials []mutants.FreshTrial
	var trialSites []int
	for i, c := range plan.Selected {
		path := filepath.Join(plan.FrozenRoot, filepath.FromSlash(c.Path))
		site := &result.Selected[i]
		line := prep.Report.SiteLine(path, c.Site.Line, c.Site.Statement)
		if countedUncovered(prep.Report, path, line) {
			site.State, site.Outcome = "uncovered", mutants.Uncovered
			continue
		}
		var reach []string
		if listed != nil {
			reach = prep.Report.LineTests(path, line)
		}
		baseline, ok := baselineOf(prep.Baselines, c)
		if ok && len(baseline.Sites) > 0 && baseline.Command.RunsNothing() {
			// No test reaches its definition.
			site.State, site.Outcome = "uncovered", mutants.Uncovered
			continue
		}
		if !ok && len(reach) > 0 {
			// Preparation runs no own baseline for a Python or Kotlin file
			// whose own tests run nothing, as no own test reaches it: its
			// mutant goes straight to the listed tests that reach its line,
			// after their selection's clean baseline, as a complete run
			// judges it.
			baseline, ok = mutants.FreshBaseline{Paths: []string{c.Path}}, true
		}
		if !ok {
			site.State, site.Reason = "failed", "no clean baseline was prepared for its file"
			continue
		}
		trials = append(trials, mutants.FreshTrial{Candidate: c, Baseline: baseline, Reach: reach})
		trialSites = append(trialSites, i)
	}
	if len(trials) == 0 {
		result.Stages = append(result.Stages, preparationStage{Name: "trials", State: "skipped"})
		return nil
	}
	factory := h.FreshWorkers
	if factory == nil {
		return errors.New("mutation Workers binding is missing")
	}
	var progress mutants.Progress
	if q.Progress != nil {
		progress = q.Progress
	}
	results, err := mutants.RunFreshTrials(ctx, plan, trials, mutants.FreshTrialOptions{
		WorkerFactory: factory,
		Workers:       q.Workers, TimeoutFactor: q.TimeoutFactor, OutputFactor: q.OutputFactor, MemoryFactor: q.MemoryFactor,
		Scope:  mutants.RunScope("", q.AllTests),
		Listed: listed, Tree: h.Tree, Toolchain: h.Toolchain, Progress: progress, Repeat: q.Repeat, Exceptions: exceptions})
	if err != nil {
		return err
	}
	trialStage := preparationStage{Name: "trials", State: "complete"}
	var selectionStage *preparationStage
	for n, r := range results {
		site := &result.Selected[trialSites[n]]
		for _, stage := range r.Stages {
			site.Stages = append(site.Stages, countedStage{Name: stage.Name, State: stage.State, Outcome: stage.Outcome, Tests: stage.Tests, Error: stage.Error})
			switch {
			case stage.Name == "own" && stage.State == "complete",
				stage.Name == "listed" && stage.State == "complete" && !r.RanOwn():
				// The mutant ran: its trial spent the budget, whatever
				// its later stages could judge. A file no own test
				// reaches runs it under the listed tests alone.
				s.Executed++
			case stage.Name == "listed-baseline" && selectionStage == nil:
				selectionStage = &preparationStage{Name: stage.Name, State: stage.State, Error: stage.Error}
			case stage.Name == "listed-baseline" && stage.State == "failed" && selectionStage.State != "failed":
				selectionStage.State, selectionStage.Error = stage.State, stage.Error
			}
		}
		var cleanup mutants.WorkerCleanupFailed
		switch {
		case errors.As(r.Err, &cleanup):
			// Its owned cleanup did not finish: no outcome, and the run
			// reports the group.
			site.State, site.Reason = "cancelled", "its owned process group's cleanup did not finish"
			result.cleanups = append(result.cleanups, cleanup)
			continue
		case r.Err != nil && ctx.Err() != nil && len(r.Stages) == 0:
			// Never started: nothing is admitted after the abort.
			site.State = "unattempted"
			continue
		case r.Err != nil && ctx.Err() != nil:
			site.State, site.Reason = "cancelled", "the run was interrupted while it was judged"
			continue
		case r.Err != nil:
			site.State, site.Reason = "failed", r.Err.Error()
		case r.FailedSelection != nil:
			site.State, site.selection = "blocked", r.FailedSelection
			own := "it survived its own tests"
			if !r.RanOwn() {
				own = "no own test reaches its file"
			}
			site.Reason = fmt.Sprintf("%s, and its listed tests %s fail without any mutant, so they could not judge it",
				own, strings.Join(r.FailedSelection.IDs, " "))
		case r.Flaky():
			// Its runs gave outcomes not all alike: it counts as neither
			// killed nor survived, so no exception takes it, nor goes stale
			// by it, as a flaky mutant mutation run records.
			site.State, site.Outcome, site.Limit, site.Scope, site.Tests = "judged", r.Outcome, r.Limit, r.Scope, r.Tests
			site.Outcomes, site.Flaky = r.Outcomes, true
			continue
		default:
			site.State, site.Outcome, site.Limit, site.Scope, site.Tests = "judged", r.Outcome, r.Limit, r.Scope, r.Tests
			site.Outcomes = r.Outcomes
			reason, gone := exceptions.Judge(r.Trial.Candidate, r.Outcome)
			site.Excepted = reason
			if gone != nil {
				*stale = append(*stale, *gone)
			}
			continue
		}
		if trialStage.State == "complete" {
			trialStage.State, trialStage.Error = "failed", site.Reason
		}
	}
	if ctx.Err() != nil {
		trialStage.State, trialStage.Error = "aborted", context.Cause(ctx).Error()
	}
	if selectionStage != nil {
		result.Stages = append(result.Stages, *selectionStage)
	}
	result.Stages = append(result.Stages, trialStage)
	return nil
}

// countedPaths turns the paths given, relative to the working directory,
// into slash paths relative to root.
func (h Handler) countedPaths(ctx context.Context, root string, args []string) ([]string, error) {
	if len(args) == 0 {
		return nil, nil
	}
	wd, err := h.workingDir(ctx)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, arg := range args {
		rel, inside := rootRelative(wd, root, arg)
		if !inside {
			return nil, OutsideRepository{Argument: arg}
		}
		paths = append(paths, rel)
	}
	return paths, nil
}

// namedSites are sites with each position's file, given from the working
// directory, made a slash path from root, as an identity's file is; a file
// outside root becomes "", which no commit holds.
func (h Handler) namedSites(ctx context.Context, root string, sites []mutants.FreshSite) ([]mutants.FreshSite, error) {
	out := slices.Clone(sites)
	wd := ""
	for k, site := range out {
		if site.Identity != nil {
			continue
		}
		if wd == "" {
			var err error
			if wd, err = h.workingDir(ctx); err != nil {
				return nil, err
			}
		}
		out[k].File, _ = rootRelative(wd, root, site.File)
	}
	return out, nil
}

// workingDir is the physical working directory the paths given are from.
func (h Handler) workingDir(ctx context.Context) (string, error) {
	if h.PhysicalDir == nil {
		return "", errors.New("mutation working directory binding is missing")
	}
	return h.PhysicalDir(ctx)
}

// rootRelative is arg, a path from wd, as a slash path from root, and
// whether it is within root; "" when it is not.
func rootRelative(wd, root, arg string) (string, bool) {
	abs := arg
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(wd, arg)
	}
	rel, err := filepath.Rel(root, filepath.Clean(abs))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

func countedSubjectsOf(plan *mutants.FreshPlan) countedSubjects {
	out := countedSubjects{Judged: []countedSubject{}, Omitted: []countedSubject{}}
	judged := map[countedSubject]bool{}
	for _, c := range plan.Selected {
		judged[countedSubject{File: c.Path, Function: c.Function}] = true
	}
	omitted := map[countedSubject]bool{}
	for _, c := range plan.Omitted {
		if subject := (countedSubject{File: c.Path, Function: c.Function}); !judged[subject] {
			omitted[subject] = true
		}
	}
	for subject := range judged {
		out.Judged = append(out.Judged, subject)
	}
	for subject := range omitted {
		out.Omitted = append(out.Omitted, subject)
	}
	for _, list := range [][]countedSubject{out.Judged, out.Omitted} {
		sort.Slice(list, func(i, j int) bool {
			if list[i].File != list[j].File {
				return list[i].File < list[j].File
			}
			return list[i].Function < list[j].Function
		})
	}
	return out
}

// countedUncovered says whether the fresh measurement shows no test, own
// or listed, executing line of path, the line coverage.Report.SiteLine
// reads for a site, as complete mode marks a mutant uncovered.
func countedUncovered(report *coverage.Report, path string, line int) bool {
	if len(report.LineTests(path, line)) > 0 {
		return false
	}
	if !report.Has(path) {
		spec := lang.Detect(path)
		return spec != nil && report.Measures(spec.Name)
	}
	covered, measured := report.LineCovered(path, line)
	return measured && !covered
}

func baselineOf(baselines []mutants.FreshBaseline, c mutants.FreshCandidate) (mutants.FreshBaseline, bool) {
	for _, b := range baselines {
		if slices.Contains(b.Paths, c.Path) && (len(b.Sites) == 0 || slices.Contains(b.Sites, c.Identity)) {
			return b, true
		}
	}
	return mutants.FreshBaseline{}, false
}

func hasGoUnit(units []mutants.FreshUnit) bool {
	for _, unit := range units {
		if strings.HasSuffix(unit.Path, ".go") {
			return true
		}
	}
	return false
}
