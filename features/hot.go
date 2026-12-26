// The steps of hot.feature: what hot prints and writes of a fixture
// repository's history, judged from its output, .metrics/hot.json and git,
// as every step here, from the outside.
package features

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/cucumber/godog"
)

// hotState is one hot.feature scenario's state beside the world's.
type hotState struct {
	w *world
	// commits is how many commits the scenario made, which tells their
	// contents apart.
	commits int
}

// hotFeature declares hot.feature's steps, hotSteps, which tools/bin/assemble
// lists in steps_gen.go.
var hotFeature = featureFile{Name: "hot.feature", Steps: hotSteps}

func hotSteps(sc *godog.ScenarioContext, w *world) {
	h := &hotState{w: w}
	sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
		*h = hotState{w: w}
		return ctx, nil
	})
	sc.Step(`^a hot repository on branch "([^"]*)"$`, func(branch string) error {
		return w.git("init", "-q", "-b", branch)
	})
	sc.Step(`^hot commits, in order:$`, func(table *godog.Table) error {
		return h.commitRows(table, h.commit)
	})
	sc.Step(`^a hot branch "([^"]*)" merged into "([^"]*)" with the commits:$`, h.mergedBranch)
	sc.Step(`^the hot repository is on a new branch "([^"]*)"$`, func(branch string) error {
		return w.git("checkout", "-q", "-b", branch)
	})
	sc.Step(`^hot commits, dated days ago:$`, h.datedCommits)
	sc.Step(`^the hot working tree changes "([^"]*)" without committing$`, func(name string) error {
		return w.write(name, "not committed\n")
	})
	sc.Step(`^hot runs in the folder "([^"]*)"$`, func(name string) error {
		w.runIn = filepath.Join(w.dir, filepath.FromSlash(name))
		return nil
	})
	sc.Step(`^its standard output is the hot report:$`, func(want *godog.DocString) error {
		if strings.TrimRight(w.stdout, "\n") != strings.TrimRight(want.Content, "\n") {
			return fmt.Errorf("standard output is not:\n%s\n%s", want.Content, w.report())
		}
		return nil
	})
	sc.Step(`^the hot report in \.metrics/hot\.json is:$`, func(want *godog.DocString) error {
		return h.snapshotIs(want.Content)
	})
	sc.Step(`^the hot report in --json and \.metrics/hot\.json is:$`, func(want *godog.DocString) error {
		if err := h.objectIs("--json", []byte(w.stdout), []string{"schema", "ok", "commit"}, want.Content); err != nil {
			return err
		}
		return h.snapshotIs(want.Content)
	})
	sc.Step(`^the hot files in --json are flagged:$`, h.flagged)
}

// commitRows runs commit over each row's "changes" cell.
func (h *hotState) commitRows(table *godog.Table, commit func(changes string) error) error {
	column := len(table.Rows[0].Cells) - 1
	for _, row := range table.Rows[1:] {
		if err := commit(row.Cells[column].Value); err != nil {
			return err
		}
	}
	return nil
}

// apply makes the changes of one commit in the working tree and stages them:
// "path" writes it, "-path" removes it and "old > new" renames it.
func (h *hotState) apply(changes string) error {
	h.commits++
	for _, change := range strings.Split(changes, ",") {
		change = strings.TrimSpace(change)
		old, renamed, isRename := strings.Cut(change, ">")
		var err error
		switch {
		case change == "":
		case isRename:
			err = h.w.git("mv", strings.TrimSpace(old), strings.TrimSpace(renamed))
		case strings.HasPrefix(change, "-"):
			err = h.w.d.Remove(filepath.Join(h.w.dir, filepath.FromSlash(change[1:])))
		default:
			err = h.w.write(change, fmt.Sprintf("%s of commit %d\n", change, h.commits))
		}
		if err != nil {
			return err
		}
	}
	return h.w.git("add", "-A")
}

// commit makes one commit of changes, an empty one of none.
func (h *hotState) commit(changes string) error {
	if err := h.apply(changes); err != nil {
		return err
	}
	return h.w.git("commit", "-q", "--allow-empty", "-m", fmt.Sprintf("commit %d", h.commits))
}

// mergedBranch commits the rows on a new branch off into, then merges it
// into into with a merge commit.
func (h *hotState) mergedBranch(branch, into string, table *godog.Table) error {
	if err := h.w.git("checkout", "-q", "-b", branch); err != nil {
		return err
	}
	if err := h.commitRows(table, h.commit); err != nil {
		return err
	}
	if err := h.w.git("checkout", "-q", into); err != nil {
		return err
	}
	return h.w.git("merge", "-q", "--no-ff", "-m", "merge "+branch, branch)
}

// datedCommits makes each row's commit with a committer date that many days
// before now, through a git alias, which alone can set it from arguments.
func (h *hotState) datedCommits(table *godog.Table) error {
	for _, row := range table.Rows[1:] {
		days, err := strconv.Atoi(row.Cells[0].Value)
		if err != nil {
			return err
		}
		if err := h.apply(row.Cells[1].Value); err != nil {
			return err
		}
		date := time.Now().AddDate(0, 0, -days).UTC().Format("2006-01-02T15:04:05+00:00")
		err = h.w.git("-c", `alias.dated=!f() { GIT_COMMITTER_DATE="$1" git commit -q -m dated; }; f`, "dated", date)
		if err != nil {
			return err
		}
	}
	return nil
}

// snapshotIs is whether .metrics/hot.json at the repository's root holds
// version 1, the commit read and, beside them, exactly want.
func (h *hotState) snapshotIs(want string) error {
	text, err := h.w.readIn(h.w.dir, ".metrics/hot.json")
	if err != nil {
		return fmt.Errorf("no .metrics/hot.json: %w\n%s", err, h.w.report())
	}
	var version struct{ Version int }
	if err := json.Unmarshal(text, &version); err != nil || version.Version != 1 {
		return fmt.Errorf(".metrics/hot.json holds no version 1: %s", text)
	}
	return h.objectIs(".metrics/hot.json", text, []string{"version", "commit"}, want)
}

// objectIs is whether the object text holds, less the keys left out, is
// want's, and its "commit" a commit's full name.
func (h *hotState) objectIs(name string, text []byte, leftOut []string, want string) error {
	var got, expected map[string]any
	if err := json.Unmarshal(text, &got); err != nil {
		return fmt.Errorf("%s holds no JSON object: %v\n%s", name, err, h.w.report())
	}
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		return err
	}
	if commit, _ := got["commit"].(string); len(commit) != 40 {
		return fmt.Errorf("%s names no commit: %q\n%s", name, commit, h.w.report())
	}
	for _, key := range leftOut {
		delete(got, key)
	}
	if !reflect.DeepEqual(got, expected) {
		actual, _ := json.Marshal(got)
		return fmt.Errorf("%s is\n%s\nnot\n%s\n%s", name, actual, want, h.w.report())
	}
	return nil
}

// flagged is whether --json's files are the table's, in its order, each
// flagged as its row says.
func (h *hotState) flagged(table *godog.Table) error {
	var object struct {
		Files []struct {
			Path                      string
			Test, Generated, Vendored bool
		}
	}
	if err := json.Unmarshal([]byte(h.w.stdout), &object); err != nil {
		return fmt.Errorf("no JSON object: %v\n%s", err, h.w.report())
	}
	var got []string
	for _, f := range object.Files {
		got = append(got, fmt.Sprintf("%s %t %t %t", f.Path, f.Test, f.Generated, f.Vendored))
	}
	var want []string
	for _, row := range table.Rows[1:] {
		var cells []string
		for _, c := range row.Cells {
			cells = append(cells, c.Value)
		}
		want = append(want, strings.Join(cells, " "))
	}
	if !reflect.DeepEqual(got, want) {
		return fmt.Errorf("the files are flagged %q, not %q\n%s", got, want, h.w.report())
	}
	return nil
}
