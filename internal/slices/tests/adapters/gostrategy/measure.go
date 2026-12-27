package gostrategy

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/donvargax/itos-cc/internal/coverage"
	"github.com/donvargax/itos-cc/internal/covrun"
	"github.com/donvargax/itos-cc/internal/project"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// timeout is go test's for the runs, which hold whole suites.
const timeout = "-timeout=90m"

// Measurer measures a Go module's coverage in Dir, under Env, the
// environment commands inherit, running a scenario command through Shell.
type Measurer struct {
	Dir   string
	Env   []string
	Shell func(command string) (name string, args []string)
}

var _ domain.Coverage = Measurer{}

func (m Measurer) env(extra ...string) []string {
	env := m.Env
	if env == nil {
		env = project.InheritedEnv()
	}
	return append(append([]string{}, env...), extra...)
}

func (m Measurer) command(ctx context.Context, env []string, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // the go tool, the project's own scenario command and the arguments this package names
	cmd.Dir, cmd.Env = m.Dir, env
	return cmd
}

func (m Measurer) goCommand(ctx context.Context, args ...string) *exec.Cmd {
	return m.command(ctx, m.env(), "go", args...)
}

// Measure lists the module's statements, runs the scenarios against a
// covered build, then the other tests, and tallies both. One covered build
// holds the scenarios: the harness's own, which builds one when GOCOVERDIR is
// set, or the binaries coverage.binaries names, built first on PATH.
func (m Measurer) Measure(ctx context.Context, plan domain.CoveragePlan, log io.Writer) (domain.Measurement, error) {
	out := domain.Measurement{ScenarioStatus: domain.MeasureMissing, CombinedStatus: domain.MeasureFailed, Tally: domain.Tally{Packages: []domain.Figure{}},
		ExampleOnly: domain.CompareOf("", domain.Profiles{}, domain.Gaps{}), Observed: map[string]domain.Observed{}}
	if plan.Module == "" {
		out.Notes = append(out.Notes, "no go.mod: nothing was measured")
		return out, nil
	}
	tmp, err := os.MkdirTemp("", "itos-cc-strategy-")
	if err != nil {
		return out, err
	}
	defer os.RemoveAll(tmp) //nolint:errcheck // scratch

	var profiles domain.Profiles
	statements, said, err := covrun.GoStatements(ctx, m.goCommand, tmp, coverage.InProcess)
	if err != nil {
		_, _ = log.Write(said)
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		out.Notes = append(out.Notes, "the module's statements could not be listed: "+err.Error())
		return out, nil
	}
	profiles.Statements = statements
	if err := m.scenarios(ctx, plan, tmp, log, &out, &profiles); err != nil {
		return out, err
	}
	skipped, err := m.others(ctx, plan, tmp, log, &out, &profiles)
	if err != nil {
		return out, err
	}
	out.Tally = domain.TallyOf(plan.Module, profiles, nil)
	out.ExampleOnly = domain.CompareOf(plan.Module, profiles, domain.Gaps{Partial: domain.Partial(plan, out.ScenarioStatus, out.CombinedStatus), Skipped: skipped})
	return out, ctx.Err()
}

// scenarios runs the scenario command, or the binary driver, with
// GOCOVERDIR naming a folder of its own, and reads what was written there.
// A run that failed keeps what its binaries wrote, marked failed; one that
// wrote nothing has no figure.
func (m Measurer) scenarios(ctx context.Context, plan domain.CoveragePlan, tmp string, log io.Writer, out *domain.Measurement, profiles *domain.Profiles) error {
	if plan.Command == "" && plan.Driver == nil {
		out.Notes = append(out.Notes, "no scenario command and no binary driver: the scenarios' coverage is missing")
		return nil
	}
	data, bin := filepath.Join(tmp, "cover"), filepath.Join(tmp, "bin")
	for _, dir := range []string{data, bin} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return err
		}
	}
	env := m.env()
	env = append(env, covrun.BridgeEnv(data, value(env, "GOFLAGS"))...)
	var cmd *exec.Cmd
	if plan.Command != "" {
		if len(plan.Binaries) > 0 {
			build := m.command(ctx, m.env(), "go", append([]string{"build", "-cover", "-coverpkg=./...", "-o", bin + string(os.PathSeparator)}, plan.Binaries...)...)
			if said, err := build.CombinedOutput(); err != nil {
				_, _ = log.Write(said)
				out.ScenarioStatus = domain.MeasureFailed
				out.Notes = append(out.Notes, "coverage.binaries could not be built with coverage")
				return ctx.Err()
			}
			env = append(env, "ITOS_CC_COVERAGE_BIN="+bin, "PATH="+bin+string(os.PathListSeparator)+value(env, "PATH"))
		}
		out.Command = plan.Command
		name, args := m.Shell(plan.Command)
		cmd = m.command(ctx, env, name, args...)
	} else {
		env = append(env, plan.Driver.Env...)
		args := []string{"test", "-json", "-count=1", timeout, "-run", "^" + plan.Driver.Name + "$", plan.Driver.Package}
		if plan.Scenarios != "" {
			args = append(args, "-scenarios="+plan.Scenarios)
		}
		out.Command = strings.Join(append(append(append([]string{}, plan.Driver.Env...), "go"), args...), " ")
		cmd = m.command(ctx, env, "go", args...)
	}
	var said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &said, &said
	_, _ = fmt.Fprintln(log, "itos-cc: scenarios$ "+out.Command)
	failed := cmd.Run() != nil
	if ctx.Err() != nil {
		return ctx.Err()
	}
	ran := events(said.Bytes(), plan.Driver)
	text := ran.text
	if plan.Command == "" && ran.observed != nil {
		out.Observed[plan.Driver.Key()] = *ran.observed
	}
	if failed {
		_, _ = log.Write(text)
	}
	entries, err := os.ReadDir(data)
	if err != nil {
		return err
	}
	out.ScenarioStatus = domain.MeasureOK
	if failed {
		out.ScenarioStatus = domain.MeasureFailed
		out.Notes = append(out.Notes, "the scenario run failed: its figures, if any, are partial")
	}
	if len(entries) == 0 {
		if !failed {
			out.ScenarioStatus = domain.MeasureMissing
			out.Notes = append(out.Notes, "the scenario run wrote no coverage data")
		}
		return nil
	}
	profile := filepath.Join(tmp, "scenarios.out")
	if said, err := m.command(ctx, m.env(), "go", "tool", "covdata", "textfmt", "-i="+data, "-o="+profile).CombinedOutput(); err != nil {
		return fmt.Errorf("go tool covdata: %w: %s", err, strings.TrimSpace(string(said)))
	}
	profiles.Scenarios, err = covrun.GoProfile(profile, coverage.Integration)
	return err
}

// run is one go test with coverage: what it printed and seen of it, and
// what its profile holds.
type run struct {
	outcome
	failed  bool
	entries []coverage.Entry
}

// covered runs go test with coverage of every package and the arguments args,
// into a profile of its own numbered n.
func (m Measurer) covered(ctx context.Context, tmp string, n int, driver *domain.Driver, log io.Writer, args ...string) (run, error) {
	profile := filepath.Join(tmp, fmt.Sprintf("tests-%d.out", n))
	cmd := m.goCommand(ctx, append([]string{"test", "-json", "-count=1", timeout, "-coverpkg=./...", "-coverprofile=" + profile}, args...)...)
	var said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &said, &said
	out := run{failed: cmd.Run() != nil}
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	out.outcome = events(said.Bytes(), driver)
	if out.failed {
		_, _ = log.Write(out.text)
	}
	entries, err := covrun.GoProfile(profile, coverage.InProcess)
	if err != nil && !out.failed {
		return out, err
	}
	out.entries = entries
	return out, nil
}

// others runs the in-process drivers, then the example tests, then the other
// tests, the drivers left out so no scenario runs twice. It returns the
// folders of the packages an example test was skipped in.
func (m Measurer) others(ctx context.Context, plan domain.CoveragePlan, tmp string, log io.Writer, out *domain.Measurement, profiles *domain.Profiles) ([]string, error) {
	var runs int
	var failed bool
	var skipped []string
	examples, others := []coverage.Entry{}, []coverage.Entry{}
	test := func(into *[]coverage.Entry, driver *domain.Driver, args ...string) (run, error) {
		runs++
		r, err := m.covered(ctx, tmp, runs, driver, log, args...)
		failed = failed || r.failed
		*into = append(*into, r.entries...)
		return r, err
	}
	for _, d := range plan.InProcess {
		args := []string{"-run", "^" + d.Name + "$", d.Package}
		if plan.Scenarios != "" {
			args = append(args, "-scenarios="+plan.Scenarios)
		}
		r, err := test(&others, &d, args...)
		if err != nil {
			return nil, err
		}
		if r.observed != nil {
			out.Observed[d.Key()] = *r.observed
		}
	}
	for _, example := range []bool{true, false} {
		groups, err := m.groups(ctx, plan, example)
		if err != nil {
			return nil, err
		}
		for _, g := range groups {
			into, args := &others, []string{}
			if example {
				into = &examples
				if plan.UnitRun != "" {
					args = append(args, "-run", plan.UnitRun)
				}
				if len(g.names) > 0 {
					args = append(args, "-skip", exactly(g.names))
				}
			} else {
				args = append(args, "-run", exactly(g.names))
			}
			r, err := test(into, nil, append(args, g.packages...)...)
			if err != nil {
				return nil, err
			}
			for _, pkg := range r.skipped {
				dir := strings.TrimPrefix(strings.TrimPrefix(pkg, plan.Module), "/")
				if dir == "" {
					dir = "."
				}
				if example && !slices.Contains(skipped, dir) {
					skipped = append(skipped, dir)
				}
			}
		}
	}
	slices.Sort(skipped)
	profiles.Examples, profiles.Others = examples, others
	out.CombinedStatus = domain.MeasureOK
	if failed {
		out.Notes = append(out.Notes, "a test run failed: the figures with every test are partial")
	}
	if failed || out.ScenarioStatus == domain.MeasureFailed {
		out.CombinedStatus = domain.MeasurePartial
	}
	return skipped, nil
}

func exactly(names []string) string { return "^(" + strings.Join(names, "|") + ")$" }

// group is packages one go test runs, with the names it skips (the examples'
// run) or runs (the others').
type group struct {
	packages, names []string
}

// groups splits the run of the examples, or of the others, so a name that is
// an example in one package and another kind in another is read by its own
// package: every package at once where no name is both.
func (m Measurer) groups(ctx context.Context, plan domain.CoveragePlan, example bool) ([]group, error) {
	// named are, by package folder, the names the run skips or runs; wanted
	// the names of the tests it is to run.
	named, wanted := map[string][]string{}, map[string][]string{}
	var unit *regexp.Regexp
	if plan.UnitRun != "" {
		var err error
		if unit, err = regexp.Compile(plan.UnitRun); err != nil {
			unit = regexp.MustCompile(regexp.QuoteMeta(plan.UnitRun))
		}
	}
	var all []string
	for _, t := range plan.Tests {
		isExample := t.Kind == domain.ExampleTest
		if isExample == example && t.Kind != domain.DriverTest && (unit == nil || unit.MatchString(t.Name)) {
			wanted[t.Package] = append(wanted[t.Package], t.Name)
		}
		// The examples' run skips every test that is none, the drivers too;
		// the others' names the tests it runs.
		if example && !isExample || !example && !isExample && t.Kind != domain.DriverTest && (unit == nil || unit.MatchString(t.Name)) {
			named[t.Package] = append(named[t.Package], t.Name)
			all = append(all, t.Name)
		}
	}
	if len(wanted) == 0 {
		return nil, nil
	}
	slices.Sort(all)
	all = slices.Compact(all)
	// conflicted are the packages the names of all would read wrongly: one
	// whose test of the other kind they include.
	var conflicted []string
	for _, t := range plan.Tests {
		isExample := t.Kind == domain.ExampleTest
		if slices.Contains(all, t.Name) && !slices.Contains(named[t.Package], t.Name) && isExample && !slices.Contains(conflicted, t.Package) {
			conflicted = append(conflicted, t.Package)
		}
	}
	if len(conflicted) == 0 {
		return []group{{packages: []string{"./..."}, names: all}}, nil
	}
	list, err := m.goCommand(ctx, "list", "./...").Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}
	var rest []string
	for _, pkg := range strings.Fields(string(list)) {
		dir := strings.TrimPrefix(strings.TrimPrefix(pkg, plan.Module), "/")
		if dir == "" {
			dir = "."
		}
		if !slices.Contains(conflicted, dir) {
			rest = append(rest, pkg)
		}
	}
	var out []group
	if len(rest) > 0 {
		out = append(out, group{packages: rest, names: all})
	}
	slices.Sort(conflicted)
	for _, dir := range conflicted {
		if example || len(named[dir]) > 0 {
			out = append(out, group{packages: []string{plan.Module + strings.TrimSuffix("/"+dir, "/.")}, names: named[dir]})
		}
	}
	return out, nil
}

// event is a line of go test -json.
type event struct{ Action, Package, Test, Output string }

// outcome is what a go test -json run said: its text, what a driver's
// scenarios' subtests ended as, nil when none was seen, and the packages a
// test was skipped in.
type outcome struct {
	text     []byte
	observed *domain.Observed
	skipped  []string
}

// events reads said, go test -json's lines given as their output.
func events(said []byte, driver *domain.Driver) outcome {
	var text bytes.Buffer
	var out outcome
	var observed domain.Observed
	ended := map[string]string{}
	lines := bufio.NewScanner(bytes.NewReader(said))
	lines.Buffer(nil, len(said)+1)
	for lines.Scan() {
		var e event
		if json.Unmarshal(lines.Bytes(), &e) != nil || e.Action == "" {
			text.Write(lines.Bytes())
			text.WriteByte('\n')
			continue
		}
		text.WriteString(e.Output)
		if e.Action == "skip" && e.Test != "" {
			out.skipped = append(out.skipped, e.Package)
		}
		if driver != nil && strings.HasPrefix(e.Test, driver.Name+"/") {
			switch e.Action {
			case "pass", "fail", "skip":
				ended[e.Test] = e.Action
			}
		}
	}
	for name, action := range ended {
		parent := false
		for other := range ended {
			parent = parent || strings.HasPrefix(other, name+"/")
		}
		switch {
		case parent:
		case action == "pass":
			observed.Passed++
		case action == "fail":
			observed.Failed++
		default:
			observed.Skipped++
		}
	}
	out.text = text.Bytes()
	if len(ended) > 0 {
		out.observed = &observed
	}
	return out
}

// value is the last value env gives name, "" for none.
func value(env []string, name string) string {
	out := ""
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && strings.EqualFold(k, name) {
			out = v
		}
	}
	return out
}
