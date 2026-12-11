package domain

import (
	"context"
	"errors"
)

// Hunk is a run of lines of a changed file's new text, as git diff -U0
// gives it: Count lines from Start, or, when Count is 0, lines deleted after
// line Start, which leave no changed line in the new text.
type Hunk struct{ Start, Count int }

// Change is a file the working tree changed against the base, by its slash
// path from the project's root.
type Change struct {
	Path string
	// Deleted is a file the change removed: it has no line in the new text.
	Deleted bool
	Hunks   []Hunk
}

// Diff is the port to the project's git history: what a pull request
// changed.
type Diff interface {
	// Changes are the files the working tree changed against base's merge
	// base with HEAD, by their paths from the project's folder, each with
	// the hunks of git diff -U0. An unreadable base is ErrBase, a folder in
	// no git repository ErrNoRepository.
	Changes(ctx context.Context, base string) ([]Change, error)
}

// Appender is the port to the file a Markdown summary is appended to, GitHub
// Actions' step summary.
type Appender interface {
	// Append adds text to the end of the file name, creating it when it is
	// not there.
	Append(ctx context.Context, name string, text []byte) error
}

// ErrBase is a base that names no commit git can read, or one with no
// history in common with HEAD; ErrNoRepository is a project in no git
// repository.
var (
	ErrBase         = errors.New("the base is no commit of this repository's history")
	ErrNoRepository = errors.New("the project is in no git repository")
)
