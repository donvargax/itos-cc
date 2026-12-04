package golang_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/tests/adapters/golang"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

func TestTestReadsAPackageAndATestName(t *testing.T) {
	l := golang.Language{}
	if got, ok := l.Test("./internal/billing  TestInvoiceTotal"); !ok || got != (domain.TestRef{Package: "./internal/billing", Name: "TestInvoiceTotal"}) {
		t.Errorf("Test = %+v, %v", got, ok)
	}
	if got, ok := l.Test(". TestRoot"); !ok || got.Package != "." {
		t.Errorf("the root package = %+v, %v", got, ok)
	}
	for _, bad := range []string{"", "./a", "./a TestA extra", "./a notATest", "a TestA", "./... TestA"} {
		if _, ok := l.Test(bad); ok {
			t.Errorf("Test(%q) was read", bad)
		}
	}
}

func TestCommandsAreBuiltFromTheirParts(t *testing.T) {
	l := golang.Language{}
	if l.Key() != "go" || l.Suite() != "./features" {
		t.Errorf("key %q, suite %q", l.Key(), l.Suite())
	}
	if got, want := l.Scenarios(l.ScenarioTemplate(), []string{"@smoke", "@ID-B-2"}, []string{"@ID-A-1", "@ID-B-2"}, "r.json"), "go test ./features -godog.tags='@smoke,@ID-B-2' -godog.format=cucumber:r.json"; got != want {
		t.Errorf("Scenarios = %q, want %q", got, want)
	}
	if got, want := l.Scenarios("{ids}|{tags}|{report}|{ids}", []string{"@ID-A-1", "@ID-B-2"}, []string{"@ID-A-1", "@ID-B-2"}, "{tags}"), "ID-A-1 ID-B-2|'@ID-A-1,@ID-B-2'|{tags}|ID-A-1 ID-B-2"; got != want {
		t.Errorf("placeholders = %q, want %q", got, want)
	}
	unit := l.Unit([]domain.UnitTest{{TestRef: domain.TestRef{Package: "./a", Name: "TestB"}}, {TestRef: domain.TestRef{Package: "./a", Name: "TestA"}}, {TestRef: domain.TestRef{Package: "./a", Name: "TestB"}}, {TestRef: domain.TestRef{Package: "./b"}}, {TestRef: domain.TestRef{Package: "./c", Name: "TestC"}}, {TestRef: domain.TestRef{Package: "./c"}}})
	if want := "itoscc_status=0; go test ./a -run '^(TestB|TestA)$' || itoscc_status=1; go test ./b || itoscc_status=1; go test ./c || itoscc_status=1; [ \"$itoscc_status\" = 0 ]"; unit != want {
		t.Errorf("Unit = %q, want %q", unit, want)
	}
	skip := l.Unit([]domain.UnitTest{{TestRef: domain.TestRef{Package: "./d"}, Except: []string{"TestA", "TestB"}}, {TestRef: domain.TestRef{Package: "./d", Name: "TestC"}}})
	if want := "itoscc_status=0; go test ./d -run '^(TestC)$' || itoscc_status=1; go test ./d -skip '^(TestA|TestB)$' || itoscc_status=1; [ \"$itoscc_status\" = 0 ]"; skip != want {
		t.Errorf("Unit with a catch-all = %q, want %q", skip, want)
	}
}

// stubGo puts a go script first on PATH: it appends its arguments to a log and
// exits 1 for the package ./a, 0 otherwise.
func stubGo(t *testing.T) (env []string, log string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stub go is a POSIX script the runner's bash does not find on PATH; the generated line is covered on Windows by the unit test")
	}
	dir := t.TempDir()
	log = filepath.Join(dir, "calls")
	script := "#!/bin/sh\necho \"$*\" >> " + log + "\n[ \"$2\" != ./a ]\n"
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH")), log
}

func twoPackageJob() string {
	return golang.Language{}.Unit([]domain.UnitTest{{TestRef: domain.TestRef{Package: "./a"}}, {TestRef: domain.TestRef{Package: "./b"}}})
}

func runShell(t *testing.T, script string) (calls string, err error) {
	t.Helper()
	env, log := stubGo(t)
	cmd := exec.Command("bash", "-c", script)
	cmd.Env = env
	err = cmd.Run()
	b, _ := os.ReadFile(log)
	return string(b), err
}

func TestAJobRunsEveryCallWhenTheFirstFailsUnderBash(t *testing.T) {
	calls, err := runShell(t, twoPackageJob())
	if want := "test ./a\ntest ./b\n"; calls != want {
		t.Errorf("calls = %q, want %q", calls, want)
	}
	if err == nil {
		t.Error("the job exited 0 though ./a failed")
	}
}

func TestAJobRunsEveryCallWhenTheFirstFailsUnderEval(t *testing.T) {
	// as go-ci.yml does: a go function in the shell, and the command evaluated.
	script := "go() { command go \"$@\"; }\neval " + shellQuote(twoPackageJob())
	calls, err := runShell(t, script)
	if want := "test ./a\ntest ./b\n"; calls != want {
		t.Errorf("calls = %q, want %q", calls, want)
	}
	if err == nil {
		t.Error("the eval exited 0 though ./a failed")
	}
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
