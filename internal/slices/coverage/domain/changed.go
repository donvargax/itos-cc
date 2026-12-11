package domain

import (
	"context"
	"errors"
	"io"
)

// AnnotationCap is the most workflow annotations GitHub shows for one step,
// which coverage changed stays under: the ten ranges first in Worst's order
// are annotated, and the step summary lists every one.
const AnnotationCap = 10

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

// Line is one line of a file: File is its path as the Change names it.
type Line struct {
	File string
	Line int
}

// Range is consecutive lines of one file that are changed and that no test
// covers: Start to End, both included, and Lines is how many that is.
type Range struct {
	File  string `json:"file"`
	Start int    `json:"start"`
	End   int    `json:"end"`
	Lines int    `json:"lines"`
}

// ChangedLines are the lines of c's new text its hunks add or change,
// ascending and each once: a hunk of Count lines from Start is Start to
// Start+Count-1; a hunk with Count 0 only deleted lines and gives none; a
// Deleted file has none, whatever its hunks say; hunks may come in any
// order and overlap.
func (c Change) ChangedLines() []int {
	return nil
}

// UncoveredLines are the changed lines of changes that m measured and no
// test ran, sorted by file path (as strings compare) and then by line, each
// once. A line is changed when its Change says so (ChangedLines, none for a
// Deleted file); it is measured, and uncovered, when m.Report.LineCovered
// of the file's absolute path, m.Root joined to the Change's slash Path,
// says measured and not covered. A line the report does not measure, a
// blank line, a comment or a line of a file it has no figures for (a
// feature file, a Markdown file), is never one of them, and a covered line
// is not. Line.File is the Change's Path, as given.
func UncoveredLines(m Measured, changes []Change) []Line {
	return nil
}

// Ranges are lines merged into Ranges: each run of consecutive line
// numbers of one file, however lines is ordered and however often a line
// repeats, is one Range whose Lines is End-Start+1. Lines of different files
// never merge, and a gap of one line or more splits a run. The result is
// sorted by File (as strings compare) and then Start; nil for no line.
func Ranges(lines []Line) []Range {
	return nil
}

// Worst is ranges worst first, as a new slice that leaves ranges as it was:
// the range with the most Lines first; of equal size, by File (as strings
// compare) and then Start, so the order is the same on every run.
func Worst(ranges []Range) []Range {
	return nil
}

// Fit is the first limit of ranges, and how many of them it leaves out: with
// 12 ranges and a limit of 10 it is the first 10 and 2; with a limit of the
// length or more it is all of ranges and 0; a limit of 0, or a negative one,
// shows none and leaves them all out.
func Fit(ranges []Range, limit int) (shown []Range, left int) {
	return nil, 0
}

// Changed is the ranges of changed lines that no test covers, worst first
// (Worst of Ranges of UncoveredLines), every one of them, none capped. It
// asks d for the changes against base first and, when that fails, returns
// its error as it is and measures nothing: a bad base costs no test run. It
// then has m measure the project with the Request of s (its ScenarioCommand
// and Binaries), log being where m writes why a failed run failed, and
// returns a failed measurement's error as it is, with no ranges. Nothing
// uncovered is an empty result and a nil error; a change set with no
// measured line is not a failure.
func Changed(ctx context.Context, m Measurer, d Diff, s Settings, base string, log io.Writer) ([]Range, error) {
	return nil, nil
}
