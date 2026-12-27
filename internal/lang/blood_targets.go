package lang

import (
	"fmt"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

// Blood's test runner names a definition its own way (slice-117), which
// BloodTarget finds for a unit: a function by its dotted name, after the
// namespace line it follows if any; a method of an impl by the impl, whose
// name only blood map knows (it mangles the trait and type, and drops type
// parameters), so it is matched by the impl's signature; a method of a
// trait, service or layer by that item's name.

// BloodDefinition is one definition blood map --outline names: its name, its
// kind such as "impl" or "fn", and its signature.
type BloodDefinition struct {
	Name, Kind, Signature string
}

// BloodUnit is what BloodTarget needs of a unit: the name Blood knows its
// definition by, or, when Impl is set, the impl's signature as written,
// which ImplName resolves.
type BloodUnit struct {
	Name, Impl, Namespace string
}

// BloodTarget is the definition Blood's test runner knows unit u of f by.
func BloodTarget(f *File, u Unit) BloodUnit {
	n := u.Node
	namespace := bloodNamespaceAt(f, n.StartByte())
	for p := n.Parent(); p != nil; p = p.Parent() {
		switch p.Kind() {
		case "impl_item":
			return BloodUnit{Impl: bloodHeader(string(f.Src[p.StartByte():p.EndByte()])), Namespace: namespace}
		case "trait_item", "service_item", "layer_item":
			return BloodUnit{Name: joinName(namespace, bloodName(p, f.Src)), Namespace: namespace}
		}
	}
	return BloodUnit{Name: joinName(namespace, bloodName(n, f.Src)), Namespace: namespace}
}

// ImplName is the name defs give the impl u is of, which its signature
// finds, and it fails when none does.
func (u BloodUnit) ImplName(defs []BloodDefinition) (string, error) {
	for _, d := range defs {
		if d.Kind != "impl" || u.Namespace != "" && !strings.HasPrefix(d.Name, u.Namespace+".") {
			continue
		}
		signature := strings.Join(strings.Fields(d.Signature), " ")
		if u.Impl == signature || strings.HasPrefix(u.Impl, signature+" where ") {
			return d.Name, nil
		}
	}
	return "", fmt.Errorf("blood map names no impl %q", u.Impl)
}

// bloodHeader is an impl item's text from its impl keyword to its body, its
// whitespace collapsed, as blood map writes its signature.
func bloodHeader(text string) string {
	if at := strings.Index(text, "impl"); at >= 0 {
		text = text[at:]
	}
	text, _, _ = strings.Cut(text, "{")
	return strings.Join(strings.Fields(text), " ")
}

// bloodNamespaceAt is the namespace line in effect at byte at of f: the
// last one before it, none when none is.
func bloodNamespaceAt(f *File, at uint) string {
	root := f.Root
	name := ""
	for i := uint(0); i < root.NamedChildCount(); i++ {
		n := root.NamedChild(i)
		if n.StartByte() > at {
			break
		}
		if next, ok := bloodNamespace(n, f.Src); ok {
			name = next
		}
	}
	return name
}

func joinName(namespace, name string) string {
	if namespace == "" {
		return name
	}
	return namespace + "." + name
}

// BloodTests is the text of each test and prop block of src, a Blood file
// that is not a test file, "" for none: what of it a result rests on.
func BloodTests(path string, src []byte) (string, error) {
	tree, err := ParseTree(Detect(path), path, src)
	if err != nil {
		return "", err
	}
	defer tree.Close()
	var out strings.Builder
	Walk(tree.RootNode(), func(n *sitter.Node) bool {
		if n.Kind() != "test_item" {
			return true
		}
		out.WriteString(n.Utf8Text(src))
		out.WriteByte('\n')
		return false
	})
	return out.String(), nil
}
