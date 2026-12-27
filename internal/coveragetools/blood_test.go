package coveragetools

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"testing"

	"github.com/donvargax/itos-cc/internal/coverage/port"
)

// The scenarios run Blood's runner as a fake (CI has no blood), so what it
// prints, captured from blood 0.0.19, is read here.
func TestBloodReachReadsWhatBloodPrints(t *testing.T) {
	for _, tc := range []struct {
		name, out string
		tests     []string
		fails     bool
	}{
		{"picked", `{"choices":[{"name":"semver.tests.a b"},{"name":"semver.tests.c"}],"refusals":[],"picked":2}`, []string{"semver.tests.a b", "semver.tests.c"}, false},
		{"none", `{"choices":[],"refusals":[{"name":"semver.unused","why":"no matching tests"}],"picked":0,"exit_code":2}`, nil, false},
		{"unknown", `{"choices":[],"refusals":[{"name":"semver.nope","why":"unknown test target"}],"picked":0}`, nil, true},
		{"incomplete", `{"choices":[{"name":"probe.tests.twice"}],"refusals":[{"why":"incomplete reach: [check] rejected untyped_literal"}],"picked":1}`, nil, true},
		{"no project", `{"ok":false,"error":"no_project","message":"no Blood workspace or package found"}`, nil, true},
		{"no json", `error: something`, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reach := BloodReach{Execute: func(_ context.Context, cmd *exec.Cmd) error {
				_, err := cmd.Stdout.Write([]byte(tc.out))
				return err
			}}
			tests, err := reach.Reaching(t.Context(), t.TempDir(), "semver.x")
			if (err != nil) != tc.fails || !slices.Equal(tests, tc.tests) {
				t.Fatalf("got %v, %v", tests, err)
			}
		})
	}
	for _, tc := range []struct {
		name    string
		failure error
		missing bool
		group   int
	}{
		{"not installed", &exec.Error{Name: "blood", Err: exec.ErrNotFound}, true, 0},
		{"group left", port.CleanupFailed{ProcessGroup: 7, Command: "blood test"}, false, 7},
	} {
		reach := BloodReach{Execute: func(context.Context, *exec.Cmd) error { return tc.failure }}
		_, err := reach.Reaching(t.Context(), t.TempDir(), "x")
		var failed port.ReachFailed
		if !errors.As(err, &failed) || failed.Missing != tc.missing || (failed.Cleanup != nil) != (tc.group != 0) ||
			tc.group != 0 && failed.Cleanup.ProcessGroup != tc.group {
			t.Errorf("%s: got %#v", tc.name, err)
		}
	}
}
