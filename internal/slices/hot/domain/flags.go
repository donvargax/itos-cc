package domain

import (
	"slices"
	"strings"

	"github.com/donvargax/itos-cc/internal/lang"
)

// Flags say what kind of file a path names, by the path alone, never by
// what it holds, so a file deleted since is flagged as it was.
type Flags struct {
	Test      bool `json:"test"`
	Generated bool `json:"generated"`
	Vendored  bool `json:"vendored"`
}

var (
	testDirs          = []string{"test", "tests", "__tests__", "testdata"}
	generatedDirs     = []string{"generated", ".metrics"}
	vendorDirs        = []string{"vendor", "node_modules", "third_party"}
	generatedSuffixes = []string{".pb.go", "_pb2.py", "_gen.go", ".gen.go", ".gen.ts", ".g.dart", ".freezed.dart", ".min.js", ".min.css"}
	lockFiles         = []string{"go.sum", "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "Cargo.lock", "poetry.lock", "pubspec.lock"}
)

// FlagsOf are the flags of a slash-separated path from the repository's
// root. A test is a file its language names a test, a .feature file or one
// under a test folder.
func FlagsOf(path string) Flags {
	parts := strings.Split(path, "/")
	dirs, name := parts[:len(parts)-1], parts[len(parts)-1]
	under := func(names []string) bool {
		return slices.ContainsFunc(dirs, func(dir string) bool { return slices.Contains(names, dir) })
	}
	language := lang.Detect(path)
	return Flags{
		Test: strings.HasSuffix(name, ".feature") || under(testDirs) || language != nil && language.IsTest(path),
		Generated: under(generatedDirs) || slices.Contains(lockFiles, name) ||
			slices.ContainsFunc(generatedSuffixes, func(suffix string) bool { return strings.HasSuffix(name, suffix) }),
		Vendored: under(vendorDirs),
	}
}
