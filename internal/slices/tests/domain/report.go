package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Format is how a test run's report is written: go test -json's JSON lines,
// or a Cucumber JSON report, which Cucumber.js, behave, Cucumber-JVM and
// godog all write.
type Format string

// The formats a report is read in.
const (
	FormatGo       Format = "go"
	FormatCucumber Format = "cucumber"
)

// The two ways a report cannot be read.
var (
	// ErrUnknownFormat is input that is neither go test -json nor Cucumber
	// JSON.
	ErrUnknownFormat = errors.New("it is neither go test -json nor Cucumber JSON")
	// ErrUnreadable is input of a format that does not parse as it.
	ErrUnreadable = errors.New("it cannot be read")
)

// Status is how a test ended.
type Status string

// The ways a test ends.
const (
	StatusPassed  Status = "passed"
	StatusFailed  Status = "failed"
	StatusSkipped Status = "skipped"
)

// Result is one test of a run: a unit test (a Go package and the name of its
// test, the name empty for the whole package) or a scenario (its ID tag, its
// name and its feature file).
type Result struct {
	Scenario bool
	Package  string
	Name     string
	ID       string
	File     string
	// Row tells a scenario's rows apart: an outline's example rows, a plain
	// scenario's one.
	Row     string
	Status  Status
	Seconds float64
	// Reason is why a skipped test was skipped.
	Reason string
	// Failure is the first lines of what a failed test said.
	Failure []string
	// FailureFile is the file the failure names, "" for none.
	FailureFile string
}

// Label is the test as the tables name it: a scenario's ID, or its name
// without one; a unit test's package and name.
func (r Result) Label() string {
	switch {
	case r.Scenario && r.ID != "":
		return r.ID
	case r.Scenario:
		return r.Name
	case r.Name == "":
		return r.Package
	}
	return r.Package + " " + r.Name
}

// Sub is whether the result is a subtest, which the timings leave to its
// parent.
func (r Result) Sub() bool { return !r.Scenario && strings.Contains(r.Name, "/") }

// Run is a test run as its report tells it: the log it printed, each test
// and the time of each Go package.
type Run struct {
	Format   Format
	Log      []string
	Results  []Result
	Packages map[string]float64
}

// DetectFormat is the format a report starts as: [ is Cucumber's array of
// features, { go test -json's first line.
func DetectFormat(data []byte) (Format, error) {
	text := bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if len(text) == 0 {
		return "", fmt.Errorf("%w: it is empty", ErrUnreadable)
	}
	switch text[0] {
	case '[':
		return FormatCucumber, nil
	case '{':
		return FormatGo, nil
	}
	return "", ErrUnknownFormat
}

// ReadReport reads a report in format, detected when it is empty. module is
// the Go module's path, which turns a test's import path into the ./ path
// the plan and the timings name its package by.
func ReadReport(data []byte, format Format, module string) (Run, error) {
	if format == "" {
		detected, err := DetectFormat(data)
		if err != nil {
			return Run{}, err
		}
		format = detected
	}
	switch format {
	case FormatCucumber:
		return readCucumber(data)
	case FormatGo:
		return readGo(data, module)
	}
	return Run{}, ErrUnknownFormat
}

// ModulePath is the module a go.mod names, "" when it names none.
func ModulePath(gomod []byte) string {
	for _, line := range strings.Split(string(gomod), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module"); ok && rest != "" && (rest[0] == ' ' || rest[0] == '\t') {
			return strings.Trim(strings.TrimSpace(rest), `"`)
		}
	}
	return ""
}

// PackagePath is a Go package's import path as the ./ path from the module's
// folder, or itself when it is not in the module.
func PackagePath(pkg, module string) string {
	switch {
	case module == "":
		return pkg
	case pkg == module:
		return "."
	}
	if rest, ok := strings.CutPrefix(pkg, module+"/"); ok {
		return "./" + rest
	}
	return pkg
}

type goEvent struct {
	Action  string
	Package string
	Test    string
	Output  string
	Elapsed float64
}

type goKey struct{ pkg, test string }

// readGo reads go test -json's lines. The log is every Output as it came,
// which is what go test -v printed.
func readGo(data []byte, module string) (Run, error) {
	run := Run{Format: FormatGo, Packages: map[string]float64{}}
	var log strings.Builder
	outputs := map[goKey]*strings.Builder{}
	failedIn := map[string]bool{}
	var failedPackages []string
	events := 0
	for n, line := range bytes.Split(data, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var e goEvent
		if err := json.Unmarshal(line, &e); err != nil || e.Action == "" {
			return Run{}, fmt.Errorf("%w: line %d is not a go test -json event", ErrUnreadable, n+1)
		}
		events++
		key := goKey{e.Package, e.Test}
		switch e.Action {
		case "output":
			log.WriteString(e.Output)
			if outputs[key] == nil {
				outputs[key] = &strings.Builder{}
			}
			_, _ = outputs[key].WriteString(e.Output)
		case "pass", "fail", "skip":
			status := map[string]Status{"pass": StatusPassed, "fail": StatusFailed, "skip": StatusSkipped}[e.Action]
			pkg := PackagePath(e.Package, module)
			if e.Test == "" {
				run.Packages[pkg] = e.Elapsed
				if status == StatusFailed {
					failedPackages = append(failedPackages, e.Package)
				}
				continue
			}
			r := Result{Package: pkg, Name: e.Test, Status: status, Seconds: e.Elapsed}
			lines := goLines(outputs[key])
			switch status {
			case StatusSkipped:
				r.Reason = goReason(lines)
			case StatusFailed:
				r.Failure, r.FailureFile = failureOf(lines)
				failedIn[e.Package] = true
			}
			run.Results = append(run.Results, r)
		}
	}
	if events == 0 {
		return Run{}, fmt.Errorf("%w: it holds no go test -json event", ErrUnreadable)
	}
	for _, pkg := range failedPackages {
		if !failedIn[pkg] {
			r := Result{Package: PackagePath(pkg, module), Status: StatusFailed}
			r.Failure, r.FailureFile = failureOf(goLines(outputs[goKey{pkg, ""}]))
			run.Results = append(run.Results, r)
		}
	}
	run.Log = splitLines(log.String())
	return run, nil
}

func goLines(b *strings.Builder) []string {
	if b == nil {
		return nil
	}
	return splitLines(b.String())
}

func splitLines(text string) []string {
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// goNoise is a line go test prints about a test, not from it.
func goNoise(line string) bool {
	line = strings.TrimSpace(line)
	return line == "" || strings.HasPrefix(line, "=== ") || strings.HasPrefix(line, "--- ") || line == "FAIL" || line == "PASS"
}

var goPosition = regexp.MustCompile(`^(\S+\.go):\d+:`)

// goReason is what a test said when it skipped itself: the first line it
// printed, without the file and line t.Skip puts before it.
func goReason(lines []string) string {
	for _, line := range lines {
		if goNoise(line) {
			continue
		}
		line = strings.TrimSpace(line)
		if loc := goPosition.FindString(line); loc != "" {
			line = strings.TrimSpace(strings.TrimPrefix(line, loc))
		}
		if line != "" {
			return line
		}
	}
	return "no reason given"
}

// failureLines is how many lines of a failure the reports keep.
const failureLines = 5

// failureOf is the first lines a failed test printed and the file the first
// of them names.
func failureOf(lines []string) (failure []string, file string) {
	for _, line := range lines {
		if goNoise(line) {
			continue
		}
		line = strings.TrimSpace(line)
		if m := goPosition.FindStringSubmatch(line); m != nil && file == "" {
			file = m[1]
		}
		if len(failure) < failureLines {
			failure = append(failure, line)
		}
	}
	return failure, file
}

type cucumberFeature struct {
	URI      string            `json:"uri"`
	Name     string            `json:"name"`
	Elements []cucumberElement `json:"elements"`
}

type cucumberElement struct {
	ID      string `json:"id"`
	Line    int    `json:"line"`
	Keyword string `json:"keyword"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Tags    []struct {
		Name string `json:"name"`
	} `json:"tags"`
	Steps []cucumberStep `json:"steps"`
}

type cucumberStep struct {
	Keyword string `json:"keyword"`
	Name    string `json:"name"`
	Result  struct {
		Status   string  `json:"status"`
		Duration float64 `json:"duration"`
		Error    string  `json:"error_message"`
	} `json:"result"`
}

// readCucumber reads the standard Cucumber JSON: an array of features with
// their elements and steps, each step's result a status and a duration in
// nanoseconds.
func readCucumber(data []byte) (Run, error) {
	var features []cucumberFeature
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), &features); err != nil {
		return Run{}, fmt.Errorf("%w: %v", ErrUnreadable, err)
	}
	run := Run{Format: FormatCucumber, Packages: map[string]float64{}}
	for _, f := range features {
		run.Log = append(run.Log, "Feature: "+f.Name)
		for _, el := range f.Elements {
			keyword := strings.TrimSpace(el.Keyword)
			if keyword == "" {
				keyword = "Scenario"
			}
			scenarioAt := len(run.Log)
			run.Log = append(run.Log, "  "+keyword+": "+el.Name)
			result := Result{Scenario: true, Name: el.Name, File: f.URI, Row: fmt.Sprintf("%s:%d:%s", f.URI, el.Line, el.ID), Status: StatusPassed}
			for _, t := range el.Tags {
				if result.ID == "" && strings.HasPrefix(t.Name, "@ID-") {
					result.ID = t.Name
				}
			}
			for _, s := range el.Steps {
				seconds := s.Result.Duration / 1e9
				step := strings.TrimSpace(strings.TrimSpace(s.Keyword) + " " + s.Name)
				run.Log = append(run.Log, fmt.Sprintf("    %s: %s (%.2fs)", step, s.Result.Status, seconds))
				result.Seconds += seconds
				message := firstLines(s.Result.Error, failureLines)
				for _, line := range message {
					run.Log = append(run.Log, "      "+line)
				}
				switch s.Result.Status {
				case "passed":
				case "skipped", "pending", "undefined":
					if result.Status == StatusPassed {
						result.Status = StatusSkipped
						result.Reason = fmt.Sprintf("step %q is %s", step, s.Result.Status)
						if len(message) > 0 {
							result.Reason = message[0]
						}
					}
				default:
					result.Status = StatusFailed
					if len(result.Failure) == 0 {
						result.Failure = message
						if len(message) == 0 {
							result.Failure = []string{fmt.Sprintf("step %q is %s", step, s.Result.Status)}
						}
					}
				}
			}
			if result.Status != StatusPassed {
				run.Log[scenarioAt] += " (" + string(result.Status) + ")"
			}
			if el.Type != "background" {
				run.Results = append(run.Results, result)
			}
		}
	}
	return run, nil
}

// firstLines is the first n non-blank lines of text, trimmed.
func firstLines(text string, n int) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" && len(lines) < n {
			lines = append(lines, line)
		}
	}
	return lines
}
