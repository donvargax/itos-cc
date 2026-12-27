package lang

import (
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// BloodUse is a dotted name a Blood item refers to, as written, and the
// namespace the item is in.
type BloodUse struct {
	Namespace string
	Path      []string
}

// BloodDeclarations are the qualified names a Blood file declares that
// other files can use: each fn, a Type.fn among them unless it is priv,
// which is for its own file, and each struct, enum, const, type, trait,
// service, layer and bundle.
func BloodDeclarations(f *File) []string {
	var out []string
	bloodItems(f, func(ns string, n *sitter.Node) {
		if !kindIn(n, "fn_item", "struct_item", "enum_item", "const_item", "type_item", "trait_item",
			"service_item", "layer_item", "bundle_item") {
			return
		}
		name := bloodName(n, f.Src)
		if n.Kind() == "fn_item" && f.Spec.Private(n, name, f.Src) && f.Spec.Receiver(n, f.Src) != "" {
			return
		}
		out = append(out, join(ns, name, f.Spec.Separator))
	})
	return out
}

// BloodUses are the names a Blood file's items refer to: each path, type and
// chain of members, but for one starting with a name the item binds itself,
// a parameter, a let, a loop or a pattern.
func BloodUses(f *File) []BloodUse {
	var out []BloodUse
	bloodItems(f, func(ns string, item *sitter.Node) {
		bound := bloodBound(item, f.Src)
		use := func(path []string) {
			if len(path) > 0 && !bound[path[0]] && path[0] != "self" {
				out = append(out, BloodUse{Namespace: ns, Path: path})
			}
		}
		Walk(item, func(n *sitter.Node) bool {
			switch n.Kind() {
			case "path", "member_expr", "applied_member_expr":
				if path := bloodChain(n, f.Src); path != nil {
					use(path)
					return false
				}
			case "type_path":
				use(bloodSegments(n, f.Src))
			}
			return true
		})
	})
	return out
}

// bloodItems calls visit with each item of f and the namespace it is in.
func bloodItems(f *File, visit func(ns string, item *sitter.Node)) {
	ns := f.Namespace
	for i := uint(0); i < f.Root.NamedChildCount(); i++ {
		n := f.Root.NamedChild(i)
		if name, ok := bloodNamespace(n, f.Src); ok {
			ns = name
			continue
		}
		visit(ns, n)
	}
}

// bloodChain is the dotted name of a path or of members of one, a.b.c, and
// nil when the chain starts at something else, such as a call's result.
func bloodChain(n *sitter.Node, src []byte) []string {
	switch n.Kind() {
	case "primary":
		if n.NamedChildCount() == 1 {
			return bloodChain(n.NamedChild(0), src)
		}
	case "path":
		var out []string
		for i := uint(0); i < n.NamedChildCount(); i++ {
			out = append(out, n.NamedChild(i).Utf8Text(src))
		}
		return out
	case "member_expr", "applied_member_expr":
		object, property := n.ChildByFieldName("object"), n.ChildByFieldName("property")
		if object == nil || property == nil {
			return nil
		}
		if out := bloodChain(object, src); out != nil {
			return append(out, property.Utf8Text(src))
		}
	}
	return nil
}

// bloodSegments are a type path's names, without their type arguments.
func bloodSegments(n *sitter.Node, src []byte) []string {
	var out []string
	for i := uint(0); i < n.NamedChildCount(); i++ {
		if s := n.NamedChild(i); s.Kind() == "type_segment" && s.NamedChildCount() > 0 {
			out = append(out, s.NamedChild(0).Utf8Text(src))
		}
	}
	return out
}

// bloodBound are the names item binds: its parameters and type parameters,
// and every bare name in a let's, loop's or arm's pattern.
func bloodBound(item *sitter.Node, src []byte) map[string]bool {
	bound := map[string]bool{}
	pattern := func(p *sitter.Node) {
		if p == nil {
			return
		}
		Walk(p, func(n *sitter.Node) bool {
			if n.Kind() == "path" && n.NamedChildCount() == 1 {
				bound[n.Utf8Text(src)] = true
			}
			return true
		})
	}
	Walk(item, func(n *sitter.Node) bool {
		switch n.Kind() {
		case "parameter", "closure_parameter", "type_parameter", "loop_state":
			if name := n.ChildByFieldName("name"); name != nil {
				bound[name.Utf8Text(src)] = true
			}
		case "block_params":
			for i := uint(0); i < n.ChildCount(); i++ {
				if c := n.Child(i); c.IsNamed() && n.FieldNameForChild(uint32(i)) == "name" { //nolint:gosec // a node has few children
					bound[c.Utf8Text(src)] = true
				}
			}
		case "let_statement", "match_arm", "catch_arm", "for_expr", "comprehension":
			pattern(n.ChildByFieldName("pattern"))
		}
		return true
	})
	return bound
}
