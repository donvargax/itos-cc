package findings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAppendMakesTheFileAndKeepsWhatIsThere(t *testing.T) {
	dir := t.TempDir()
	f := File{Dir: dir}
	if err := f.Append("out.txt", "one\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Append("out.txt", "two\n"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "out.txt"))
	if err != nil || string(got) != "one\ntwo\n" {
		t.Fatalf("%q, %v", got, err)
	}
	if err := f.Append(filepath.Join("missing", "out.txt"), "x"); err == nil {
		t.Fatal("a folder that is not there is no error")
	}
}
