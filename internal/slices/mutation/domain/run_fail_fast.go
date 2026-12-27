package domain

import (
	"context"
	"errors"
	"slices"
	"sync"
)

// errFailFastStop is the cause of a fail-fast run's context once it stops.
var errFailFastStop = errors.New("the run stopped at its first actionable failure")

// stopper publishes a fail-fast run's one stop: the first trigger cancels
// the run's one context, which every command runs under, and starts the
// cleanup deadline every worker shares. It holds the context's cancel
// function, never the context, which the run passes down.
type stopper struct {
	cancel   context.CancelCauseFunc
	abort    func()
	progress Progress
	mu       sync.Mutex
	stop     *Stop
}

// newStopper is the stopper of a fail-fast run under parent, and the run's
// context, derived from parent, which its trigger cancels.
func newStopper(parent context.Context, progress Progress) (context.Context, *stopper) {
	ctx, cancel := context.WithCancelCause(parent)
	return ctx, &stopper{cancel: cancel, progress: progress}
}

// trigger stops the run at s, unless it stopped already.
func (st *stopper) trigger(s *Stop) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.stop != nil {
		return
	}
	st.stop = s
	if st.abort != nil {
		st.abort()
	}
	st.cancel(errFailFastStop)
	announce(st.progress, s)
}

// stopped says whether the run has stopped; a nil stopper never does.
func (st *stopper) stopped() bool {
	if st == nil {
		return false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.stop != nil
}

func (st *stopper) result() *Stop {
	if st == nil {
		return nil
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.stop
}

// announce logs that the run stops at s.
func announce(progress Progress, s *Stop) { report(progress, RunEvent{Kind: "stop", Stop: s}) }

// cancelledBy says whether err is how a command or a selection's baseline
// ended because ctx stopped, a fail-fast run's stop or the run's own
// context's cause, such as an interrupt: a start the stop refused or a
// cancellation it caused, never a failure of the command's own.
func cancelledBy(ctx context.Context, err error) bool {
	return ctx.Err() != nil && err != nil &&
		(errors.Is(err, context.Canceled) || errors.Is(err, errFailFastStop) || errors.Is(err, context.Cause(ctx)))
}

// Stopped is a run whose own context was done while it judged, as when an
// interrupt stops it (decision 38): it stopped as a fail-fast stop does,
// keeping what it finished (ADR-0022), and returns its results with
// Stopped, Cause the context's cause.
type Stopped struct{ Cause error }

func (s Stopped) Error() string { return "the run stopped: " + s.Cause.Error() }
func (s Stopped) Unwrap() error { return s.Cause }

// cleanupFailed is err as the failure of a command's owned cleanup.
func cleanupFailed(err error) (WorkerCleanupFailed, bool) {
	var c WorkerCleanupFailed
	ok := errors.As(err, &c)
	return c, ok
}

// stopped is the cause of ctx once it is done, or else err: a call that a
// stopped run cut short reports the stop, never what it left undone, such
// as a Build root it could not find.
func stopped(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return err
}

// knownStop is the first failure the plan already knows, before coverage:
// an exception of a function judged that no longer holds, in file order.
func knownStop(states []*Execution) *Stop {
	for _, s := range states {
		if len(s.excepted.Stale) > 0 {
			e := s.excepted.Stale[0]
			return &Stop{Rule: "mutation.exception-stale", File: s.rel, Exception: &e}
		}
	}
	return nil
}

// coverageStop is, with FailUncovered, the first failure coverage already
// shows before any mutant runs, file by file: an uncovered mutant of a
// function judged, in line order, then a function judged that strict
// coverage finds without complete evidence or with an uncovered block or
// line, as reportStrictCoverage would report it.
func coverageStop(ctx context.Context, states []*Execution, opt Options, ff *FailFast) (*Stop, error) {
	if !ff.FailUncovered {
		return nil, nil
	}
	for _, s := range states {
		order := make([]int, len(s.sites))
		for i := range order {
			order[i] = i
		}
		slices.SortStableFunc(order, func(a, b int) int { return LineOrder(s.sites[a], s.sites[b]) })
		for _, i := range order {
			site := s.sites[i]
			if ff.Warns["mutation.uncovered"] || s.outcomes[i] != Uncovered || (s.judged != nil && !s.judged[site.Unit]) || !ff.Lines.Judges(s.file.Path, site.Line, site.Line) {
				continue
			}
			u := s.file.Units[site.Unit]
			return &Stop{Rule: "mutation.uncovered", File: s.rel, Function: UnitID(u.Namespace, u.Name), Site: &site}, nil
		}
		if !StrictCoverage(s.file.Spec.Name) || (opt.StatementCoverage == nil && opt.CachedCoverage == nil) {
			continue
		}
		evidence, err := s.coverageEvidence(ctx, opt)
		if err != nil {
			return nil, err
		}
		for i, u := range s.file.Units {
			if s.judged != nil && !s.judged[i] || !ff.Lines.Judges(s.file.Path, u.StartLine, u.EndLine) {
				continue
			}
			id := UnitID(u.Namespace, u.Name)
			if e := evidence[i]; e == nil || !e.Complete {
				return &Stop{Rule: "mutation.coverage-missing", File: s.rel, Function: id, Line: u.StartLine}, nil
			}
			for _, block := range evidence[i].Blocks {
				if !ff.Warns["mutation.uncovered-statement"] && !block.Covered && ff.Lines.JudgesBlock(s.file.Path, block) {
					return &Stop{Rule: "mutation.uncovered-statement", File: s.rel, Function: id, Line: block.Line}, nil
				}
			}
		}
	}
	return nil, nil
}

// actionable is the stop the outcome of site i makes final, or nil: a
// flaky mutant, an unexcepted survivor, or an excepted mutant the tests
// now kill, whose exception no longer holds.
func (s *Execution) actionable(i int) *Stop {
	site := s.sites[i]
	u := s.file.Units[site.Unit]
	e, excepted := s.excepted.Held[i]
	if s.flaky(i) != nil {
		// Neither of its outcomes is trusted, and no exception takes it.
		return &Stop{Rule: "mutation.flaky", File: s.rel, Function: UnitID(u.Namespace, u.Name), Site: &site}
	}
	switch s.outcomes[i] {
	case Survived:
		if !excepted {
			return &Stop{Rule: "mutation.survived", File: s.rel, Function: UnitID(u.Namespace, u.Name), Site: &site}
		}
	case Killed, Timeout, OverLimit:
		if excepted {
			return &Stop{Rule: "mutation.exception-stale", File: s.rel, Exception: &StaleException{Exception: e, Why: ExceptionKilled, Line: site.Line}}
		}
	}
	return nil
}

// stateOf is the fail-fast state of site i once the run is over.
func (s *Execution) stateOf(i int) string {
	switch {
	case s.outcomes[i] != "":
		return StateCompleted
	case s.undecided != nil && s.undecided[i] != "":
		return s.undecided[i]
	case s.result.BaselineFailed:
		return StateBlocked
	}
	return StateUnattempted
}

// leave records that site i ends the run in state, with no outcome.
func (s *Execution) leave(i int, state string) {
	if s.undecided == nil {
		s.undecided = make([]string, len(s.sites))
	}
	s.undecided[i] = state
}

// incomplete says whether a site of a function judged has no outcome.
func (s *Execution) incomplete() bool {
	for _, o := range s.outcomes {
		if o == "" {
			return true
		}
	}
	return false
}

// preserved is the outcomes, scopes, caps and listed tests a fail-fast run
// records of a file it left with undecided sites: this run's outcome of
// each site, run, measured or reused, and for a site it left undecided the
// outcome the snapshot before records that still holds, if any, with what
// decided it, so a stop never overwrites a valid CommandResult with nothing, a
// cancelled --mutate-all rerun's included. A site with neither stays
// undecided, which leaves it out of the snapshot.
func (s *Execution) preserved() (outcomes, scopes, limits []string, ran, flakes [][]string) {
	outcomes, scopes, limits, ran, flakes = slices.Clone(s.outcomes), slices.Clone(s.scopes), slices.Clone(s.limits), slices.Clone(s.ran), slices.Clone(s.flakes)
	for i, o := range outcomes {
		if f := s.fresh[i]; o == "" && f.outcome != "" {
			outcomes[i], scopes[i], limits[i], ran[i], flakes[i] = f.outcome, f.scope, f.limit, f.tests, f.flaky
		}
	}
	return outcomes, scopes, limits, ran, flakes
}

// judgedAnew says whether the run decided a site of a function judged
// itself, by running its mutant or measuring it uncovered, rather than
// reusing its outcome: only then has a file it left incomplete anything new
// to keep.
func (s *Execution) judgedAnew() bool {
	for i, o := range s.outcomes {
		if o != "" && o != Skipped && !s.reused[i] && (s.judged == nil || s.judged[s.sites[i].Unit]) {
			return true
		}
	}
	return false
}

// cacheComplete says whether the file's snapshot, as a fail-fast run leaves
// it, holds a CommandResult that still holds for every site of its functions
// judged: this run's outcome, when written says the run writes it, else
// the one the snapshot before records that still holds.
func (s *Execution) cacheComplete(written bool) bool {
	for i, site := range s.sites {
		if s.judged != nil && !s.judged[site.Unit] {
			continue
		}
		if (written && s.outcomes[i] != "") || s.fresh[i].outcome != "" {
			continue
		}
		return false
	}
	return true
}

// keepCoverage gives each function of the snapshot of a file a fail-fast
// stop left incomplete that this run measured no Go coverage for the
// evidence the snapshot before records for it, while its hash is the same:
// the stop never drops evidence, whose own inputs say whether it holds.
func (s *Execution) keepCoverage() {
	if s.stored == nil {
		return
	}
	units := s.result.Snapshot.Units
	keys := KeysOfFile(s.file)
	results := PairResults(keys, s.stored.Units)
	for i, key := range keys {
		if entry := results.For(key); entry != nil && units[i].Coverage == nil && entry.Hash == key.Hash() {
			units[i].Coverage = entry.Coverage
		}
	}
}
