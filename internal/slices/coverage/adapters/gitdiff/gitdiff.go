// Package gitdiff is the coverage changed command's Diff: what the working
// tree changed against a base, read with git in the project's folder. Its
// hunk reading follows internal/slices/tests/adapters/git, which a slice may
// not import.
package gitdiff

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/donvargax/itos-cc/internal/project"
	"github.com/donvargax/itos-cc/internal/slices/coverage/domain"
)

// Diff is the repository of Dir, the working directory when it is empty.
type Diff struct{ Dir string }

var _ domain.Diff = Diff{}

var hunkHeader = regexp.MustCompile(`^@@ -\S+ \+(\d+)(?:,(\d+))? @@`)

// Changes are the files the working tree changed against the merge base of
// base and HEAD, from git diff -U0 of that merge base against the working
// tree, so a line number is the one the measured file has. Paths are from
// Dir. A base git cannot read, or that shares no history with HEAD, is
// domain.ErrBase; a Dir in no repository is domain.ErrNoRepository.
func (d Diff) Changes(ctx context.Context, base string) ([]domain.Change, error) {
	dir := d.Dir
	if dir == "" {
		dir = "."
	}
	baseSHA, err := project.ResolveAt(ctx, dir, base)
	var noGit *project.NoGitError
	switch {
	case errors.As(err, &noGit):
		return nil, errors.Join(domain.ErrNoRepository, err)
	case errors.Is(err, project.ErrBadRef):
		return nil, domain.ErrBase
	case err != nil:
		return nil, err
	}
	out, err := project.GitIn(ctx, dir, "merge-base", baseSHA, "HEAD").Output()
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	if err != nil {
		return nil, domain.ErrBase
	}
	mergeBase := strings.TrimSpace(string(out))
	out, err = project.GitIn(ctx, dir, "-c", "core.quotepath=off", "diff", "-U0", "--no-color", "--no-ext-diff", "--no-renames", "--relative", mergeBase).Output()
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	if err != nil {
		return nil, err
	}
	return parse(string(out)), nil
}

// parse reads the text of git diff -U0 --no-renames into changes.
func parse(text string) []domain.Change {
	var changes []domain.Change
	for _, line := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			// With no renames both paths are one, so the line is
			// "a/<path> b/<path>".
			both := strings.TrimPrefix(line, "diff --git ")
			changes = append(changes, domain.Change{Path: strings.TrimPrefix(both[:(len(both)-1)/2], "a/")})
		case len(changes) == 0:
		case strings.HasPrefix(line, "deleted file mode"):
			changes[len(changes)-1].Deleted = true
		default:
			if m := hunkHeader.FindStringSubmatch(line); m != nil {
				start, _ := strconv.Atoi(m[1])
				count := 1
				if m[2] != "" {
					count, _ = strconv.Atoi(m[2])
				}
				last := &changes[len(changes)-1]
				last.Hunks = append(last.Hunks, domain.Hunk{Start: start, Count: count})
			}
		}
	}
	return changes
}
