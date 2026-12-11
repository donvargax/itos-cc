package gitdiff_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/coverage/adapters/gitdiff"
	"github.com/donvargax/itos-cc/internal/slices/coverage/domain"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.email=a@example.com", "-c", "user.name=a", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestChangesAreTheHunksAgainstTheMergeBaseOfTheWorkingTree(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	write(t, dir, "a/a.go", "one\ntwo\nthree\n")
	write(t, dir, "gone.go", "x\ny\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "base")
	git(t, dir, "switch", "-q", "-c", "topic")
	write(t, dir, "a/a.go", "one\nTWO\nthree\nfour\nfive\n")
	git(t, dir, "rm", "-q", "gone.go")
	write(t, dir, "new.go", "n1\nn2\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "change")
	git(t, dir, "switch", "-q", "main")
	write(t, dir, "main_only.go", "m\n") // main moved on: not part of the topic's change
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "main moves")
	git(t, dir, "switch", "-q", "topic")
	write(t, dir, "a/a.go", "one\nTWO\nthree\nfour\nfive\nsix\n") // uncommitted, in the working tree

	got, err := gitdiff.Diff{Dir: dir}.Changes(context.Background(), "main")
	if err != nil {
		t.Fatalf("Changes: %v", err)
	}
	want := []domain.Change{
		{Path: "a/a.go", Hunks: []domain.Hunk{{Start: 2, Count: 1}, {Start: 4, Count: 3}}},
		{Path: "gone.go", Deleted: true, Hunks: []domain.Hunk{{Start: 0, Count: 0}}},
		{Path: "new.go", Hunks: []domain.Hunk{{Start: 1, Count: 2}}},
	}
	if !slices.EqualFunc(got, want, func(a, b domain.Change) bool {
		return a.Path == b.Path && a.Deleted == b.Deleted && slices.Equal(a.Hunks, b.Hunks)
	}) {
		t.Errorf("Changes = %+v, want %+v", got, want)
	}
}

func TestAnUnreadableBaseIsErrBase(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "first")
	for _, base := range []string{"no-such-ref", "--output=x"} {
		if _, err := (gitdiff.Diff{Dir: dir}).Changes(context.Background(), base); !errors.Is(err, domain.ErrBase) {
			t.Errorf("base %q: %v, want ErrBase", base, err)
		}
	}
}

func TestAFolderInNoRepositoryIsErrNoRepository(t *testing.T) {
	if _, err := (gitdiff.Diff{Dir: t.TempDir()}).Changes(context.Background(), "main"); !errors.Is(err, domain.ErrNoRepository) {
		t.Errorf("error %v, want ErrNoRepository", err)
	}
}
