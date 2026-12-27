// Package testtools observes installed mutation test runners and runnable tests.
// Pure command policy belongs to mutants; optional absence retains its fallback.
package testtools

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/donvargax/itos-cc/internal/covrun"
	"github.com/donvargax/itos-cc/internal/lang"
	"github.com/donvargax/itos-cc/internal/project"
	mutants "github.com/donvargax/itos-cc/internal/slices/mutation/domain"
)

// Toolchain observes the real project. Dir is the actual caller cwd for the
// interpreter probe, independently of the eventual test Command.Root/Dir.
// Empty Dir retains the process cwd for direct legacy library callers.
type Toolchain struct {
	Dir string
	Env []string
}

func (t Toolchain) Observe(ctx context.Context, r mutants.CommandRequest) (mutants.ToolFacts, mutants.InputFailure) {
	var f mutants.ToolFacts
	if err := context.Cause(ctx); err != nil {
		return f, mutants.InputCancelled{Cause: err}
	}
	spec := lang.Detect(r.Path)
	if spec == nil {
		return f, nil
	}
	f.Language = spec.Name
	switch spec.Name {
	case "blood":
		// Its package, which its runner runs in, within its workspace.
		f.Module = Base(ctx, r.Path, "package.blood")
		if f.Root = project.FindUp(ctx, r.Path, "workspace.blood"); f.Root == "" {
			f.Root = f.Module
		}
	case "dart":
		// Its package, each pub workspace member a build root of its own,
		// run by the flutter coverage runs it with, FVM's preferred.
		f.Root = Base(ctx, r.Path, "pubspec.yaml")
		flutter := covrun.FlutterFor(ctx, f.Root)
		if flutter == "" {
			// No flutter is found: the run names the one it lacks.
			flutter = "flutter"
		}
		f.Flutter = append([]string{flutter}, covrun.FlutterQuiet...)
		if !r.All {
			f.DartFiles = covrun.DartTests(f.Root, r.Tests)
		}
	case "go":
		f.Root = Base(ctx, r.Path, "go.mod")
	case "typescript":
		f.Root = Base(ctx, r.Path, "package.json")
		deps := packageDeps(f.Root)
		// Vitest that comes in through another package counts as
		// coverage's choice of runner counts it (UsesVitest).
		if deps["vitest"] || covrun.UsesVitest(f.Root) {
			f.Vitest = project.NodeBin(f.Root, "vitest")
		}
		if deps["jest"] {
			f.Jest = project.NodeBin(f.Root, "jest")
		}
		if f.Vitest == "" && f.Jest == "" {
			f.PackageManager = project.PackageManager(f.Root)
		}
	case "python":
		f.Root = Base(ctx, r.Path, "pyproject.toml", "setup.py", "setup.cfg")
		if r.Shell != "" {
			break
		}
		if !r.All {
			f.PythonFiles = covrun.PythonTests(f.Root, r.Tests)
			if len(f.PythonFiles) == 0 {
				break
			}
			f.PythonModules = covrun.PythonModules(f.PythonFiles)
		}
		f.Interpreter = PythonInterpreter(f.Root)
		probe := exec.CommandContext(ctx, f.Interpreter, "-c", "import pytest")
		probe.Dir, probe.Env = t.Dir, project.NoBytecodeEnv(t.env(t.Dir))
		f.Pytest = probe.Run() == nil
	case "kotlin":
		f.Module = Base(ctx, r.Path, "build.gradle.kts", "build.gradle", "pom.xml")
		f.Root = f.Module
		if exists(filepath.Join(f.Module, "pom.xml")) {
			f.Runner, f.Reactor = "mvn", f.Module
			if !r.All {
				for dir := filepath.Dir(f.Module); dir != filepath.Dir(dir) && exists(filepath.Join(dir, "pom.xml")); dir = filepath.Dir(dir) {
					f.Reactor = dir
				}
			}
		} else {
			f.Root = project.FindUp(ctx, r.Path, "settings.gradle.kts", "settings.gradle", "gradlew")
			// Preserve the original fallback from the module path, not its parent.
			if f.Root == "" {
				f.Root = filepath.Dir(f.Module)
			}
			f.Runner = "gradle"
			if exists(filepath.Join(f.Root, "gradlew")) {
				f.Runner = "./gradlew"
			}
		}
		if !r.All {
			f.Classes = covrun.KotlinTests(ctx, r.Tests)
		}
	}
	if err := context.Cause(ctx); err != nil {
		return mutants.ToolFacts{}, mutants.InputCancelled{Cause: err}
	}
	return f, nil
}

// Base is the existing nearest-marker root, falling back to path's directory.
func Base(ctx context.Context, path string, markers ...string) string {
	if root := project.FindUp(ctx, path, markers...); root != "" {
		return root
	}
	return filepath.Dir(path)
}

// PythonInterpreter preserves last-existing .venv then venv preference.
func PythonInterpreter(root string) string {
	py := "python3"
	for _, venv := range []string{".venv", "venv"} {
		if candidate := filepath.Join(root, venv, "bin", "python"); exists(candidate) {
			py = candidate
		}
	}
	return py
}

func packageDeps(dir string) map[string]bool {
	var pkg struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	data, _ := os.ReadFile(filepath.Join(dir, "package.json"))
	_ = json.Unmarshal(data, &pkg)
	deps := map[string]bool{}
	for k := range pkg.Dependencies {
		deps[k] = true
	}
	for k := range pkg.DevDependencies {
		deps[k] = true
	}
	return deps
}
func exists(path string) bool { _, err := os.Stat(path); return err == nil }

// CoverageRunner reuses the current collector selection without executing it.
func (t Toolchain) CoverageRunner(ctx context.Context, source string, related bool) (string, mutants.InputFailure) {
	if err := context.Cause(ctx); err != nil {
		return "", mutants.InputCancelled{Cause: err}
	}
	var runner string
	if spec := lang.Detect(source); spec != nil {
		switch spec.Name {
		case "typescript":
			runner = covrun.TypeScriptRunner(Base(ctx, source, "package.json"), related)
		case "kotlin":
			runner = covrun.KotlinRunner(Base(ctx, source, "build.gradle.kts", "build.gradle", "pom.xml"))
		}
	}
	if err := context.Cause(ctx); err != nil {
		return "", mutants.InputCancelled{Cause: err}
	}
	return runner, nil
}

// env is the environment the toolchain's probes run in, started in dir:
// Env, or itos-cc's own as a command started in dir inherits it when Env
// is nil.
func (t Toolchain) env(dir string) []string {
	if t.Env != nil {
		return t.Env
	}
	return project.InheritedEnvIn(dir)
}

// GoPlatform is the GOOS and GOARCH go env reports in dir, in the
// toolchain's environment. Where go env cannot say, go not installed, it is
// the GOOS and GOARCH that environment sets, else the system itos-cc runs
// on, as go's own defaults are: a command that runs no Go, mutation check,
// still runs without it.
func (t Toolchain) GoPlatform(ctx context.Context, dir string) (mutants.Platform, mutants.InputFailure) {
	if err := context.Cause(ctx); err != nil {
		return mutants.Platform{}, mutants.InputCancelled{Cause: err}
	}
	cmd := exec.CommandContext(ctx, "go", "env", "GOOS", "GOARCH")
	cmd.Dir, cmd.Env = dir, t.env(dir)
	out, err := cmd.Output()
	if cause := context.Cause(ctx); cause != nil {
		return mutants.Platform{}, mutants.InputCancelled{Cause: cause}
	}
	if fields := strings.Fields(string(out)); err == nil && len(fields) == 2 {
		return mutants.Platform{OS: fields[0], Arch: fields[1]}, nil
	}
	env := t.env(dir)
	p := mutants.Platform{OS: runtime.GOOS, Arch: runtime.GOARCH}
	for _, kv := range env {
		switch name, value, _ := strings.Cut(kv, "="); {
		case name == "GOOS" && value != "":
			p.OS = value
		case name == "GOARCH" && value != "":
			p.Arch = value
		}
	}
	return p, nil
}
