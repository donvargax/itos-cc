package port

import (
	"context"
)

// StaticReach asks a project's test runner which tests reach a definition of
// its code, without running them (slice-117). Blood alone has one today:
// reach by definition is its runner's own, not a measured line coverage. dir
// is the package the runner runs in, and file a source of it, by its slash
// path from dir.
type StaticReach interface {
	// Definitions are the definitions the runner names in file.
	Definitions(ctx context.Context, dir, file string) ([]Definition, error)
	// Reaching are the tests that reach the definition target, by the name
	// the runner knows it by: none, and no error, when no test does. A
	// target it does not know, a package it cannot check, and a missing
	// runner are each a ReachFailed.
	Reaching(ctx context.Context, dir, target string) ([]string, error)
}

// Definition is one definition as a test runner names it: the name it is
// targeted by, its kind and its header.
type Definition struct{ Name, Kind, Signature string }

// ReachFailed is a question the runner could not answer: the command that
// asked it and why it failed.
type ReachFailed struct {
	Command, Reason string
	// Missing says the runner is not installed.
	Missing bool
	// Cleanup is set when the command's owned process group did not end.
	Cleanup *CleanupFailed
}

func (f ReachFailed) Error() string { return f.Command + ": " + f.Reason }
