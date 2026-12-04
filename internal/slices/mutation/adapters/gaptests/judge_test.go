package gaptests

import (
	"errors"
	"slices"
	"testing"

	mutants "github.com/donvargax/itos-cc/internal/slices/mutation/domain"
)

type outcome = mutants.GapOutcome

var errExit = errors.New("exit status 1")

func TestJudgeReadsGoTestJSON(t *testing.T) {
	failed := `{"Action":"run","Test":"TestA"}
{"Action":"output","Test":"TestA","Output":"--- FAIL: TestA (0.00s)\n"}
{"Action":"fail","Test":"TestA/sub"}
{"Action":"fail","Test":"TestA"}
{"Action":"fail","Test":"TestB"}
{"Action":"fail"}
`
	o := judge(failed, errExit)
	if o.Passed || !slices.Equal(o.FailedTests, []string{"TestA/sub", "TestB"}) || o.Panicked || o.BuildFailed || o.CutByClock {
		t.Errorf("a failure of two leaves: %+v", o)
	}
	if o := judge(`{"Action":"pass","Test":"TestA"}`, nil); !o.Passed || len(o.FailedTests) != 0 {
		t.Errorf("a pass: %+v", o)
	}
}

func TestJudgeReadsWhatWentWrong(t *testing.T) {
	cases := []struct {
		name, output string
		check        func(o outcome) bool
	}{
		{"a panic", `{"Action":"output","Test":"TestA","Output":"panic: runtime error: index out of range [3] with length 3\n"}` + "\n" + `{"Action":"fail","Test":"TestA"}`, func(o outcome) bool {
			return o.Panicked && o.PanicText == "panic: runtime error: index out of range [3] with length 3" && !o.CutByClock
		}},
		{"a fatal error", `{"Action":"output","Output":"fatal error: all goroutines are asleep - deadlock!\n"}`, func(o outcome) bool { return o.Panicked }},
		{"go's own time limit", `{"Action":"output","Output":"panic: test timed out after 10m0s\n"}`, func(o outcome) bool { return o.CutByClock && !o.Panicked }},
		{"a build failure in an event", `{"Action":"fail","Package":"p","FailedBuild":"p [p.test]"}`, func(o outcome) bool { return o.BuildFailed }},
		{"a build failure as text", "FAIL\tp [build failed]\n", func(o outcome) bool { return o.BuildFailed }},
		{"a setup failure as text", "FAIL\tp [setup failed]\n", func(o outcome) bool { return o.BuildFailed }},
	}
	for _, c := range cases {
		if o := judge(c.output, errExit); o.Passed || !c.check(o) {
			t.Errorf("%s: %+v", c.name, o)
		}
	}
}
