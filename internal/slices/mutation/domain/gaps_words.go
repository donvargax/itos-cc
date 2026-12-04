package domain

import (
	"fmt"
	"strings"
)

// gapNextStep is the step an agent takes next for a gap, written as
// oracle-gaps words its directives (TanStack Oracles, MIT): the verdict's
// own, naming the owners, the change and the work. detail is what the run
// found: the failing owners of a blocked mutant, joined by NUL, the flaky
// ones of an indeterminate, after "flaky:", or a panic's first line.
func gapNextStep(r GapRecord, owners []GapTest, detail string) string {
	change := fmt.Sprintf("%s from %s", gapChange(r.Original), gapChange(r.Replacement))
	switch r.Verdict {
	case GapKilled:
		return ""
	case GapSurvived:
		return fmt.Sprintf("add an assertion in %s that tells %s in %s", gapOwnersPhrase(owners), change, r.Function)
	case GapExtraWork:
		return fmt.Sprintf("assert in %s that the result is reached without the extra work (its work rose from %d to %d blocks run), or record why the extra work is acceptable", gapOwnersPhrase(owners), r.WorkBaseline, r.WorkMutant)
	case GapBlocked:
		failing := strings.Split(detail, "\x00")
		return fmt.Sprintf("make %s pass with no mutant, then check again: this mutant waits for %s", gapCodes(failing), map[bool]string{true: "it", false: "them"}[len(failing) == 1])
	case GapCrashed:
		return fmt.Sprintf("the code panicked (%s) where no test judged it: record the panic as an observation in %s, and assert what this input must give", gapPanic(detail), gapOwnersPhrase(owners))
	case GapIndeterminate:
		if flaky, ok := strings.CutPrefix(detail, "flaky:"); ok {
			return fmt.Sprintf("make %s deterministic: control its clock, its random seed and the files it shares, so its failures judge this code", gapCodes(strings.Split(flaky, "\x00")))
		}
		if strings.HasPrefix(detail, "the mutant does not build") {
			return "the mutant does not build, so no test judged it: write the function so that this change compiles, or leave it out of the sites with exclude in itos-cc.yaml"
		}
		return fmt.Sprintf("%s: bound the work of %s so that it ends inside the time limit, then check again", detail, gapOwnersPhrase(owners))
	case GapTimeout:
		return fmt.Sprintf("bound the run of %s so that it ends, and let an assertion reject a run that does not", gapOwnersPhrase(owners))
	case GapUncovered:
		return fmt.Sprintf("add a test that runs %s and asserts on its result", r.Function)
	}
	return ""
}

// gapOwnersPhrase names the owners, scenarios first: "scenario ID-A-01",
// "TestA", "TestA and TestB".
func gapOwnersPhrase(owners []GapTest) string {
	var names []string
	for _, t := range owners {
		if t.Scenario {
			names = append(names, "scenario "+t.Name)
		} else {
			names = append(names, "`"+t.Name+"`")
		}
	}
	return strings.Join(names, " or ")
}

func gapCodes(names []string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = "`" + n + "`"
	}
	return strings.Join(quoted, ", ")
}

// gapPanic is a panic's text as one short line that fits a code span.
func gapPanic(text string) string {
	text = strings.ReplaceAll(text, "`", "'")
	text, _, _ = strings.Cut(text, "\n")
	if len(text) > 120 {
		text = text[:120]
	}
	if text == "" {
		return "no message"
	}
	return text
}

// gapChange is a changed text as a code span, or says it is deleted.
func gapChange(text string) string {
	if text == "" {
		return "(deleted)"
	}
	return "`" + text + "`"
}
