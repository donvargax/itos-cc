// Package findings is the fuzz command's Findings port on the disk: a file
// appended to, made when there is none.
package findings

import (
	"os"
	"path/filepath"
)

// File appends to files, a relative path from Dir.
type File struct{ Dir string }

// Append adds text to the end of the file at path.
func (f File) Append(path, text string) error {
	if !filepath.IsAbs(path) {
		path = filepath.Join(f.Dir, path)
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644) //nolint:gosec // the file the person named
	if err != nil {
		return err
	}
	if _, err := file.WriteString(text); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}
