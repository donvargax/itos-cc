package gaptests

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// go test -overlay replaces a source for the compiler, but not for the cover
// tool, which go starts on the file as the disk holds it: a mutant would run
// with the counters of the unmutated code, and pass. So the runs that count
// work go through a -toolexec program that starts the cover tool on the
// mutant's file where the overlay replaces the file it is given, and starts
// every other tool as it is. It is built once from this source, with the
// Go toolchain that runs the tests, into the runner's own folder.
const toolexecSource = `package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		os.Exit(2)
	}
	var replace map[string]string
	if strings.TrimSuffix(filepath.Base(args[0]), ".exe") == "cover" {
		if data, err := os.ReadFile(os.Getenv("ITOS_CC_GAPS_OVERLAY")); err == nil {
			var overlay struct{ Replace map[string]string }
			if json.Unmarshal(data, &overlay) == nil {
				replace = overlay.Replace
			}
		}
	}
	for i, arg := range args {
		if to := replace[arg]; to != "" {
			args[i] = to
		}
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin, cmd.Stderr = os.Stdin, os.Stderr
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	text := out.String()
	// go keys its cache by what the cover tool says it is, not by the files
	// it is given, so a mutant's would take an earlier one's result: the
	// content of the files that stand in is part of what it says.
	if len(args) == 2 && args[1] == "-V=full" && len(replace) > 0 {
		var keys []string
		for key := range replace {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		sum := sha256.New()
		for _, key := range keys {
			data, _ := os.ReadFile(replace[key])
			sum.Write([]byte(key))
			sum.Write(data)
		}
		text = strings.TrimRight(text, "\n") + " mutant=" + hex.EncodeToString(sum.Sum(nil)[:8]) + "\n"
	}
	os.Stdout.WriteString(text)
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			os.Exit(exit.ExitCode())
		}
		os.Exit(1)
	}
}
`

// overlayEnv names the overlay file the program reads.
const overlayEnv = "ITOS_CC_GAPS_OVERLAY"

// toolexecProgram is the built program, made on first use.
func (r *Runner) toolexecProgram() (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.toolexec != "" {
		return r.toolexec, nil
	}
	dir, err := os.MkdirTemp("", "itos-cc-gaps-tool-")
	if err != nil {
		return "", err
	}
	r.folder = dir
	src := filepath.Join(dir, "main.go")
	if err := os.WriteFile(src, []byte(toolexecSource), 0o600); err != nil {
		return "", err
	}
	name := "toolexec"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	program := filepath.Join(dir, name)
	cmd := exec.Command("go", "build", "-o", program, src) //nolint:gosec // go, building the program above
	cmd.Dir = dir
	// The program is stdlib alone: no module of the project, whatever it holds.
	cmd.Env = append(os.Environ(), "GO111MODULE=off", "GOFLAGS=")
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("go build of the cover program: %w\n%s", err, out)
	}
	r.toolexec = program
	return program, nil
}

// Close removes what the runner made.
func (r *Runner) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.folder == "" {
		return nil
	}
	err := os.RemoveAll(r.folder)
	r.folder, r.toolexec = "", ""
	return errors.Join(err)
}
