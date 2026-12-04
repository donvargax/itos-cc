package gaptests

import (
	"encoding/json"
	"slices"
	"strings"

	mutants "github.com/donvargax/itos-cc/internal/slices/mutation/domain"
)

// judge reads what go test -json printed, and how it exited, as what a run
// did: which tests failed, whether the code panicked, whether it built, and
// whether go's own time limit cut it. Output that is no JSON event, such as
// a compiler's, is read as the text it is.
func judge(output string, exit error) mutants.GapOutcome {
	o := mutants.GapOutcome{Passed: exit == nil}
	var failed []string
	for _, line := range strings.Split(output, "\n") {
		var event struct {
			Action, Test, Output, FailedBuild string
		}
		if json.Unmarshal([]byte(line), &event) != nil {
			event.Action, event.Output = "output", line+"\n"
		}
		switch event.Action {
		case "fail":
			if event.Test != "" {
				failed = append(failed, event.Test)
			}
			o.BuildFailed = o.BuildFailed || event.FailedBuild != ""
		case "output":
			scan(&o, event.Output)
		}
	}
	// A parent test fails because its subtests do: the leaves are the tests
	// that judged.
	for _, name := range failed {
		if !slices.ContainsFunc(failed, func(other string) bool { return strings.HasPrefix(other, name+"/") }) {
			o.FailedTests = append(o.FailedTests, name)
		}
	}
	slices.Sort(o.FailedTests)
	o.FailedTests = slices.Compact(o.FailedTests)
	return o
}

// scan reads one line of output.
func scan(o *mutants.GapOutcome, text string) {
	switch {
	case strings.Contains(text, "[build failed]"), strings.Contains(text, "[setup failed]"):
		o.BuildFailed = true
	case strings.HasPrefix(text, "panic: test timed out after"):
		o.CutByClock = true
	case (strings.HasPrefix(text, "panic: ") || strings.HasPrefix(text, "fatal error: ")) && !o.Panicked:
		o.Panicked, o.PanicText = true, strings.TrimSpace(text)
	}
}
