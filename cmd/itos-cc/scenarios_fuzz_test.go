package main

import (
	"io/fs"
	"path/filepath"
	"syscall"

	"github.com/donvargax/itos-cc/features"
	fuzzdomain "github.com/donvargax/itos-cc/internal/slices/fuzz/domain"
	fuzzporttest "github.com/donvargax/itos-cc/internal/slices/fuzz/domain/porttest"
)

// Fuzz records the fuzz targets of the Go module in dir.
func (m *memory) Fuzz(dir string, f features.Fuzz) error {
	m.fuzz[filepath.Clean(dir)] = f
	return nil
}

// fuzzToolchain is the fake go tool over the fuzz targets a scenario
// declared for the module in dir; with none declared, a module with no target.
func (m *memory) fuzzToolchain(dir string) *fuzzporttest.Toolchain {
	declared := m.fuzz[dir]
	tc := &fuzzporttest.Toolchain{Module: declared.Module}
	for _, t := range declared.Targets {
		tc.Held = append(tc.Held, fuzzporttest.Target{Dir: t.Dir, Name: t.Name, Input: t.Input, Elapsed: t.Elapsed})
	}
	return tc
}

// memoryFindings is the findings file in the memory: text appended to the
// file at a path from dir.
type memoryFindings struct {
	memory *memory
	dir    string
}

var _ fuzzdomain.Findings = memoryFindings{}

// Append adds text to the end of the file, making it when there is none; a
// directory takes none, as on disk.
func (f memoryFindings) Append(path, text string) error {
	if !filepath.IsAbs(path) {
		path = filepath.Join(f.dir, path)
	}
	if len(f.memory.under(filepath.Clean(path))) > 0 {
		return &fs.PathError{Op: "open", Path: path, Err: syscall.EISDIR}
	}
	f.memory.files[filepath.Clean(path)] += text
	return nil
}
