// Package domain is the tests slice's own domain: the language-neutral core
// of which tests a project's CI runs. Scenarios are Gherkin feature files
// and their @ID-... tags whatever the language; the @smoke tag and directive, a commit's
// trailers and the diff of a range all name those IDs. What differs
// by language, how its unit tests are named and found, sits behind
// Language, one adapter each. The domain reads no file itself: it reads the
// project through Files.
package domain

import (
	"context"
	"strings"
)

// Files is the project as the tests command reads it, the folder it runs in.
// A name is a slash-separated path from that folder.
type Files interface {
	// List is the regular files below dir, "" being the folder itself, by
	// their names from it, sorted: none when dir is not there. It leaves
	// out the folders no project's tests live in (Skipped).
	List(ctx context.Context, dir string) ([]string, error)
	// Read is the text of the file name, found false when it is not there.
	Read(ctx context.Context, name string) (text []byte, found bool, err error)
	// Write makes the file name hold text, with the folders above it, and
	// Append adds text to its end, creating it when it is not there. A name
	// may be an absolute path, as a CI's step summary is.
	Write(ctx context.Context, name string, text []byte) error
	Append(ctx context.Context, name string, text []byte) error
}

// Skipped is whether a folder named base holds no project's tests, which
// List leaves out: a hidden one, one starting with an underscore, testdata,
// vendor and node_modules.
func Skipped(base string) bool {
	return strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") ||
		base == "testdata" || base == "vendor" || base == "node_modules"
}

// Language is what differs by language: how its unit tests are found. The
// first release ships Go's.
type Language interface {
	// Name is the language as a person says it, such as "Go".
	Name() string
	// Packages are the project's unit-test packages, each with its tests,
	// read through files: applies is false, and there are none, when the
	// project is not of the language.
	Packages(ctx context.Context, files Files) (packages []Package, applies bool, err error)
	// Key is the language's key in itos-cc.yaml's tests, such as "go".
	Key() string
	// Suite is the package the language's scenarios run from, which the
	// plan's unit jobs leave out when they run scenarios.
	Suite() string
	// Test is the value of a Test trailer as a unit test, when it is one.
	Test(value string) (TestRef, bool)
	// Impact is what a changed file of the project reaches, as the language
	// reads it: the package it is in, and for a test file the tests it
	// changed. A file that is none of the language's has no package.
	Impact(change Change) Impact
	// Importers are the packages that import each package, directly, test
	// imports included, by their names as the plan names them.
	Importers(ctx context.Context) (map[string][]string, error)
	// Global is whether a change to the file at path, from the project's
	// root, can change every test, as a dependency list can.
	Global(path string) bool
	// ScenarioTemplate is the default command template for scenarios.
	ScenarioTemplate() string
	// Scenarios is template with its placeholders given: the tags that
	// select a job's scenarios, the @IDs it runs and the report file its
	// command writes.
	Scenarios(template string, tags, ids []string, report string) string
	// Unit is the command that runs the tests, one call a package.
	Unit(tests []UnitTest) string
}

// Package is a unit of the language's tests: Name as the plan names it
// (Go's, a ./ path), and the Tests it holds, sorted. Smoke are those of them
// the language marks as the smoke set (Go's: the doc comment line
// //itoscc:smoke), sorted. Others are the runnable checks of the package that
// are no Tests (Go's Examples with an output comment, and Fuzz functions): a
// package selected whole runs them, so a credit that leaves one uncovered
// leaves the package in the plan, though nothing selects them by name.
type Package struct {
	Name   string
	Tests  []string
	Smoke  []string
	Others []string
}
