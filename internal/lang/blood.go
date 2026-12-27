package lang

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"
	"unsafe"

	sitter "github.com/tree-sitter/go-tree-sitter"

	"github.com/donvargax/itos-cc/internal/lang/blood"
	"github.com/donvargax/itos-cc/internal/lang/port"
)

// Blood uses Anomaly's grammar, compiled in by internal/lang/blood, which
// says which commit and how to update it.
//
// Blood units are the fn items with a body, at the top level or in an impl,
// trait, service or layer, and in a test file its test and prop blocks,
// named by their text. A namespace line names what follows it, up to the
// next one. A dotted receiver, fn Version.new, and the type an impl is for
// join the namespace.
func init() {
	register(&Spec{
		Name:       "blood",
		Extensions: []string{".blood"},
		Separator:  ".",
		Grammar:    func(string) unsafe.Pointer { return blood.Language() },
		Namespace:  bloodFileNamespace,
		Reopen:     bloodNamespace,
		Unit: func(n *sitter.Node, src []byte) (string, bool) {
			if n.Kind() != "fn_item" || n.ChildByFieldName("body") == nil && !bloodBodyTaken(n) {
				return "", false
			}
			name := bloodName(n, src)
			return name[strings.LastIndex(name, ".")+1:], true
		},
		TestUnit: func(n *sitter.Node, src []byte) (string, bool) {
			if n.Kind() != "test_item" {
				return "", false
			}
			return strings.Trim(fieldText(n, "name", src), `"`), true
		},
		Receiver: func(n *sitter.Node, src []byte) string {
			if n.Kind() != "fn_item" {
				return ""
			}
			name := bloodName(n, src)
			return name[:max(strings.LastIndex(name, "."), 0)]
		},
		Container: bloodContainer,
		Private: func(n *sitter.Node, _ string, src []byte) bool {
			v := firstChildOfKind(n, "visibility")
			return v != nil && v.Utf8Text(src) == "priv"
		},
		Syntax: Syntax{
			Calls:       map[string]string{"call_expr": "function", "generic_call_expr": "function"},
			Members:     map[string]string{"member_expr": "property", "applied_member_expr": "property", "path": ""},
			Wrappers:    set("primary", "path", "path_segment"),
			Identifiers: set("identifier", "raw_identifier"),
			Literals: set("number", "string", "raw_string", "block_string", "bytes_string", "c_string", "char",
				"boolean", "unit"),
			Comments: set("line_comment", "doc_comment"),
		},
		Comment: "//",
		Mutations: Mutations{
			Swaps:         swaps(map[string]string{"&&": "||", "||": "&&"}),
			SwapParents:   set("binary_expr"),
			Deletions:     set("!", "-"),
			DeleteParents: set("unary_expr"),
			Literals:      cLikeLiterals,
			LiteralKinds:  set("true", "false", "number"),
			Other:         bloodSuffixed,
		},
		Decision: bloodDecision,
		IsTest:   bloodIsTest,
	})
}

// bloodBodyTaken says whether n's last clause, a requires or ensures, holds
// its body: the grammar reads requires i < xs.len() { … } as a call of
// xs.len with a block, leaving the fn with no body and no error.
func bloodBodyTaken(n *sitter.Node) bool {
	count := n.NamedChildCount()
	if count == 0 {
		return false
	}
	last := n.NamedChild(count - 1)
	if !kindIn(last, "requires_clause", "ensures_clause") {
		return false
	}
	for last.NamedChildCount() > 0 && last.Kind() != "call_block_expr" {
		last = last.NamedChild(last.NamedChildCount() - 1)
	}
	return last.Kind() == "call_block_expr"
}

// bloodName is a declaration's name, dotted: the grammar gives each of its
// parts, and the dots between them, the field name.
func bloodName(n *sitter.Node, src []byte) string {
	var parts []string
	for i := uint(0); i < n.ChildCount(); i++ {
		if c := n.Child(i); c.IsNamed() && n.FieldNameForChild(uint32(i)) == "name" { //nolint:gosec // a node has few children
			parts = append(parts, c.Utf8Text(src))
		}
	}
	return strings.Join(parts, ".")
}

// bloodNamespace is the name a namespace line gives.
func bloodNamespace(n *sitter.Node, src []byte) (string, bool) {
	if n.Kind() != "namespace_item" {
		return "", false
	}
	var parts []string
	for i := uint(0); i < n.NamedChildCount(); i++ {
		if c := n.NamedChild(i); kindIn(c, "identifier", "raw_identifier") {
			parts = append(parts, c.Utf8Text(src))
		}
	}
	return strings.Join(parts, "."), true
}

// bloodFileNamespace is the file's namespace line when it comes before any
// item, and none otherwise: Reopen names what follows a later one.
func bloodFileNamespace(_ context.Context, _ port.Surroundings, _ string, root *sitter.Node, src []byte) string {
	for i := uint(0); i < root.NamedChildCount(); i++ {
		n := root.NamedChild(i)
		if n.IsExtra() {
			continue
		}
		name, _ := bloodNamespace(n, src)
		return name
	}
	return ""
}

// bloodContainer names an impl by the type it is for, and a trait, service
// or layer by its name, each without type arguments.
func bloodContainer(n *sitter.Node, src []byte) (string, bool) {
	switch n.Kind() {
	case "impl_item":
		name, _, _ := strings.Cut(fieldText(n, "type", src), "<")
		return name, true
	case "trait_item", "service_item", "layer_item":
		return bloodName(n, src), true
	}
	return "", false
}

// bloodDecision counts each if, loop and comprehension, a comprehension's
// filter, a let's else, each match and catch arm but the catch-all, and &&,
// || and ??.
func bloodDecision(n *sitter.Node, src []byte) bool {
	switch n.Kind() {
	case "if_expr", "for_expr", "while_expr", "loop_expr", "comprehension":
		return true
	case "&&", "||", "??":
		return n.Parent() != nil && n.Parent().Kind() == "binary_expr"
	case "if":
		return n.Parent() != nil && n.Parent().Kind() == "comprehension"
	case "else":
		return n.Parent() != nil && n.Parent().Kind() == "let_statement"
	case "match_arm", "catch_arm":
		pattern := n.ChildByFieldName("pattern")
		return pattern != nil && pattern.Kind() != "spread" && pattern.Utf8Text(src) != "_"
	}
	return false
}

// bloodIsTest covers a *_test.blood or *_tests.blood file and every file
// under test/ or tests/.
func bloodIsTest(path string) bool {
	base := strings.TrimSuffix(filepath.Base(path), ".blood")
	return underDir(path, "test", "tests") || strings.HasSuffix(base, "_test") || strings.HasSuffix(base, "_tests")
}

// bloodSuffix is a 0 or 1 with a type suffix, as Blood writes them: 0u64,
// 1_i32, 0.0 is not one.
var bloodSuffix = regexp.MustCompile(`^([01])(_?(?:[iu](?:8|16|32|64|128|size)|f32|f64))$`)

// bloodSuffixed swaps a suffixed 0 and 1, keeping the suffix; a bare one is
// swapped by Literals.
func bloodSuffixed(n *sitter.Node, src []byte) (string, bool) {
	if n.Kind() != "number" {
		return "", false
	}
	m := bloodSuffix.FindStringSubmatch(n.Utf8Text(src))
	if m == nil {
		return "", false
	}
	return cLikeLiterals[m[1]] + m[2], true
}
