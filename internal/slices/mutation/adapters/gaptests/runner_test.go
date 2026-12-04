package gaptests

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	mutants "github.com/donvargax/itos-cc/internal/slices/mutation/domain"
)

// module writes a Go module with Over, whose test makes it look like a place
// where >= and > differ, and Once, which no test runs.
func module(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{
		"go.mod":       "module example.com/m\n\ngo 1.22\n",
		"over.go":      "package m\n\nfunc Over(n int) bool { return n >= 10 }\n",
		"over_test.go": "package m\n\nimport \"testing\"\n\nfunc TestOver(t *testing.T) {\n\tif !Over(10) {\n\t\tt.Fatal(\"10 is over\")\n\t}\n}\n\nfunc TestNever(t *testing.T) {}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestRunnerFindsOwnersAndJudgesMutantsByThem(t *testing.T) {
	root := module(t)
	r := &Runner{Platform: "linux"}
	t.Cleanup(func() { _ = r.Close() })
	in := mutants.GapInputs{Root: root, Files: []string{"over.go"}}
	own, err := r.Owners(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	owned := func(name string) bool {
		profile := own.Profiles[mutants.GapTest{Name: name, Dir: "."}.Key()]
		return profile.Counts("over.go", 1, 9)
	}
	if !owned("TestOver") || owned("TestNever") {
		t.Errorf("TestOver owns Over and TestNever does not: %v", own.Profiles)
	}
	tests := []mutants.GapTest{{Name: "TestOver", Dir: "."}}
	base, err := r.Run(context.Background(), in, mutants.GapTrial{Tests: tests})
	if err != nil || !base.Passed || base.Work == 0 {
		t.Fatalf("baseline = %+v, %v", base, err)
	}
	source, err := os.ReadFile(filepath.Join(root, "over.go"))
	if err != nil {
		t.Fatal(err)
	}
	mutant := strings.Replace(string(source), ">=", ">", 1)
	got, err := r.Run(context.Background(), in, mutants.GapTrial{Tests: tests, Overlay: map[string][]byte{"over.go": []byte(mutant)}})
	if err != nil || got.Passed || !slices.Equal(got.FailedTests, []string{"TestOver"}) {
		t.Fatalf("the mutant, which the test must notice: %+v, %v", got, err)
	}
	if after, _ := os.ReadFile(filepath.Join(root, "over.go")); string(after) != string(source) {
		t.Error("the checkout was written")
	}
	again, err := r.Run(context.Background(), in, mutants.GapTrial{Tests: tests})
	if err != nil || !again.Passed || again.Work != base.Work {
		t.Errorf("after a mutant, the baseline is as it was: %+v, %v", again, err)
	}
}

func TestOverlayMapsEachFileToItsMutant(t *testing.T) {
	dir, root := t.TempDir(), t.TempDir()
	path, err := writeOverlay(dir, root, map[string][]byte{"a/b.go": []byte("package a\n")})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var overlay struct{ Replace map[string]string }
	if err := json.Unmarshal(data, &overlay); err != nil {
		t.Fatal(err)
	}
	to := overlay.Replace[filepath.Join(root, "a", "b.go")]
	if text, err := os.ReadFile(to); err != nil || string(text) != "package a\n" {
		t.Errorf("the overlay maps to %q: %q, %v", to, text, err)
	}
}

func TestPackagesNameTheirModuleAndImportPath(t *testing.T) {
	root := module(t)
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	packs, err := packages(mutants.GapInputs{Root: root, Files: []string{"over.go", "sub/x.go", "sub/y.go"}})
	if err != nil || len(packs) != 2 {
		t.Fatalf("packs = %+v, %v", packs, err)
	}
	if packs[1].path != "example.com/m/sub" || packs[1].rel != "sub" || packs[1].module != root {
		t.Errorf("sub = %+v", packs[1])
	}
	name := fileNamer(mutants.GapInputs{Root: root, Files: []string{"sub/x.go"}}, packs)
	if file, ok := name("example.com/m/sub/x.go"); !ok || file != "sub/x.go" {
		t.Errorf("name = %q, %v", file, ok)
	}
	if _, ok := name("example.com/m/other.go"); ok {
		t.Error("a file nobody judges has no name")
	}
	if _, err := packages(mutants.GapInputs{Root: t.TempDir(), Files: []string{"a.go"}}); err == nil {
		t.Error("no go.mod is an error")
	}
}
