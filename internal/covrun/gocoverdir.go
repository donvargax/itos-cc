package covrun

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/donvargax/itos-cc/internal/project"
)

// Go's integration coverage: a binary built with go build -cover writes
// what it executed to the directory GOCOVERDIR names, and go tool covdata
// textfmt turns that into a profile. A project whose tests run its built
// binary opts in by building it with -cover when GOCOVERDIR is set.
//
// go test -cover sets each test binary's GOCOVERDIR to a directory of its
// own, whatever the environment says, and reads only the test binary's own
// data from it before deleting it, so a binary a test builds with -cover
// would write where nothing reads it. go test therefore runs each test
// binary through itos-cc (-exec), which sets GOCOVERDIR to the directory
// coverDirEnv names and runs it. The test binary's own data still goes
// where -test.gocoverdir says, so go test's profile is the same.

// ExecArg, as itos-cc's first argument, runs the rest as a command with
// GOCOVERDIR set to the directory coverDirEnv names: see ExecTest.
const ExecArg = "__exec-with-gocoverdir"

// coverDirEnv names the directory ExecTest sets GOCOVERDIR to: go test
// passes it on, while it replaces GOCOVERDIR.
const coverDirEnv = "ITOS_CC_GOCOVERDIR"

// Executable is the itos-cc go test runs each test binary through, which
// must handle ExecArg. While it is "", Go coverage reads no integration
// data.
var Executable string

// execFlag is the -exec value that runs a test binary through Executable,
// or "" when there is none. go test splits it into fields, a quoted field
// whole and without escapes.
func execFlag() string {
	switch {
	case Executable == "":
		return ""
	case !strings.Contains(Executable, `"`):
		return `"` + Executable + `" ` + ExecArg
	case !strings.Contains(Executable, "'"):
		return "'" + Executable + "' " + ExecArg
	}
	return ""
}

// ExecTest runs args, a test binary and its arguments as go test -exec
// passes them, with GOCOVERDIR set to the directory coverDirEnv names, and
// returns its exit code.
func ExecTest(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "itos-cc: "+ExecArg+" needs a command to run")
		return 2
	}
	cmd := exec.Command(args[0], args[1:]...) //nolint:gosec // the test binary and arguments go test -exec hands this wrapper
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	// Without the directory, the GOCOVERDIR go test -cover gave the test
	// binary reaches it unchanged: that run is go test's own.
	if dir := os.Getenv(coverDirEnv); dir != "" {
		cmd.Env = append(project.InheritedEnv(), "GOCOVERDIR="+dir)
	}
	err := cmd.Run()
	if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
		return max(exit.ExitCode(), 1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "itos-cc:", err)
		return 1
	}
	return 0
}

// integrate turns what the processes the tests started wrote to p.CoverDir
// into the report p.Integration, with p.Convert, removes the directory, and
// returns the report's path, or "" when nothing was written or the report
// could not be made, and why, when data was written that p has no
// converter for (ConverterMissing).
func (p Plan) integrate(log io.Writer) (string, string) {
	if p.CoverDir == "" {
		return "", ""
	}
	// This unsupervised run has always gone on when its scratch cannot be
	// removed; integrateSupervised reports it.
	defer func() { _ = p.removeCoverDir() }()
	if err := p.dropRunnerData(); err != nil {
		logf(log, "itos-cc: coverage: %s: %v\n", p.Language, err)
		return "", ""
	}
	if !p.written() {
		return "", ""
	}
	if p.ConverterMissing != "" {
		return "", p.ConverterMissing
	}
	for _, args := range p.conversions() {
		logf(log, "itos-cc: coverage %s$ %s\n", p.convertDir(), displayArgs(args))
		cmd := exec.Command(args[0], args[1:]...) //nolint:gosec // the plan's conversion of its coverage data, which this package names
		cmd.Dir, cmd.Env = p.convertDir(), p.convertEnv()
		cmd.Stdout = log
		cmd.Stderr = log
		if err := cmd.Run(); err != nil {
			logf(log, "itos-cc: coverage: %s: %v\n", p.Language, err)
			return "", ""
		}
	}
	return p.Integration, ""
}

// convertDir is where p's Convert commands run: ConvertDir, else Dir.
func (p Plan) convertDir() string {
	if p.ConvertDir != "" {
		return p.ConvertDir
	}
	return p.Dir
}

// conversions is p's Convert commands: those ConvertWritten gives from the
// files written, when it is set.
func (p Plan) conversions() [][]string {
	if p.ConvertWritten == nil {
		return p.Convert
	}
	found, _ := filepath.Glob(filepath.Join(p.CoverDir, p.Written))
	sort.Strings(found)
	return p.ConvertWritten(found)
}

// BridgeEnv is the environment that makes a command run under go test write
// the data of the -cover binaries it starts to dir: GOCOVERDIR for a command
// that starts a binary itself, and, for each go test it runs, the bridge
// above, which is GOFLAGS gaining go test's -exec through Executable and
// coverDirEnv naming dir. goflags is the GOFLAGS the command would have had.
// Without an Executable, or with one go test cannot be told, only GOCOVERDIR
// is set.
func BridgeEnv(dir, goflags string) []string {
	env := []string{"GOCOVERDIR=" + dir}
	flag := execFlag()
	if flag == "" || strings.Contains(flag, "'") {
		return env
	}
	token := "'-exec=" + flag + "'"
	if goflags != "" {
		token = goflags + " " + token
	}
	return append(env, coverDirEnv+"="+dir, "GOFLAGS="+token)
}
