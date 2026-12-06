package gotool

import (
	"reflect"
	"testing"
)

func TestTargetsInKeepsOnlyTheFuzzNames(t *testing.T) {
	got := targetsIn("FuzzParse\nFuzzFormat\nok  \texample.com/m/parse\t0.003s\n")
	if want := []string{"FuzzParse", "FuzzFormat"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	if got := targetsIn("?   \texample.com/m\t[no test files]\n"); got != nil {
		t.Fatalf("a package with no test files has targets %v", got)
	}
}

func TestFailingInputsAreThePathsGoSaidItWrote(t *testing.T) {
	out := "fuzz: elapsed: 0s, gathering baseline coverage: 0/1 completed\n--- FAIL: FuzzCrash (0.10s)\n    --- FAIL: FuzzCrash (0.00s)\n        crashy_test.go:12: boom\n    \n    Failing input written to testdata/fuzz/FuzzCrash/abc123\n    To re-run:\n    go test -run=FuzzCrash/abc123\nFAIL\n"
	if got, want := failingInputs(out), []string{"testdata/fuzz/FuzzCrash/abc123"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
}

func TestPackagesAreRelativeToTheProjectFolder(t *testing.T) {
	g := Go{Dir: "/work/m"}
	got := g.parsePackages("example.com/m\t/work/m\nexample.com/m/parse\t/work/m/parse\nother.com/x\t/elsewhere/x\n")
	var dirs []string
	for _, p := range got {
		dirs = append(dirs, p.Dir)
	}
	if want := []string{".", "parse", "/elsewhere/x"}; !reflect.DeepEqual(dirs, want) {
		t.Fatalf("%v, want %v", dirs, want)
	}
}
