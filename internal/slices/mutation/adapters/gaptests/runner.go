// Package gaptests runs the Go tests that mutation gaps judges by: each
// test alone at baseline, counting the blocks it runs, then the owners of a
// mutant with the mutant applied through go test -overlay, so the checkout is
// never written and nothing is copied. The scenarios are run by the line
// mutation.tests gives, with the overlay and the counting in GOFLAGS.
package gaptests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/donvargax/itos-cc/internal/project"
	mutants "github.com/donvargax/itos-cc/internal/slices/mutation/domain"
)

// DefaultBackstop is the wall-clock time after which a run that never ends
// is cut and reported as timeout, a gap and never a kill.
const DefaultBackstop = 30 * time.Minute

// Runner runs go test for gaps. Platform picks the shell the scenarios' lines
// run in; Log gets what a failed baseline run printed and the progress notes;
// Backstop is DefaultBackstop where zero.
type Runner struct {
	Platform string
	Log      io.Writer
	Backstop time.Duration

	mu       sync.Mutex
	folder   string
	toolexec string
}

// pack is one judged package: where its module is, and the import path of
// its folder.
type pack struct {
	module string // the module's folder, absolute
	dir    string // the package's folder, slash-separated from the project root
	rel    string // the package's folder, slash-separated from its module
	path   string // the package's import path
}

// packages are the packages of in.Files, by folder.
func packages(in mutants.GapInputs) ([]pack, error) {
	var out []pack
	for _, file := range in.Files {
		dir := path.Dir(file)
		if slices.ContainsFunc(out, func(p pack) bool { return p.dir == dir }) {
			continue
		}
		abs := filepath.Join(in.Root, filepath.FromSlash(dir))
		module, name, err := goModule(abs)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(module, abs)
		if err != nil {
			return nil, err
		}
		rel = filepath.ToSlash(rel)
		out = append(out, pack{module: module, dir: dir, rel: rel, path: path.Join(name, rel)})
	}
	return out, nil
}

// goModule is the folder at or above dir that holds go.mod, and the module
// path it declares.
func goModule(dir string) (folder, name string, err error) {
	for folder = dir; ; folder = filepath.Dir(folder) {
		text, readErr := os.ReadFile(filepath.Join(folder, "go.mod")) //nolint:gosec // the go.mod above a source the person named
		if readErr == nil {
			for _, line := range strings.Split(string(text), "\n") {
				if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
					return folder, strings.Trim(strings.TrimSpace(rest), `"`), nil
				}
			}
			return "", "", fmt.Errorf("%s declares no module", filepath.Join(folder, "go.mod"))
		}
		if filepath.Dir(folder) == folder {
			return "", "", fmt.Errorf("no go.mod at or above %s", dir)
		}
	}
}

// fileNamer maps a name in a profile, the import path of a package and the
// file in it, to the file's name from the project root.
func fileNamer(in mutants.GapInputs, packs []pack) func(string) (string, bool) {
	names := map[string]string{}
	for _, file := range in.Files {
		for _, p := range packs {
			if p.dir == path.Dir(file) {
				names[path.Join(p.path, path.Base(file))] = file
			}
		}
	}
	return func(name string) (string, bool) {
		file, ok := names[name]
		return file, ok
	}
}

// Owners runs the scenarios mutation.tests lists once, each writing its
// coverage under its ID, then each Go test of the judged packages alone,
// counting what each runs.
func (r *Runner) Owners(ctx context.Context, in mutants.GapInputs) (mutants.GapOwnership, error) {
	packs, err := packages(in)
	if err != nil {
		return mutants.GapOwnership{}, err
	}
	scratch, err := os.MkdirTemp("", "itos-cc-gaps-")
	if err != nil {
		return mutants.GapOwnership{}, err
	}
	defer os.RemoveAll(scratch) //nolint:errcheck // a private scratch folder
	own := mutants.GapOwnership{Profiles: map[string]mutants.CoverProfile{}, Tests: map[string]mutants.GapTest{}}
	name := fileNamer(in, packs)
	add := func(t mutants.GapTest, p mutants.CoverProfile) {
		own.Tests[t.Key()] = t
		own.Profiles[t.Key()] = p.Renamed(name)
	}
	if in.Tests != nil && len(in.Scenarios) > 0 {
		coverage := filepath.Join(scratch, "scenarios")
		if err := os.MkdirAll(coverage, 0o750); err != nil {
			return own, err
		}
		line := in.Tests.All(in.Scenarios)
		env := append(r.environment(in, packs, nil), "ITOS_CC_TEST_COVERDIR="+coverage)
		if _, err := r.shell(ctx, in.Root, line, env); err != nil {
			return own, err
		}
		for _, id := range in.Scenarios {
			text, err := textfmt(ctx, in.Root, filepath.Join(coverage, id), filepath.Join(scratch, id+".out"))
			if err != nil {
				r.note("no coverage of scenario %s: %v", id, err)
				continue
			}
			profile, err := mutants.ParseCoverProfile(text)
			if err != nil {
				return own, err
			}
			add(mutants.GapTest{Scenario: true, Name: id}, profile)
		}
	}
	for _, p := range packs {
		tests, err := r.listTests(ctx, p)
		if err != nil {
			return own, err
		}
		for i, test := range tests {
			profile := filepath.Join(scratch, fmt.Sprintf("unit-%d-%s.out", i, test))
			args := []string{"test", "-count=1", "-run", "^" + test + "$", "-covermode=count", "-coverprofile=" + profile, "./" + p.rel}
			// A test that fails alone still wrote what it ran; baseline says
			// it fails, and blocks the mutants it owns.
			_, _ = r.goTool(ctx, p.module, args...)
			text, err := os.ReadFile(profile) //nolint:gosec // the profile go test wrote in the private folder
			if err != nil {
				continue
			}
			parsed, err := mutants.ParseCoverProfile(string(text))
			if err != nil {
				return own, err
			}
			add(mutants.GapTest{Name: test, Dir: p.dir}, parsed)
		}
	}
	return own, nil
}

// listTests is the Test functions of p's package.
func (r *Runner) listTests(ctx context.Context, p pack) ([]string, error) {
	out, err := r.goTool(ctx, p.module, "test", "-list", "^Test", "./"+p.rel)
	if err != nil {
		return nil, fmt.Errorf("go test -list in %s: %w\n%s", p.dir, err, out)
	}
	var tests []string
	for _, line := range strings.Split(out, "\n") {
		if name := strings.TrimSpace(line); strings.HasPrefix(name, "Test") && !strings.ContainsAny(name, " \t") {
			tests = append(tests, name)
		}
	}
	return tests, nil
}

// Run runs the trial's scenarios by the line of mutation.tests, and its unit
// tests by -run, one go test for each package, all with the overlay.
func (r *Runner) Run(ctx context.Context, in mutants.GapInputs, trial mutants.GapTrial) (mutants.GapOutcome, error) {
	packs, err := packages(in)
	if err != nil {
		return mutants.GapOutcome{}, err
	}
	scratch, err := os.MkdirTemp("", "itos-cc-gaps-")
	if err != nil {
		return mutants.GapOutcome{}, err
	}
	defer os.RemoveAll(scratch) //nolint:errcheck // a private scratch folder
	overlay, err := writeOverlay(scratch, in.Root, trial.Overlay)
	if err != nil {
		return mutants.GapOutcome{}, err
	}
	toolexec, err := r.toolexecProgram()
	if err != nil {
		return mutants.GapOutcome{}, err
	}
	backstop := r.Backstop
	if backstop == 0 {
		backstop = DefaultBackstop
	}
	outcome := mutants.GapOutcome{Passed: true}
	profiles := 0
	merge := func(output string, exit error, profile string) {
		o := judge(output, exit)
		outcome.Passed = outcome.Passed && o.Passed
		outcome.FailedTests = append(outcome.FailedTests, o.FailedTests...)
		if o.Panicked && !outcome.Panicked {
			outcome.Panicked, outcome.PanicText = true, o.PanicText
		}
		outcome.BuildFailed = outcome.BuildFailed || o.BuildFailed
		outcome.CutByClock = outcome.CutByClock || o.CutByClock
		if text, err := os.ReadFile(profile); err == nil { //nolint:gosec // the profile go test wrote in the private folder
			if parsed, err := mutants.ParseCoverProfile(string(text)); err == nil {
				outcome.Work += parsed.Work()
			}
		}
	}
	var ids []string
	units := map[string][]string{}
	for _, t := range trial.Tests {
		if t.Scenario {
			ids = append(ids, t.Name)
		} else {
			units[t.Dir] = append(units[t.Dir], t.Name)
		}
	}
	runCtx, cancel := context.WithTimeout(ctx, backstop)
	defer cancel()
	if len(ids) > 0 && in.Tests != nil {
		profiles++
		profile := filepath.Join(scratch, "scenarios.out")
		extra := []string{"-overlay=" + overlay, "-toolexec=" + toolexec, "-count=1", "-json", "-cover", "-covermode=count", "-coverprofile=" + profile, "-coverpkg=" + coverpkg(packs)}
		out, exit := r.shellOutput(runCtx, in.Root, in.Tests.Select(ids), append(r.environment(in, packs, extra), overlayEnv+"="+overlay))
		merge(out, exit, profile)
	}
	for _, p := range packs {
		names := units[p.dir]
		if len(names) == 0 {
			continue
		}
		profiles++
		profile := filepath.Join(scratch, fmt.Sprintf("unit-%d.out", profiles))
		args := []string{"test", "-count=1", "-json", "-overlay=" + overlay, "-toolexec=" + toolexec, "-run", "^(" + strings.Join(names, "|") + ")$", "-covermode=count", "-coverprofile=" + profile, "./" + p.rel}
		out, exit := r.goToolOutputEnv(runCtx, p.module, args, overlayEnv+"="+overlay)
		merge(out, exit, profile)
	}
	if runCtx.Err() != nil && ctx.Err() == nil {
		outcome.Backstop = true
	}
	if ctx.Err() != nil {
		return outcome, context.Cause(ctx)
	}
	slices.Sort(outcome.FailedTests)
	outcome.FailedTests = slices.Compact(outcome.FailedTests)
	return outcome, nil
}

// writeOverlay writes each file's source in dir and the overlay file that
// maps the file of the project to it, which go test -overlay reads; the
// overlay's path.
func writeOverlay(dir, root string, files map[string][]byte) (string, error) {
	replace := map[string]string{}
	i := 0
	for file, source := range files {
		i++
		mutated := filepath.Join(dir, fmt.Sprintf("mutant-%d.go", i))
		if err := os.WriteFile(mutated, source, 0o600); err != nil {
			return "", err
		}
		abs := filepath.Join(root, filepath.FromSlash(file))
		replace[abs] = mutated
		if resolved, err := filepath.EvalSymlinks(abs); err == nil {
			replace[resolved] = mutated
		}
	}
	data, err := json.Marshal(map[string]any{"Replace": replace})
	if err != nil {
		return "", err
	}
	overlay := filepath.Join(dir, "overlay.json")
	return overlay, os.WriteFile(overlay, data, 0o600)
}

// coverpkg is the packages a profile counts: those of the judged files.
func coverpkg(packs []pack) string {
	var paths []string
	for _, p := range packs {
		paths = append(paths, p.path)
	}
	return strings.Join(paths, ",")
}

// environment is the environment of a run: the process's, without a
// per-scenario coverage folder, its GOFLAGS followed by extra flags and, for
// counting, the packages.
func (r *Runner) environment(in mutants.GapInputs, packs []pack, extra []string) []string {
	flags := extra
	if extra == nil {
		flags = []string{"-cover", "-covermode=count", "-coverpkg=" + coverpkg(packs)}
	}
	var env []string
	existing := ""
	for _, kv := range project.InheritedEnvIn(in.Root) {
		switch {
		case strings.HasPrefix(kv, "ITOS_CC_TEST_COVERDIR="):
		case strings.HasPrefix(kv, "GOFLAGS="):
			existing = strings.TrimPrefix(kv, "GOFLAGS=")
		default:
			env = append(env, kv)
		}
	}
	return append(env, "GOFLAGS="+strings.TrimSpace(existing+" "+strings.Join(flags, " ")))
}

// shellCommand is line, run by the platform's shell, in dir.
func (r *Runner) shellCommand(ctx context.Context, dir, line string, env []string) *exec.Cmd {
	name, flag := "sh", "-c"
	if r.Platform == "windows" {
		name, flag = "cmd", "/C"
	}
	cmd := exec.CommandContext(ctx, name, flag, line) //nolint:gosec // the line mutation.tests gives, as every test command runs
	cmd.Dir, cmd.Env = dir, env
	return cmd
}

// shell runs line and gives its output; a line that cannot start is an
// error, one that fails is not, as its tests may.
func (r *Runner) shell(ctx context.Context, dir, line string, env []string) (string, error) {
	out, exit := r.run(r.shellCommand(ctx, dir, line, env))
	if ctx.Err() != nil {
		return out, context.Cause(ctx)
	}
	var started *exec.Error
	if errors.As(exit, &started) {
		return out, exit
	}
	if exit != nil {
		r.note("the tests of mutation.tests failed with no mutant, so some scenarios have no coverage:\n%s", tail(out))
	}
	return out, nil
}

func (r *Runner) shellOutput(ctx context.Context, dir, line string, env []string) (string, error) {
	return r.run(r.shellCommand(ctx, dir, line, env))
}

// goTool runs go with args in dir, as every Go tool is.
func (r *Runner) goTool(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := r.goToolOutput(ctx, dir, args)
	if ctx.Err() != nil {
		return out, context.Cause(ctx)
	}
	return out, err
}

func (r *Runner) goToolOutput(ctx context.Context, dir string, args []string) (string, error) {
	return r.goToolOutputEnv(ctx, dir, args)
}

func (r *Runner) goToolOutputEnv(ctx context.Context, dir string, args []string, env ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "go", args...) //nolint:gosec // go, with the arguments gaps composed
	cmd.Dir, cmd.Env = dir, append(project.InheritedEnvIn(dir), env...)
	return r.run(cmd)
}

func (r *Runner) run(cmd *exec.Cmd) (string, error) {
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

// textfmt converts the binary coverage under dir to a text profile at out.
func textfmt(ctx context.Context, root, dir, out string) (string, error) {
	if _, err := os.Stat(dir); err != nil {
		return "", errors.New("the harness wrote none under its ID")
	}
	cmd := exec.CommandContext(ctx, "go", "tool", "covdata", "textfmt", "-i="+filepath.Base(dir), "-o="+out) //nolint:gosec // go's own tool, on the folder the run wrote
	cmd.Dir, cmd.Env = filepath.Dir(dir), project.InheritedEnvIn(root)
	if output, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("go tool covdata: %v: %s", err, output)
	}
	text, err := os.ReadFile(out) //nolint:gosec // the profile covdata wrote
	return string(text), err
}

func (r *Runner) note(format string, args ...any) {
	if r.Log != nil {
		_, _ = fmt.Fprintf(r.Log, format+"\n", args...)
	}
}

// tail is the last lines of text.
func tail(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > 20 {
		lines = lines[len(lines)-20:]
	}
	return strings.Join(lines, "\n")
}
