package covrun

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestMain lets go test's -exec run this test binary as itos-cc's wrapper.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == ExecArg {
		os.Exit(ExecTest(os.Args[2:]))
	}
	os.Exit(m.Run())
}

// scenarioLine is the line of Scenario in price.go, which only the child runs.
const scenarioLine = "price.go:5."

func cacheFixture(t *testing.T, child bool) (dir string, sources []string) {
	t.Helper()
	dir = t.TempDir()
	files := map[string]string{
		"go.mod":              "module example.com/m\n\ngo 1.22\n",
		"price/price.go":      "package price\n\nfunc Price() int { return 1 }\n\nfunc Scenario() int { return 2 }\n",
		"price/price_test.go": "package price\n\nimport \"testing\"\n\nfunc TestPrice(t *testing.T) {\n\tif Price() != 1 {\n\t\tt.Fatal(\"price\")\n\t}\n}\n",
	}
	if child {
		files["cmd/child/main.go"] = "package main\n\nimport \"example.com/m/price\"\n\nfunc main() { _ = price.Scenario() }\n"
		files["price/price_test.go"] = cacheChildTest
	}
	writeFiles(t, dir, files)
	return dir, []string{filepath.Join(dir, "price", "price.go")}
}

// cacheChildTest also builds the child with -cover when GOCOVERDIR is set and runs it.
const cacheChildTest = `package price

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPrice(t *testing.T) {
	if Price() != 1 {
		t.Fatal("price")
	}
	bin := filepath.Join(t.TempDir(), "child.exe")
	args := []string{"build", "-o", bin, "../cmd/child"}
	if os.Getenv("GOCOVERDIR") != "" {
		args = []string{"build", "-cover", "-o", bin, "../cmd/child"}
	}
	if out, err := exec.Command("go", args...).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, err := exec.Command(bin).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
`

// runPlan runs the plan's go test in the shared go cache.
func runPlan(t *testing.T, plan Plan) string {
	t.Helper()
	args := plan.Commands[0]
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = plan.Dir
	cmd.Env = append(os.Environ(), "GOFLAGS=")
	cmd.Env = append(cmd.Env, plan.CoverEnv...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return string(out)
}

// A repeated unit-only measurement of unchanged code is answered from go's
// result cache, which still recreates the same statement data in the new profile.
func TestGoRepeatedUnitMeasurementIsCachedAndWritesTheSameProfile(t *testing.T) {
	saved := Executable
	defer func() { Executable = saved }()
	Executable = ""
	dir, sources := cacheFixture(t, false)
	out := t.TempDir()
	plan := goPlan(dir, out, sources, false)
	runPlan(t, plan)
	first, err := os.ReadFile(plan.Reports[0])
	if err != nil || !strings.Contains(string(first), "price.go") {
		t.Fatalf("first profile %q: %v", first, err)
	}
	if err := os.Remove(plan.Reports[0]); err != nil {
		t.Fatal(err)
	}
	if got := runPlan(t, plan); !strings.Contains(got, "(cached)") {
		t.Errorf("repeat was not answered from the cache:\n%s", got)
	}
	second, err := os.ReadFile(plan.Reports[0])
	if err != nil || string(second) != string(first) {
		t.Errorf("cached repeat wrote %q, want %q (%v)", second, first, err)
	}
}

// Each wrapped run of a covered child counts its statement afresh, cache or not.
func TestGoRepeatedWrappedMeasurementCountsTheChildAfresh(t *testing.T) {
	saved := Executable
	defer func() { Executable = saved }()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	Executable = exe
	dir, sources := cacheFixture(t, true)
	out := t.TempDir()
	plan := goPlan(dir, out, sources, false)
	for run := 1; run <= 2; run++ {
		if err := os.RemoveAll(plan.CoverDir); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(plan.CoverDir, 0o755); err != nil {
			t.Fatal(err)
		}
		runPlan(t, plan)
		conv := plan.Convert[0]
		cmd := exec.Command(conv[0], conv[1:]...)
		cmd.Dir = plan.ConvertDir
		if msg, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("run %d: %v\n%s", run, err, msg)
		}
		data, err := os.ReadFile(plan.Integration)
		if err != nil || !scenarioCounted(string(data)) {
			t.Errorf("run %d: integration data %q (%v), want the child's Scenario statement counted", run, data, err)
		}
	}
}

// scenarioCounted says whether the profile has a Scenario block with a positive count.
func scenarioCounted(profile string) bool {
	for _, line := range strings.Split(profile, "\n") {
		if !strings.Contains(line, scenarioLine) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[2] != "0" {
			return true
		}
	}
	return false
}
