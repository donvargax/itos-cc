package gostrategy

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain/porttest"
)

func TestRealCoverageContract(t *testing.T) {
	porttest.CoverageContract(t, func(t *testing.T) domain.Coverage {
		dir := t.TempDir()
		for name, text := range porttest.CoverageModule {
			path := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return Measurer{Dir: dir, Shell: func(command string) (string, []string) {
			if runtime.GOOS == "windows" {
				return "cmd", []string{"/C", command}
			}
			return "sh", []string{"-c", command}
		}}
	})
}
