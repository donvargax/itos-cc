// Package git is the hot slice's History adapter: the first-parent line and
// the paths its commits changed, read with git in the folder hot runs in.
package git

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/donvargax/itos-cc/internal/project"
	"github.com/donvargax/itos-cc/internal/slices/hot/domain"
)

// History is the repository of Dir, the working directory when it is empty.
type History struct{ Dir string }

var _ domain.History = History{}

func (h History) dir() string {
	if h.Dir == "" {
		return "."
	}
	return h.Dir
}

// Line is the first-parent line of the local branch main, else of HEAD; a
// HEAD with no commit yet is a line of none.
func (h History) Line(ctx context.Context) (domain.Line, error) {
	line := domain.Line{Revision: "main"}
	head, err := project.ResolveAt(ctx, h.dir(), "refs/heads/main")
	if errors.Is(err, project.ErrBadRef) {
		line.Revision = "HEAD"
		head, err = project.ResolveAt(ctx, h.dir(), "HEAD")
		if errors.Is(err, project.ErrBadRef) {
			return line, nil
		}
	}
	var noGit *project.NoGitError
	switch {
	case errors.As(err, &noGit):
		return domain.Line{}, errors.Join(domain.ErrNoRepository, err)
	case err != nil:
		return domain.Line{}, err
	}
	line.Head = head
	out, err := h.output(ctx, "", "log", "--first-parent", "--no-show-signature", "--format=%H%x1f%ct%x1f%P", head, "--")
	if err != nil {
		return domain.Line{}, err
	}
	for _, record := range strings.Split(out, "\n") {
		fields := strings.Split(record, "\x1f")
		if len(fields) != 3 {
			continue
		}
		seconds, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return domain.Line{}, err
		}
		line.Commits = append(line.Commits, domain.Commit{SHA: fields[0], Committed: time.Unix(seconds, 0), Merge: len(strings.Fields(fields[2])) > 1})
	}
	return line, nil
}

// Paths reads every commit's diff against its first parent in one git log,
// whatever the repository configures of renames, relative paths and root
// commits.
func (h History) Paths(ctx context.Context, shas []string) (map[string][]string, error) {
	paths := map[string][]string{}
	if len(shas) == 0 {
		return paths, nil
	}
	out, err := h.output(ctx, strings.Join(shas, "\n")+"\n", "log", "--no-walk=unsorted", "--stdin", "--no-show-signature",
		"--no-renames", "--no-relative", "--root", "--diff-merges=first-parent", "--name-only", "-z", "--format=%x1e%H", "--")
	if err != nil {
		return nil, err
	}
	// Each record is the commit's name, then its paths, every one ended by a
	// NUL, a newline before the first path.
	for _, record := range strings.Split(out, "\x1e") {
		sha, rest, ok := strings.Cut(record, "\x00")
		if !ok {
			continue
		}
		for _, path := range strings.Split(strings.TrimPrefix(rest, "\n"), "\x00") {
			if path != "" {
				paths[sha] = append(paths[sha], path)
			}
		}
	}
	return paths, nil
}

// output is what git prints for args, given stdin.
func (h History) output(ctx context.Context, stdin string, args ...string) (string, error) {
	cmd := project.GitIn(ctx, h.dir(), args...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return "", context.Cause(ctx)
	}
	return string(out), err
}
