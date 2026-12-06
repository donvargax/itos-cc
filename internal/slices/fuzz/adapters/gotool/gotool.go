// Package gotool is the fuzz command's Toolchain: the go tool, run in a Go
// module's folder.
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
	"regexp"
	"strings"
	"time"

	"github.com/donvargax/itos-cc/internal/slices/fuzz/domain"
)

// Go runs the go tool in Dir, the project's folder, under Env, the
// environment commands inherit (the process's own when it is nil), and says on Log what the tool says as it runs
// a target.
type Go struct {
	Dir string
	Env []string
	Log io.Writer
}

var _ domain.Toolchain = Go{}

func (g Go) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "go", args...) //nolint:gosec // the go tool and the arguments this package names
	cmd.Dir = g.Dir
	cmd.Env = g.Env
	return cmd
}

// Packages are the packages go list names for the patterns, ./... for none,
// which leaves out vendor/ and testdata/ as go does.
func (g Go) Packages(ctx context.Context, patterns []string) ([]domain.Package, error) {
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	cmd := g.command(ctx, append([]string{"list", "-f", "{{.ImportPath}}\t{{.Dir}}"}, patterns...)...)
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list %s: %w\n%s", strings.Join(patterns, " "), err, strings.TrimSpace(errs.String()))
	}
	return g.parsePackages(out.String()), nil
}

// parsePackages reads go list's lines, an import path and a folder each.
func (g Go) parsePackages(text string) []domain.Package {
	var packages []domain.Package
	for _, line := range strings.Split(text, "\n") {
		path, dir, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok {
			continue
		}
		packages = append(packages, domain.Package{Path: path, Dir: g.relative(dir)})
	}
	return packages
}

// relative is dir, a folder, as a slash path from the project's folder, "."
// for the project's own; a folder outside it stays as it is.
func (g Go) relative(dir string) string {
	rel, err := filepath.Rel(g.Dir, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(dir)
	}
	return filepath.ToSlash(rel)
}

// Targets are the Fuzz targets go test -list finds in the package.
func (g Go) Targets(ctx context.Context, pkg domain.Package) ([]string, error) {
	cmd := g.command(ctx, "test", "-list", "^Fuzz", pkg.Path)
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go test -list for %s: %w\n%s%s", pkg.Path, err, out.String(), errs.String())
	}
	return targetsIn(out.String()), nil
}

// targetsIn are the names go test -list printed: its lines that start with
// Fuzz and hold one word, which leaves out its ok line.
func targetsIn(text string) []string {
	var names []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Fuzz") && !strings.ContainsAny(line, " \t") {
			names = append(names, line)
		}
	}
	return names
}

var written = regexp.MustCompile(`(?m)^\s*Failing input written to (\S+)\s*$`)

// failingInputs are the paths go test -fuzz said it wrote failing inputs to.
func failingInputs(output string) []string {
	var paths []string
	for _, m := range written.FindAllStringSubmatch(output, -1) {
		paths = append(paths, m[1])
	}
	return paths
}

// Fuzz runs go test pkg -run '^$' -fuzz '^target$' -fuzztime, its output on
// Log. A run that exits with a failure is a failed Outcome, with the inputs
// it said it wrote, read from the files.
func (g Go) Fuzz(ctx context.Context, pkg domain.Package, target string, fuzztime time.Duration) (domain.Outcome, error) {
	cmd := g.command(ctx, "test", pkg.Path, "-run", "^$", "-fuzz", "^"+target+"$", "-fuzztime", fuzztime.String())
	var out bytes.Buffer
	log := g.Log
	if log == nil {
		log = io.Discard
	}
	cmd.Stdout, cmd.Stderr = io.MultiWriter(&out, log), io.MultiWriter(&out, log)
	start := time.Now()
	err := cmd.Run()
	outcome := domain.Outcome{Elapsed: time.Since(start)}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		outcome.Failed = true
	case err != nil:
		return outcome, fmt.Errorf("go test -fuzz %s in %s: %w", target, pkg.Path, err)
	}
	for _, path := range failingInputs(out.String()) {
		abs := path
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(g.Dir, filepath.FromSlash(pkg.Dir), filepath.FromSlash(path))
		}
		contents, err := os.ReadFile(abs) //nolint:gosec // the file go test said it wrote
		if err != nil {
			return outcome, fmt.Errorf("read the failing input %s: %w", path, err)
		}
		outcome.Inputs = append(outcome.Inputs, domain.Input{Path: g.relative(abs), Contents: string(contents)})
	}
	return outcome, nil
}
