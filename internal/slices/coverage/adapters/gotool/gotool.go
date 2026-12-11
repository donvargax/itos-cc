// Package gotool is the coverage floors command's Toolchain: the go tool,
// run in a Go module's folder.
package gotool

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/donvargax/itos-cc/internal/coverage"
	"github.com/donvargax/itos-cc/internal/covrun"
	"github.com/donvargax/itos-cc/internal/project"
	"github.com/donvargax/itos-cc/internal/slices/coverage/domain"
)

// BinEnv names the folder of the binaries a scenario command runs, the same
// folder its PATH starts with.
const BinEnv = "ITOS_CC_COVERAGE_BIN"

// Go runs the go tool in Dir, the module's folder, under Env, the
// environment commands inherit, and runs a scenario command through Shell.
type Go struct {
	Dir   string
	Env   []string
	Shell func(command string) (name string, args []string)
}

// Shell is the shell of the system a line is run by: sh -c, or cmd /C.
func Shell(platform string) func(string) (string, []string) {
	return func(command string) (string, []string) {
		if platform == "windows" {
			return "cmd", []string{"/C", command}
		}
		return "sh", []string{"-c", command}
	}
}

func (g Go) env(extra ...string) []string {
	env := g.Env
	if env == nil {
		env = project.InheritedEnv()
	}
	return append(append([]string{}, env...), extra...)
}

func (g Go) command(ctx context.Context, name string, env []string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // the go tool and the arguments this package names
	cmd.Dir, cmd.Env = g.Dir, env
	return cmd
}

// run runs cmd, keeping what it says in out.
func run(cmd *exec.Cmd, out *bytes.Buffer) error {
	cmd.Stdout, cmd.Stderr = out, out
	return cmd.Run()
}

// Measure is the Go measurement. With req.Units it runs the module's unit tests
// with go test -coverpkg=./... and counts them; without, it lists the module's
// statements at 0 hits (statements) and runs no test. With a scenario command
// it then builds the main packages of req.Binaries with go build -cover into a folder, puts it first on PATH and
// names it in BinEnv, sets GOCOVERDIR to a folder of its own, and runs the
// scenario command, whose binaries' data becomes a profile with go tool
// covdata textfmt. The profiles are read here, into the entries the coverage domain's Build turns into a
// Report by piece: the Report is all that leaves this package.
func (g Go) Measure(ctx context.Context, req domain.Request, log io.Writer) (domain.Measured, error) {
	root, err := filepath.Abs(g.Dir)
	if err != nil {
		return domain.Measured{}, err
	}
	sources, err := g.sources(ctx)
	if err != nil {
		return domain.Measured{}, err
	}
	tmp, err := os.MkdirTemp("", "itos-cc-floors-")
	if err != nil {
		return domain.Measured{}, err
	}
	defer os.RemoveAll(tmp) //nolint:errcheck // scratch
	var reports [][]coverage.Entry
	if req.Units {
		unit, err := g.unit(ctx, tmp, log)
		if err != nil {
			return domain.Measured{}, err
		}
		reports = append(reports, unit)
	} else {
		statements, err := g.statements(ctx, tmp, log)
		if err != nil {
			return domain.Measured{}, err
		}
		reports = append(reports, statements)
	}
	if req.ScenarioCommand != "" {
		scenario, err := g.scenario(ctx, tmp, req, log)
		if err != nil {
			return domain.Measured{}, err
		}
		reports = append(reports, scenario)
	}
	return domain.Measured{Root: root, Report: coverage.Build(ctx, covrun.Disk{}, sources, root, reports...)}, nil
}

// statements lists every statement of the module at 0 hits, so a package no
// scenario's binary links is in the Report at 0%. go test -coverpkg=./...
// -run '^$' compiles each package with coverage and runs no test; the counts
// it wrote, which an init or a TestMain may have raised, are set to 0 here, so
// nothing a unit test binary ran counts.
func (g Go) statements(ctx context.Context, tmp string, log io.Writer) ([]coverage.Entry, error) {
	profile := filepath.Join(tmp, "statements.out")
	var out bytes.Buffer
	cmd := g.command(ctx, "go", g.env(), "test", "-coverpkg=./...", "-run", "^$", "-coverprofile="+profile, "./...")
	if err := run(cmd, &out); err != nil {
		_, _ = log.Write(out.Bytes())
		return nil, domain.BuildFailed{Err: err}
	}
	text, err := os.ReadFile(profile) //nolint:gosec // the profile go wrote in scratch
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(text), "\n")
	for i, line := range lines {
		if at := strings.LastIndexByte(line, ' '); at > 0 && !strings.HasPrefix(line, "mode:") {
			lines[i] = line[:at] + " 0"
		}
	}
	if err := os.WriteFile(profile, []byte(strings.Join(lines, "\n")), 0o600); err != nil { //nolint:gosec // the profile in scratch
		return nil, err
	}
	return readProfile(profile, coverage.InProcess)
}

// sources is every non-test Go file of the module, absolute, and fails with
// ErrNoModule where there is no module.
func (g Go) sources(ctx context.Context) ([]string, error) {
	var out, errs bytes.Buffer
	cmd := g.command(ctx, "go", g.env(), "list", "-f", `{{$d := .Dir}}{{range .GoFiles}}{{$d}}{{"\t"}}{{.}}{{"\n"}}{{end}}`, "./...")
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %s", domain.ErrNoModule, strings.TrimSpace(errs.String()))
	}
	var files []string
	for _, line := range strings.Split(out.String(), "\n") {
		if dir, name, ok := strings.Cut(line, "\t"); ok {
			files = append(files, filepath.Join(dir, name))
		}
	}
	return files, nil
}

// unit runs the module's unit tests, only for --count units, and reads the
// profile they wrote; a package with statements and no test is in it at 0%.
func (g Go) unit(ctx context.Context, tmp string, log io.Writer) ([]coverage.Entry, error) {
	profile := filepath.Join(tmp, "unit.out")
	var out bytes.Buffer
	cmd := g.command(ctx, "go", g.env(), "test", "-coverpkg=./...", "-coverprofile="+profile, "./...")
	if err := run(cmd, &out); err != nil {
		_, _ = log.Write(out.Bytes())
		return nil, domain.TestsFailed{Err: err}
	}
	return readProfile(profile, coverage.InProcess)
}

// scenario runs the scenario command against the binaries built with
// coverage, and reads what they wrote; none written is NoScenarioCounters.
func (g Go) scenario(ctx context.Context, tmp string, req domain.Request, log io.Writer) ([]coverage.Entry, error) {
	bin, data := filepath.Join(tmp, "bin"), filepath.Join(tmp, "cover")
	for _, d := range []string{bin, data} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return nil, err
		}
	}
	binaries := req.Binaries
	if len(binaries) == 0 {
		binaries = []string{"./..."}
	}
	if err := g.build(ctx, bin, binaries, log); err != nil {
		return nil, err
	}
	env := g.env(covrun.BridgeEnv(data, envValue(g.env(), "GOFLAGS"))...)
	env = append(env, BinEnv+"="+bin, "PATH="+bin+string(os.PathListSeparator)+envValue(env, "PATH"))
	name, args := g.Shell(req.ScenarioCommand)
	var out bytes.Buffer
	if err := run(g.command(ctx, name, env, args...), &out); err != nil {
		_, _ = log.Write(out.Bytes())
		return nil, domain.ScenarioFailed{Command: req.ScenarioCommand, Err: err}
	}
	if entries, _ := os.ReadDir(data); len(entries) == 0 {
		return nil, domain.NoScenarioCounters{Command: req.ScenarioCommand}
	}
	profile := filepath.Join(tmp, "scenario.out")
	var said bytes.Buffer
	if err := run(g.command(ctx, "go", g.env(), "tool", "covdata", "textfmt", "-i="+data, "-o="+profile), &said); err != nil {
		return nil, fmt.Errorf("go tool covdata: %w: %s", err, strings.TrimSpace(said.String()))
	}
	return readProfile(profile, coverage.Integration)
}

// readProfile reads a Go cover profile into entries of source.
func readProfile(file string, source coverage.Source) ([]coverage.Entry, error) {
	f, err := os.Open(file) //nolint:gosec // the profile go wrote in scratch
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	entries, err := coverage.ParseGo(f)
	for i := range entries {
		entries[i].Source = source
	}
	return entries, err
}

// build builds each main package of binaries into bin, none when there is
// none.
func (g Go) build(ctx context.Context, bin string, binaries []string, log io.Writer) error {
	var listed, errs bytes.Buffer
	list := g.command(ctx, "go", g.env(), append([]string{"list", "-f", `{{if eq .Name "main"}}{{.ImportPath}}{{end}}`}, binaries...)...)
	list.Stdout, list.Stderr = &listed, &errs
	if err := list.Run(); err != nil {
		_, _ = log.Write(errs.Bytes())
		return domain.BuildFailed{Err: err}
	}
	mains := strings.Fields(listed.String())
	if len(mains) == 0 {
		return nil
	}
	var out bytes.Buffer
	cmd := g.command(ctx, "go", g.env(), append([]string{"build", "-cover", "-coverpkg=./...", "-o", bin}, mains...)...)
	if err := run(cmd, &out); err != nil {
		_, _ = log.Write(out.Bytes())
		return domain.BuildFailed{Err: err}
	}
	return nil
}

// envValue is the last value env gives name, "" for none.
func envValue(env []string, name string) string {
	value := ""
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && strings.EqualFold(k, name) {
			value = v
		}
	}
	return value
}
