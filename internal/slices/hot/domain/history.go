// Package domain is the hot slice's own domain: the changes of a history,
// which files they touch, which change together and how often two of them
// overlap. It reads nothing; the History port gives it the commits.
package domain

import (
	"context"
	"errors"
	"time"
)

// ErrNoRepository is History's failure where there is no git repository to
// read, or no git.
var ErrNoRepository = errors.New("no git repository")

// Commit is one commit of a first-parent line.
type Commit struct {
	SHA       string
	Committed time.Time
	Merge     bool
}

// Line is the first-parent line a report reads: the revision it names, the
// commit that names, "" when there is none yet, and the line's commits, the
// newest first.
type Line struct {
	Revision string
	Head     string
	Commits  []Commit
}

// History is what a report asks of a repository's commits.
type History interface {
	// Line is the first-parent line of the local branch main, or of HEAD
	// where there is no main.
	Line(ctx context.Context) (Line, error)
	// Paths gives, for each commit named, the distinct paths it changed
	// against its first parent, from the repository's root and
	// slash-separated: those a root commit adds, those deleted and both of a
	// rename included.
	Paths(ctx context.Context, shas []string) (map[string][]string, error)
}
