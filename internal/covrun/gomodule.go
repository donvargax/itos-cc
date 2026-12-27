// A Go module's coverage inputs, which coverage floors and tests strategy
// share: its sources, every statement listed at 0, a profile read and the
// covered build of its main packages. Each takes the run of a go command, so
// the caller says where and under what it runs.
package covrun

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/donvargax/itos-cc/internal/coverage"
)

// GoCommand is a go command with args, set to run in a module's folder.
type GoCommand func(ctx context.Context, args ...string) *exec.Cmd

// GoSources is every non-test Go file of the module, absolute. A go that
// failed is an error of what it said; a go that is not there is exec's.
func GoSources(ctx context.Context, goCommand GoCommand) ([]string, error) {
	var out, errs bytes.Buffer
	cmd := goCommand(ctx, "list", "-f", `{{$d := .Dir}}{{range .GoFiles}}{{$d}}{{"\t"}}{{.}}{{"\n"}}{{end}}`, "./...")
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, err
		}
		return nil, errors.New(strings.TrimSpace(errs.String()))
	}
	var files []string
	for _, line := range strings.Split(out.String(), "\n") {
		if dir, name, ok := strings.Cut(line, "\t"); ok {
			files = append(files, filepath.Join(dir, name))
		}
	}
	return files, nil
}

// GoStatements lists every statement of the module at 0 hits, in tmp, with
// go test -coverpkg=./... -run '^$', which compiles each package with
// coverage and runs no test; the counts it wrote, which an init or a
// TestMain may have raised, are set to 0. A failure returns what go said.
func GoStatements(ctx context.Context, goCommand GoCommand, tmp string, source coverage.Source) ([]coverage.Entry, []byte, error) {
	profile := filepath.Join(tmp, "statements.out")
	var out bytes.Buffer
	cmd := goCommand(ctx, "test", "-coverpkg=./...", "-run", "^$", "-coverprofile="+profile, "./...")
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return nil, out.Bytes(), err
	}
	text, err := os.ReadFile(profile) //nolint:gosec // the profile go wrote in scratch
	if err != nil {
		return nil, nil, err
	}
	lines := strings.Split(string(text), "\n")
	for i, line := range lines {
		if at := strings.LastIndexByte(line, ' '); at > 0 && !strings.HasPrefix(line, "mode:") {
			lines[i] = line[:at] + " 0"
		}
	}
	if err := os.WriteFile(profile, []byte(strings.Join(lines, "\n")), 0o600); err != nil { //nolint:gosec // the profile in scratch
		return nil, nil, err
	}
	entries, err := GoProfile(profile, source)
	return entries, nil, err
}

// GoProfile reads a Go cover profile into entries of source.
func GoProfile(file string, source coverage.Source) ([]coverage.Entry, error) {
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
