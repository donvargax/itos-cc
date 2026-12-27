// Package lang finds the units every tool measures: the functions and methods
// of a source file, named by namespace and function name.
package lang

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unsafe"

	sitter "github.com/tree-sitter/go-tree-sitter"

	"github.com/donvargax/itos-cc/internal/lang/port"
)

// Unit is one function or method. Namespace + Name is the join key every
// metrics snapshot uses.
type Unit struct {
	File      string `json:"file"`
	Language  string `json:"language"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Kind      string `json:"kind"` // "function" or "method"
	Private   bool   `json:"private"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`

	// BodyLine is the first line whose coverage belongs to the unit. It is
	// StartLine except where defining the unit executes its first lines.
	BodyLine int `json:"-"`

	// Node is the unit's syntax tree. It is valid until its File is closed.
	Node *sitter.Node `json:"-"`

	// Body is the sibling after Node that ends the unit, where the grammar
	// puts a function's body beside its signature, as Dart's does, and nil
	// where Node holds the whole unit. Nodes lists what lies between.
	Body *sitter.Node `json:"-"`

	// Inner indexes the inline units directly inside this one in its File's
	// Units. Their code is theirs: it adds nothing to this unit's
	// complexity, mutation sites, fingerprint, coverage, or hash.
	Inner []int `json:"-"`
}

// Spec describes one language to the generic walker.
type Spec struct {
	Name       string
	Extensions []string
	Grammar    func(path string) unsafe.Pointer

	// Namespace of the file, before any container names are appended. A
	// language that names a file by what surrounds it, such as Go's go.mod,
	// asks around, passing ctx on.
	Namespace func(ctx context.Context, around port.Surroundings, path string, root *sitter.Node, src []byte) string

	// Unit returns the unit's name when n is a function or method, and false
	// otherwise. The walker does not descend into a unit.
	Unit func(n *sitter.Node, src []byte) (string, bool)

	// TestUnit is Unit for what is a unit only in a test file, such as
	// Blood's test blocks. Nil when the language has none.
	TestUnit func(n *sitter.Node, src []byte) (string, bool)

	// Reopen returns the namespace the siblings after n are named under,
	// where one file can hold several, as Blood's namespace lines do, and
	// false otherwise. Nil where Namespace holds for the whole file.
	Reopen func(n *sitter.Node, src []byte) (string, bool)

	// Body returns the sibling after n, a node Unit named, that holds the
	// unit's body, where the grammar gives a function a signature and a body
	// as two siblings: the unit then runs from n's start to the body's end,
	// and the walker passes over the body. Nil for a language whose unit is
	// one node.
	Body func(n *sitter.Node) *sitter.Node

	// Inline returns the name of a unit that can sit anywhere, even inside
	// another unit, such as an Express route callback, and false otherwise.
	// Inline units are named under the file's namespace, and a repeated name
	// gets #2, #3, … in source order. Test files have none. Nil when the
	// language has no inline units.
	Inline func(n *sitter.Node, src []byte) (string, bool)

	// Container returns the class-like name n adds to the namespace of the
	// units inside it, and false when n is not a container.
	Container func(n *sitter.Node, src []byte) (string, bool)

	// Receiver returns the type a unit belongs to when the language declares
	// it on the unit itself (Go methods). Nil for languages that nest methods.
	Receiver func(n *sitter.Node, src []byte) string

	// Private reports whether the unit named name, declared by n, is private.
	Private func(n *sitter.Node, name string, src []byte) bool

	// Decision reports whether n adds a path through a unit: a branch, a
	// loop, a catch, a case, or a short-circuit operator.
	Decision func(n *sitter.Node, src []byte) bool

	// BodyLine returns the first line of n whose coverage reflects calls to
	// the unit, or 0 to use the unit's first line. Python needs it: importing
	// a module executes every def line, so those lines are always covered.
	BodyLine func(n *sitter.Node) int

	// IsTest reports whether path is test code rather than production code.
	IsTest func(path string) bool

	// Separator joins namespace segments ("." for most languages).
	Separator string

	// Syntax names the node kinds tools normalize across languages.
	Syntax Syntax

	// Mutations are the changes mutation testing makes to this language.
	Mutations Mutations

	// Comment starts a line comment.
	Comment string

	// Imports lists what the file imports, as written.
	Imports func(root *sitter.Node, src []byte) []Import
}

// Import is one imported module as the source names it: a relative or
// package specifier in TypeScript, a dotted module in Python (with leading
// dots when relative), an import path in Go, a qualified name in Kotlin.
type Import struct {
	Path string
	// Names are what a Python `from x import a, b` takes from Path; each may
	// be a submodule.
	Names    []string
	Wildcard bool // Kotlin's import a.b.*
	Line     int
}

// Mutations are small changes a test suite should notice. Operator tokens
// are only changed under the parent kinds listed, so `<` in a type argument
// or `-` in a type never is.
type Mutations struct {
	// Swaps maps an operator to the operator that replaces it, under any of
	// SwapParents.
	Swaps       map[string]string
	SwapParents map[string]bool
	// Deletions are unary operators removed under any of DeleteParents:
	// !x becomes x, -x becomes x.
	Deletions     map[string]bool
	DeleteParents map[string]bool
	// LeftDeletions are binary operators removed with their left operand,
	// under any of LeftDeleteParents: Dart's a ?? b becomes b.
	LeftDeletions     map[string]bool
	LeftDeleteParents map[string]bool
	// Literals maps a literal's text to its replacement, for leaves of
	// LiteralKinds: true and false, 0 and 1.
	Literals     map[string]string
	LiteralKinds map[string]bool
	// Other returns the replacement for a leaf of src whose mutant depends on
	// more than its text and parent, such as TypeScript's ?., and false for
	// every other leaf. Nil when the language has none.
	Other func(leaf *sitter.Node, src []byte) (string, bool)
}

// swaps returns the shared operator swaps plus extra.
func swaps(extra map[string]string) map[string]string {
	m := map[string]string{
		"+": "-", "-": "+", "*": "/", "/": "*",
		"<": "<=", "<=": "<", ">": ">=", ">=": ">",
		"==": "!=", "!=": "==",
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

var cLikeLiterals = map[string]string{"true": "false", "false": "true", "0": "1", "1": "0"}

// Syntax names a grammar's node kinds for the structure every language
// shares: calls, member access, names, and literal values.
type Syntax struct {
	// Calls maps a call node kind to the field holding the callee, or "" when
	// the callee is the first named child.
	Calls map[string]string
	// Members maps a member-access node kind to the field holding the member
	// name, or "" when the name is the last named child.
	Members map[string]string
	// Arguments are, in a grammar with no call node, the kinds of a call's
	// arguments, which call the link of a selector chain before them: Dart's
	// a.b(x) is the identifier a, the selector .b, and the selector (x)
	// holding an argument_part, which calls b on a. Such a call is its
	// arguments' node to Callee. Nil where Calls holds every call.
	Arguments map[string]bool
	// Links are the kinds wrapping one link of a selector chain, as Dart's
	// selector wraps .b and (x).
	Links map[string]bool
	// Wrappers are kinds that only hold one name or expression, looked
	// through to find a call's name, as Blood's primary and one-segment
	// path are. A wrapper of several is a member access (Members).
	Wrappers map[string]bool
	// Identifiers are leaf kinds that name something.
	Identifiers map[string]bool
	// Literals are kinds whose whole subtree is one literal value.
	Literals map[string]bool
	// Comments are the kinds of a comment, which a unit's hash leaves out.
	Comments map[string]bool
	// Statements are the kinds of a statement, and StatementLists the kinds
	// each child of which is a statement, where the grammar makes an
	// expression a statement by where it stands, as Kotlin's statements
	// does. Both nil where the language's coverage is spans, as Go's is:
	// StatementLine is then a node's own line.
	Statements, StatementLists map[string]bool
}

func set(kinds ...string) map[string]bool {
	m := make(map[string]bool, len(kinds))
	for _, k := range kinds {
		m[k] = true
	}
	return m
}

// IsCallee reports whether the identifier n names the function a call
// invokes: f in f(x), or m in obj.m(x), whether a call node holds them or,
// in a selector chain, arguments follow them. Single-child wrappers between
// them, such as Kotlin's navigation_suffix, are looked through, but not a
// chain's link or arguments: x in Dart's g(x)(y) is no callee.
func (s Syntax) IsCallee(n *sitter.Node) bool {
	id := n
	p := n.Parent()
	for p != nil && !s.isMember(p) && !s.isCall(p) && !s.Links[p.Kind()] && !s.Arguments[p.Kind()] &&
		p.NamedChildCount() == 1 {
		n, p = p, p.Parent()
	}
	if p == nil {
		return false
	}
	if field, ok := s.Members[p.Kind()]; ok {
		if !sameNode(s.memberName(p, field), id) {
			return false
		}
		n, p = p, p.Parent()
		for p != nil && s.Wrappers[p.Kind()] && p.NamedChildCount() == 1 {
			n, p = p, p.Parent()
		}
		if p == nil {
			return false
		}
	}
	if s.Links[p.Kind()] {
		n = p
	}
	if s.calls(n.NextNamedSibling()) {
		return true
	}
	field, ok := s.Calls[p.Kind()]
	return ok && sameNode(callee(p, field), n)
}

func (s Syntax) isMember(n *sitter.Node) bool { _, ok := s.Members[n.Kind()]; return ok }
func (s Syntax) isCall(n *sitter.Node) bool   { _, ok := s.Calls[n.Kind()]; return ok }

// calls reports whether n, the link after another in a selector chain,
// holds arguments, which call the link before it.
func (s Syntax) calls(n *sitter.Node) bool {
	if n == nil {
		return false
	}
	if s.Links[n.Kind()] && n.NamedChildCount() > 0 {
		n = n.NamedChild(0)
	}
	return s.Arguments[n.Kind()]
}

// isLink reports whether n is a link of a selector chain past its first:
// a wrapped link, a member access, or arguments.
func (s Syntax) isLink(n *sitter.Node) bool {
	return s.Links[n.Kind()] || s.isMember(n) || s.Arguments[n.Kind()]
}

// Callee splits a call into the object it is made on, if any, and the
// called name: ("http", "Get") for http.Get(u), ("", "fetch") for fetch(u).
// A call made on a call's result, a.b().c(), has the object text a.b().
func (s Syntax) Callee(n *sitter.Node, src []byte) (object, name string, ok bool) {
	if s.Arguments[n.Kind()] {
		return s.chainCallee(n, src)
	}
	field, isCall := s.Calls[n.Kind()]
	if !isCall {
		return "", "", false
	}
	fn := callee(n, field)
	// Kotlin's trailing lambda nests the call: get("/x") { } is
	// call(call(get, args), lambda).
	if fn != nil && fn.Kind() == n.Kind() && field == "" {
		fn = callee(fn, field)
	}
	for fn != nil && s.Wrappers[fn.Kind()] && fn.NamedChildCount() == 1 {
		fn = fn.NamedChild(0)
	}
	if fn == nil {
		return "", "", false
	}
	if s.Identifiers[fn.Kind()] {
		return "", fn.Utf8Text(src), true
	}
	memberField, isMember := s.Members[fn.Kind()]
	if !isMember || fn.NamedChildCount() == 0 {
		return "", "", false
	}
	member := s.memberName(fn, memberField)
	if member == nil {
		return "", "", false
	}
	if s.Wrappers[fn.Kind()] {
		// A dotted path holds its segments side by side: the object is
		// all of them but the last.
		return strings.TrimRight(string(src[fn.StartByte():member.StartByte()]), ". \n"), member.Utf8Text(src), true
	}
	return fn.NamedChild(0).Utf8Text(src), member.Utf8Text(src), true
}

// chainCallee splits the call args make in a selector chain: the link
// before them is the called name, and the chain from its start up to that
// link the object, "" for a bare name or a cascade's member.
func (s Syntax) chainCallee(args *sitter.Node, src []byte) (object, name string, ok bool) {
	link := args
	if p := args.Parent(); p != nil && s.Links[p.Kind()] {
		link = p
	}
	called := link.PrevNamedSibling()
	if called == nil {
		return "", "", false
	}
	fn := called
	if s.Links[fn.Kind()] && fn.NamedChildCount() == 1 {
		fn = fn.NamedChild(0)
	}
	if s.Identifiers[fn.Kind()] {
		return "", fn.Utf8Text(src), true
	}
	field, isMember := s.Members[fn.Kind()]
	if !isMember {
		return "", "", false
	}
	member := s.memberName(fn, field)
	if member == nil || !s.Identifiers[member.Kind()] {
		return "", "", false
	}
	start := called
	for start.PrevNamedSibling() != nil && s.isLink(start) {
		start = start.PrevNamedSibling()
	}
	return strings.TrimSpace(string(src[start.StartByte():called.StartByte()])), member.Utf8Text(src), true
}

func callee(call *sitter.Node, field string) *sitter.Node {
	if field != "" {
		return call.ChildByFieldName(field)
	}
	if call.NamedChildCount() == 0 {
		return nil
	}
	return call.NamedChild(0)
}

// memberName is the name in a member access: the field, or the last named
// child, unwrapped down to the identifier inside it. A selector chain's
// member holds its name itself and is not unwrapped: Dart's selector [i]
// holds an index, not a name.
func (s Syntax) memberName(member *sitter.Node, field string) *sitter.Node {
	var name *sitter.Node
	if field != "" {
		name = member.ChildByFieldName(field)
	} else if n := member.NamedChildCount(); n > 0 {
		name = member.NamedChild(n - 1)
	}
	for name != nil && !s.Identifiers[name.Kind()] && name.NamedChildCount() > 0 && s.Links == nil {
		name = name.NamedChild(name.NamedChildCount() - 1)
	}
	return name
}

func sameNode(a, b *sitter.Node) bool {
	return a != nil && b != nil && a.Id() == b.Id()
}

var specs = map[string]*Spec{}

func register(s *Spec) {
	for _, ext := range s.Extensions {
		specs[ext] = s
	}
}

// Detect returns the spec for path, or nil when the language is unsupported.
func Detect(path string) *Spec {
	// Declarations and minified bundles are not code anyone wrote here.
	if strings.HasSuffix(path, ".d.ts") || strings.HasSuffix(path, ".min.js") {
		return nil
	}
	return specs[filepath.Ext(path)]
}

// File is a parsed source file. Close it to free the syntax tree.
type File struct {
	Path      string
	Spec      *Spec
	Src       []byte
	Units     []Unit
	Root      *sitter.Node
	Namespace string // the file's own namespace, before any class

	tree *sitter.Tree
}

// Close frees the syntax tree. Units' nodes are invalid afterwards.
func (f *File) Close() {
	if f.tree != nil {
		f.tree.Close()
		f.tree = nil
	}
}

// Detached is a copy of f's units without their nodes, so they stay valid
// once f is closed, as a command that lists them keeps them.
func (f *File) Detached() []Unit {
	units := slices.Clone(f.Units)
	for i := range units {
		units[i].Node = nil
	}
	return units
}

// Parse parses src as spec's language. path names the file and decides its
// namespace; it does not have to exist unless the language names a file by
// a project file such as go.mod, which it asks around about. Parse reads
// nothing itself, and once ctx is done it returns the context's error.
func Parse(ctx context.Context, around port.Surroundings, spec *Spec, path string, src []byte) (*File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	tree, err := ParseTree(spec, path, src)
	if err != nil {
		return nil, err
	}
	root := tree.RootNode()
	ns := spec.Namespace(ctx, around, path, root, src)
	if err := ctx.Err(); err != nil {
		tree.Close()
		return nil, err
	}
	w := walker{spec: spec, path: path, src: src, ns: ns, inline: spec.Inline,
		names: map[string]int{}}
	if spec.IsTest(path) {
		w.inline, w.testUnit = nil, spec.TestUnit
	}
	w.walk(root, ns, false)
	return &File{Path: path, Spec: spec, Src: src, Units: w.units, Root: root, Namespace: ns, tree: tree}, nil
}

// ParseTree parses src without finding units. The caller closes the tree.
func ParseTree(spec *Spec, path string, src []byte) (*sitter.Tree, error) {
	parser := sitter.NewParser()
	defer parser.Close()
	if err := parser.SetLanguage(sitter.NewLanguage(spec.Grammar(path))); err != nil {
		return nil, fmt.Errorf("%s: %w", spec.Name, err)
	}
	tree := parser.Parse(src, nil)
	if tree == nil {
		return nil, fmt.Errorf("%s: parse failed", path)
	}
	return tree, nil
}

// UnitsOf parses src, the source the caller read for path, and returns its
// units without their nodes. It reads no source itself: path decides the
// language and the namespace, around answering what surrounds path where
// the language names a file by a project file above it, such as go.mod.
// Once ctx is done it returns the context's error.
func UnitsOf(ctx context.Context, around port.Surroundings, path string, src []byte) ([]Unit, error) {
	spec := Detect(path)
	if spec == nil {
		return nil, fmt.Errorf("unsupported language: %s", path)
	}
	f, err := Parse(ctx, around, spec, path, src)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Detached(), nil
}

type walker struct {
	spec     *Spec
	path     string
	src      []byte
	ns       string // the file's namespace, which inline units are named under
	inline   func(n *sitter.Node, src []byte) (string, bool)
	testUnit func(n *sitter.Node, src []byte) (string, bool) // nil outside test files
	names    map[string]int                                  // inline names so far, to number repeats
	units    []Unit
}

// walk finds the units at and below n. It returns the body sibling n's unit
// took, which its parent's walk passes over, or nil.
func (w *walker) walk(n *sitter.Node, ns string, inClass bool) *sitter.Node {
	if name, ok := w.inlineName(n); ok {
		w.units = append(w.units, w.unit(n, w.ns, name, false))
		w.walkInner(w.units[len(w.units)-1], len(w.units)-1)
		return nil
	}
	if name, ok := w.unitName(n); ok {
		u := w.unit(n, ns, name, inClass)
		w.units = append(w.units, u)
		w.walkInner(u, len(w.units)-1)
		return u.Body
	}
	if name, ok := w.spec.Container(n, w.src); ok {
		ns = join(ns, name, w.spec.Separator)
		inClass = true
	}
	var taken *sitter.Node
	for i := uint(0); i < n.NamedChildCount(); i++ {
		if c := n.NamedChild(i); !sameNode(c, taken) {
			taken = w.walk(c, ns, inClass)
			if w.spec.Reopen != nil {
				if name, ok := w.spec.Reopen(c, w.src); ok {
					ns = name
				}
			}
		}
	}
	return nil
}

// unitName is n's unit name, in a test file also as TestUnit names it.
func (w *walker) unitName(n *sitter.Node) (string, bool) {
	if name, ok := w.spec.Unit(n, w.src); ok {
		return name, true
	}
	if w.testUnit == nil {
		return "", false
	}
	return w.testUnit(n, w.src)
}

// walkInner finds the inline units in u, the unit at index outer, and
// records the outermost of them as outer's Inner.
func (w *walker) walkInner(u Unit, outer int) {
	if w.inline == nil {
		return
	}
	for _, n := range u.Nodes() {
		w.innerBelow(n, outer)
	}
}

// innerBelow finds the inline units below n, which is inside the unit at
// index outer.
func (w *walker) innerBelow(n *sitter.Node, outer int) {
	for i := uint(0); i < n.NamedChildCount(); i++ {
		c := n.NamedChild(i)
		if name, ok := w.inlineName(c); ok {
			w.units = append(w.units, w.unit(c, w.ns, name, false))
			w.units[outer].Inner = append(w.units[outer].Inner, len(w.units)-1)
			w.innerBelow(c, len(w.units)-1)
			continue
		}
		w.innerBelow(c, outer)
	}
}

func (w *walker) inlineName(n *sitter.Node) (string, bool) {
	if w.inline == nil {
		return "", false
	}
	name, ok := w.inline(n, w.src)
	if !ok {
		return "", false
	}
	w.names[name]++
	if k := w.names[name]; k > 1 {
		name = fmt.Sprintf("%s#%d", name, k)
	}
	return name, true
}

func (w *walker) unit(n *sitter.Node, ns, name string, inClass bool) Unit {
	if w.spec.Receiver != nil {
		if recv := w.spec.Receiver(n, w.src); recv != "" {
			ns = join(ns, recv, w.spec.Separator)
			inClass = true
		}
	}
	kind := "function"
	if inClass {
		kind = "method"
	}
	start := int(n.StartPosition().Row) + 1
	body := start
	if w.spec.BodyLine != nil {
		if line := w.spec.BodyLine(n); line > 0 {
			body = line
		}
	}
	last := n
	var sibling *sitter.Node
	if w.spec.Body != nil {
		if sibling = w.spec.Body(n); sibling != nil {
			last = sibling
		}
	}
	return Unit{
		BodyLine:  body,
		File:      w.path,
		Language:  w.spec.Name,
		Namespace: ns,
		Name:      name,
		Kind:      kind,
		Private:   w.spec.Private(n, name, w.src),
		StartLine: start,
		EndLine:   int(last.EndPosition().Row) + 1,
		Node:      n,
		Body:      sibling,
	}
}

// Nodes are the syntax trees u spans, in source order: its Node alone, or,
// where its body is a sibling, Node, the siblings between, such as a
// comment, and Body.
func (u Unit) Nodes() []*sitter.Node {
	out := []*sitter.Node{u.Node}
	if u.Body == nil {
		return out
	}
	for n := u.Node.NextSibling(); n != nil; n = n.NextSibling() {
		out = append(out, n)
		if sameNode(n, u.Body) {
			break
		}
	}
	return out
}

// Span is the byte range of u's source, its end excluded: from its Node's
// start to the end of its Body, or of its Node where it has none.
func (u Unit) Span() (start, end uint) {
	end = u.Node.EndByte()
	if u.Body != nil {
		end = u.Body.EndByte()
	}
	return u.Node.StartByte(), end
}

// Complexity is the cyclomatic complexity of u: one plus each decision inside
// it, including decisions in callbacks and closures it contains, but not in
// its inline units.
func (f *File) Complexity(u Unit) int {
	cc := 1
	f.WalkOwn(u, func(n *sitter.Node) bool {
		if n != u.Node && f.Spec.Decision(n, f.Src) {
			cc++
		}
		return true
	})
	return cc
}

// WalkOwn walks u's own code like Walk, each of its Nodes in turn, skipping
// its inline units.
func (f *File) WalkOwn(u Unit, visit func(*sitter.Node) bool) {
	inner := f.InnerNodes(u)
	for _, root := range u.Nodes() {
		Walk(root, func(n *sitter.Node) bool {
			for _, c := range inner {
				if sameNode(n, c) {
					return false
				}
			}
			return visit(n)
		})
	}
}

// StatementLine is the line the innermost statement holding n starts on,
// n itself included (Syntax.Statements), or n's own line where no
// statement holds it. A line coverage report, coverage.py's or Vitest's,
// marks a statement split over several lines on that line alone.
func (f *File) StatementLine(n *sitter.Node) int {
	s := f.Spec.Syntax
	for at := n; at != nil; at = at.Parent() {
		parent := at.Parent()
		if s.Statements[at.Kind()] || parent != nil && s.StatementLists[parent.Kind()] {
			return line(at)
		}
	}
	return line(n)
}

// InnerNodes are the syntax trees of u's inline units, in source order.
func (f *File) InnerNodes(u Unit) []*sitter.Node {
	out := make([]*sitter.Node, len(u.Inner))
	for i, j := range u.Inner {
		out[i] = f.Units[j].Node
	}
	return out
}

// Walk visits n and its descendants depth-first, in source order. Returning
// false from visit skips that node's children.
func Walk(n *sitter.Node, visit func(*sitter.Node) bool) {
	if !visit(n) {
		return
	}
	for i := uint(0); i < n.ChildCount(); i++ {
		Walk(n.Child(i), visit)
	}
}

// join adds name to the namespace ns. An unnamed container, such as Dart's
// unnamed extension, adds nothing.
func join(ns, name, sep string) string {
	if ns == "" {
		return name
	}
	if name == "" {
		return ns
	}
	return ns + sep + name
}

// Imports lists what the file imports.
func (f *File) Imports() []Import {
	if f.Spec.Imports == nil {
		return nil
	}
	return f.Spec.Imports(f.Root, f.Src)
}

func line(n *sitter.Node) int { return int(n.StartPosition().Row) + 1 }

func unquote(s string) string { return strings.Trim(s, "\"'`") }

// fieldText returns the text of n's field, or "" when the field is absent.
func fieldText(n *sitter.Node, field string, src []byte) string {
	if c := n.ChildByFieldName(field); c != nil {
		return c.Utf8Text(src)
	}
	return ""
}

// operatorIn reports whether n's operator field is one of ops.
func operatorIn(n *sitter.Node, src []byte, ops ...string) bool {
	op := fieldText(n, "operator", src)
	for _, o := range ops {
		if op == o {
			return true
		}
	}
	return false
}

// firstStatementLine is the line of the first statement in body, skipping
// comments, or the line body starts on when it holds no statement or is an
// expression.
func firstStatementLine(body *sitter.Node) int {
	for i := uint(0); i < body.NamedChildCount(); i++ {
		if c := body.NamedChild(i); c.Kind() != "comment" {
			return int(c.StartPosition().Row) + 1
		}
	}
	return int(body.StartPosition().Row) + 1
}

// kindIn reports whether n's kind is one of kinds.
func kindIn(n *sitter.Node, kinds ...string) bool {
	k := n.Kind()
	for _, want := range kinds {
		if k == want {
			return true
		}
	}
	return false
}

// modulePath names a module by its path from the nearest directory holding
// one of markers, without a leading src/ or lib/: src/demo/board.ts under
// package.json is demo.board. Without a marker the working directory stands
// in for that directory, so the name never depends on where the checkout
// lives; a file above the working directory drops the ../ of its path, and
// one the working directory has no path to, or that around cannot tell, is
// named by its file name.
func modulePath(ctx context.Context, around port.Surroundings, path string, markers ...string) string {
	rel := path
	if root := Nearest(ctx, around, path, markers...); root != "" {
		if abs, ok := around.Abs(ctx, path); ok {
			if r, err := filepath.Rel(root, abs); err == nil {
				rel = r
			}
		}
	} else if abs, ok := around.Abs(ctx, path); ok {
		rel = filepath.Base(path)
		if wd, ok := around.WorkingDir(ctx); ok {
			if r, err := filepath.Rel(wd, abs); err == nil {
				rel = r
			}
		}
	}
	p := filepath.ToSlash(strings.TrimSuffix(rel, filepath.Ext(rel)))
	for strings.HasPrefix(p, "../") {
		p = strings.TrimPrefix(p, "../")
	}
	p = strings.TrimPrefix(p, "./")
	for _, dir := range []string{"src/", "lib/"} {
		p = strings.TrimPrefix(p, dir)
	}
	return strings.ReplaceAll(p, "/", ".")
}

// Nearest returns the nearest directory at or above path's directory that
// contains one of markers, as around answers, or "" when none does: the
// root a module is named from. Each directory is asked about its markers in
// order, from path's own up to the top.
func Nearest(ctx context.Context, around port.Surroundings, path string, markers ...string) string {
	dir, ok := around.Abs(ctx, filepath.Dir(path))
	if !ok {
		return ""
	}
	for {
		for _, m := range markers {
			if around.Exists(ctx, filepath.Join(dir, m)) {
				return dir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// underDir reports whether any directory in path is one of dirs.
func underDir(path string, dirs ...string) bool {
	parts := strings.Split(filepath.ToSlash(filepath.Dir(path)), "/")
	for _, p := range parts {
		for _, d := range dirs {
			if p == d {
				return true
			}
		}
	}
	return false
}
