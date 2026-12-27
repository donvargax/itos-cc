// Package blood is the Go binding of Anomaly's tree-sitter grammar for Blood,
// which ships none. src/ is copied byte for byte from
// https://github.com/anomalyco/tree-sitter-blood at
// 53868306130cb4039580b2d12bf9d57684f93ab8, and LICENSE is its MIT notice; the
// fixtures and rules reflect Blood v0.0.24
// (41b020de0f8213cccfbd1d538d937ca0eb4b9c1a). To update: copy parser.c,
// scanner.c, src/tree_sitter/*.h and LICENSE from the new commit, change the
// commit here and in tools/bin/notices' list, check the parser's
// LANGUAGE_VERSION is one go-tree-sitter reads, and run the @ID-BLOOD
// scenarios and `go run ./tools/bin/notices`. The language changes daily, so
// recheck internal/lang/blood.go's node kinds against grammar.js.
package blood

// #cgo CFLAGS: -std=c11 -fPIC -I${SRCDIR}/src
// #include "src/parser.c"
// #include "src/scanner.c"
import "C"

import "unsafe"

// Language is the grammar's TSLanguage.
func Language() unsafe.Pointer { return unsafe.Pointer(C.tree_sitter_blood()) }
