package features

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/cucumber/godog"
)

// Blood mutation (slice-117). The in-process driver's fake test runner
// answers what BloodRunner declares, and each selection's command is declared
// with its own execution trace, so a scenario sees which tests a baseline and
// each mutant ran: one line of the trace for each run, a command not declared
// failing the run.

// BloodRunner is what a project's Blood test runner answers.
type BloodRunner struct {
	// Reaching are the tests it says reach each definition it knows, by the
	// name it knows it by, none for one no test reaches. A name absent is one
	// it does not know.
	Reaching map[string][]string
	// Definitions are what blood map --outline names in the project's files,
	// by their files' slash paths.
	Definitions []BloodDefinition
	// Missing says no runner is installed.
	Missing bool
}

// BloodDefinition is one definition blood map --outline names.
type BloodDefinition struct{ File, Name, Kind, Signature string }

// The cart: a function with a receiver, one with a string that holds no
// site, and one reached only through another, each with its own reaching
// test, and a test that reaches none.
const bloodCart = `namespace shop.cart

/// A cart, a < b in its doc.
pub struct Cart { items: u64, tags: Vec<u64> }

// a + b in a comment
pub fn Cart.is_empty(c: Cart) -> bool {
    let tags: Vec<u64> = c.tags;
    c.items == 0u64
}

pub fn label() -> str {
    "a+b"
}

pub fn total(a: u64, b: u64) -> u64 {
    a + b
}
`

const bloodCartTests = `namespace shop.cart.tests

test "an empty cart is empty" { assert shop.cart.Cart.is_empty(shop.cart.Cart { items: 0u64 }) }
test "sums" { assert sum_of(1u64, 2u64) == 3u64 }
test "labels" { assert shop.cart.label() == "a+b" }

priv fn sum_of(a: u64, b: u64) -> u64 { shop.cart.total(a, b) }
`

const (
	bloodEmpty  = "shop.cart.tests.an empty cart is empty"
	bloodSums   = "shop.cart.tests.sums"
	bloodLabels = "shop.cart.tests.labels"
)

// bloodSelection is the command that runs tests.
func bloodSelection(tests ...string) string {
	args := "blood test --json --exact"
	for _, test := range tests {
		args += " -k " + test
	}
	return args
}

type bloodState struct {
	m      *mutateState
	runner BloodRunner
	// traces are each declared selection's trace, by the definition it runs
	// for; ran the definitions whose mutants a Given expects to run, with how
	// many each has.
	traces map[string]string
	ran    map[string]int
	file   string
}

func bloodMutationSteps(sc *godog.ScenarioContext, m *mutateState) {
	b := &bloodState{m: m}
	sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
		*b = bloodState{m: m}
		return ctx, nil
	})
	sc.Step(`^a Blood cart whose test runner says which tests reach each definition$`, b.cart)
	sc.Step(`^cart\.blood also has a definition no test reaches$`, b.unused)
	sc.Step(`^itos-cc\.yaml holds "([^"]*)"$`, func(text string) error {
		if text == "" {
			return nil
		}
		return m.w.write("itos-cc.yaml", text+"\n")
	})
	sc.Step(`^the Blood test runner does not know the definitions$`, func() error {
		b.runner.Reaching = map[string][]string{}
		return b.declareRunner()
	})
	sc.Step(`^the Blood test runner is not installed$`, func() error {
		b.runner.Missing = true
		return b.declareRunner()
	})
	sc.Step(`^the tests that reach total fail without any mutant$`, func() error {
		return b.selection("shop.cart.total", Tests{Baseline: "assertion failed\n"}, bloodSums)
	})
	sc.Step(`^the cart's "([^"]*)" kills every mutant$`, func(command string) error {
		return m.w.d.Tests(m.w.dir, Tests{Language: "blood", Command: command})
	})
	sc.Step(`^(cart_tests\.blood|extra\.blood) holds a Blood test$`, b.holdsTest)
	sc.Step(`^"itos-cc mutation run cart\.blood" has recorded its results$`, b.record)
	sc.Step(`^that Blood test changes$`, b.changeTest)
	sc.Step(`^"itos-cc mutation check --json cart\.blood" reports its results stale$`, b.stale)
	sc.Step(`^a Blood package with an impl method and a trait's default method, whose runner names both as Blood does$`, b.shapes)
	sc.Step(`^the cart is committed$`, b.commit)
	sc.Step(`^the Blood mutants of cart\.blood are:$`, b.mutantsAre)
	sc.Step(`^each Blood definition's baseline and mutants ran only the tests that reach it$`, b.ranOnlyReaching)
	sc.Step(`^the Blood mutant of unused is "([^"]*)" and no test ran for it$`, b.unusedIs)
	sc.Step(`^every Blood mutant of cart\.blood is "([^"]*)"$`, b.everyMutantIs)
	sc.Step(`^the run fails with "([^"]*)", whose message says "([^"]*)", and no test ran$`, func(rule, says string) error {
		if err := b.problemSays(rule, says); err != nil {
			return err
		}
		return b.noneRan("shop.cart.Cart.is_empty", "shop.cart.total")
	})
	sc.Step(`^the run fails with "([^"]*)", whose message says "([^"]*)", and no mutant of total ran$`, func(rule, says string) error {
		if err := b.problemSays(rule, says); err != nil {
			return err
		}
		return b.ranUnmutated("shop.cart.total")
	})
	sc.Step(`^the named Blood sites are "([^"]*)" and "([^"]*)"$`, b.namedAre)
	sc.Step(`^the sample agrees with all (\d+) recorded results$`, b.sampleAgrees)
}

func (b *bloodState) declareRunner() error { return b.m.w.d.Blood(b.m.w.dir, b.runner) }

// selection declares the command that runs tests, for definition, with a
// trace of its runs in a folder of its own.
func (b *bloodState) selection(definition string, t Tests, tests ...string) error {
	folder, err := b.m.w.d.Folder()
	if err != nil {
		return err
	}
	b.m.w.folders = append(b.m.w.folders, folder)
	trace := filepath.Join(folder, "trace.jsonl")
	t.Language, t.Command = "blood", bloodSelection(tests...)
	t.Trace = &TestTrace{File: trace, Source: b.file}
	b.traces[definition] = trace
	return b.m.w.d.Tests(b.m.w.dir, t)
}

// cart writes the cart and declares what reaches each of its definitions: the
// mutant of is_empty's 0u64 survives its test, and every other is killed.
func (b *bloodState) cart() error {
	b.file, b.traces = "cart.blood", map[string]string{}
	b.ran = map[string]int{"shop.cart.Cart.is_empty": 2, "shop.cart.total": 1}
	if err := b.m.writeAll(map[string]string{
		"package.blood":    "Package {\n    name: \"shop\"\n    src: \".\"\n    caps: []\n}\n",
		"cart.blood":       bloodCart,
		"cart_tests.blood": bloodCartTests,
	}); err != nil {
		return err
	}
	b.m.w.imports(map[string][]string{"cart_tests.blood": {"cart.blood"}})
	b.runner = BloodRunner{Reaching: map[string][]string{
		"shop.cart.Cart.is_empty": {bloodEmpty},
		"shop.cart.total":         {bloodSums},
		"shop.cart.label":         {bloodLabels},
	}}
	if err := b.declareRunner(); err != nil {
		return err
	}
	if err := b.selection("shop.cart.Cart.is_empty", Tests{Surviving: []Site{{File: "cart.blood", Line: 9, Original: "0u64", Replacement: "1u64"}}}, bloodEmpty); err != nil {
		return err
	}
	return b.selection("shop.cart.total", Tests{}, bloodSums)
}

func (b *bloodState) unused() error {
	b.runner.Reaching["shop.cart.unused"] = nil
	if err := b.m.w.write("cart.blood", bloodCart+"\npub fn unused() -> u64 {\n    1u64\n}\n"); err != nil {
		return err
	}
	return b.declareRunner()
}

func (b *bloodState) holdsTest(file string) error {
	b.file = file
	if file == "extra.blood" {
		return b.m.w.write(file, "namespace shop.extra\n\npub fn one() -> u64 { 1u64 }\n\ntest \"extra\" { assert one() == 1u64 }\n")
	}
	return nil
}

func (b *bloodState) record() error {
	return b.runAndExit("mutation run --json --workers 1 cart.blood", 0)
}

func (b *bloodState) runAndExit(args string, code int) error {
	if err := b.m.w.runWith(b.m.w.env(), args); err != nil {
		return err
	}
	if b.m.w.exit != code {
		return fmt.Errorf("itos-cc %s exited %d, not %d\n%s", args, b.m.w.exit, code, b.m.w.report())
	}
	return nil
}

func (b *bloodState) changeTest() error {
	text, err := b.m.w.readIn(b.m.w.dir, b.file)
	if err != nil {
		return err
	}
	changed := strings.Replace(string(text), `"extra"`, `"extra again"`, 1)
	changed = strings.Replace(changed, `"labels"`, `"labels again"`, 1)
	if changed == string(text) {
		return fmt.Errorf("no test of %s to change", b.file)
	}
	return b.m.w.write(b.file, changed)
}

func (b *bloodState) stale() error {
	if err := b.m.w.runWith(b.m.w.env(), "mutation check --json cart.blood"); err != nil {
		return err
	}
	b.file = "cart.blood"
	functions, err := b.listOf("functions")
	if err != nil {
		return err
	}
	for _, f := range functions {
		if f["state"] == "stale" {
			return nil
		}
	}
	return fmt.Errorf("no result is stale\n%s", b.m.w.report())
}

// shapes writes a package with an impl and a trait's default method, whose
// runner knows the impl by the name blood map gives it, and the default
// method by its trait alone.
func (b *bloodState) shapes() error {
	b.file, b.traces = "shapes.blood", map[string]string{}
	b.ran = map[string]int{"shop.Eq_for_Box": 1, "shop.Size": 1}
	if err := b.m.writeAll(map[string]string{
		"package.blood": "Package {\n    name: \"shop\"\n    src: \".\"\n    caps: []\n}\n",
		"shapes.blood": `namespace shop

pub struct Box<T> { v: u64 }

pub trait Size {
    fn empty(s: Self) -> bool { 1u64 == size(s) }
    fn size(s: Self) -> u64;
}

impl<T> std.Eq for Box<T> {
    fn eq(a: Self, b: Self) -> bool { a.v == b.v }
}
`,
	}); err != nil {
		return err
	}
	b.m.w.imports(map[string][]string{})
	b.runner = BloodRunner{
		Reaching:    map[string][]string{"shop.Eq_for_Box": {"shop.tests.eq"}, "shop.Size": {"shop.tests.size"}},
		Definitions: []BloodDefinition{{File: "shapes.blood", Name: "shop.Eq_for_Box", Kind: "impl", Signature: "impl<T> std.Eq for Box<T>"}},
	}
	if err := b.declareRunner(); err != nil {
		return err
	}
	b.ran = map[string]int{"shop.Eq_for_Box": 1, "shop.Size": 2}
	if err := b.selection("shop.Eq_for_Box", Tests{}, "shop.tests.eq"); err != nil {
		return err
	}
	return b.selection("shop.Size", Tests{}, "shop.tests.size")
}

func (b *bloodState) commit() error {
	for _, args := range [][]string{{"init", "-q"}, {"add", "package.blood", "cart.blood", "cart_tests.blood"}, {"commit", "-qm", "the cart"}} {
		if err := b.m.w.git(args...); err != nil {
			return err
		}
	}
	return nil
}

// listOf is the list under key of the last run's --json file of b's file.
func (b *bloodState) listOf(key string) ([]map[string]any, error) {
	object, err := b.m.w.json()
	if err != nil {
		return nil, err
	}
	for _, f := range objectList(object, "files") {
		if filepath.ToSlash(fmt.Sprint(f["file"])) == b.file {
			return objectList(f, key), nil
		}
	}
	return nil, fmt.Errorf("the run judged no %s\n%s", b.file, b.m.w.report())
}

func (b *bloodState) mutantsAre(table *godog.Table) error {
	mutants, err := b.listOf("mutants")
	if err != nil {
		return err
	}
	var want, got []string
	for _, row := range table.Rows[1:] {
		want = append(want, row.Cells[0].Value+" "+row.Cells[1].Value+" "+row.Cells[2].Value)
	}
	for _, mutant := range mutants {
		got = append(got, fmt.Sprintf("%v %v %v", mutant["line"], mutant["original"], mutant["outcome"]))
	}
	if !slices.Equal(got, want) {
		return fmt.Errorf("the mutants are %q, not %q\n%s", got, want, b.m.w.report())
	}
	return nil
}

func (b *bloodState) everyMutantIs(outcome string) error {
	mutants, err := b.listOf("mutants")
	if err != nil {
		return err
	}
	if len(mutants) != 3 {
		return fmt.Errorf("%d mutants, not 3\n%s", len(mutants), b.m.w.report())
	}
	for _, mutant := range mutants {
		if mutant["outcome"] != outcome {
			return fmt.Errorf("the mutant %v is not %s\n%s", mutant, outcome, b.m.w.report())
		}
	}
	return nil
}

func (b *bloodState) unusedIs(outcome string) error {
	mutants, err := b.listOf("mutants")
	if err != nil {
		return err
	}
	for _, mutant := range mutants {
		if strings.HasSuffix(fmt.Sprint(mutant["function"]), "unused") && mutant["outcome"] == outcome {
			return nil
		}
	}
	return fmt.Errorf("no mutant of unused is %s\n%s", outcome, b.m.w.report())
}

// runs is whether definition's selection ran want times.
func (b *bloodState) runs(definition string, want int) error {
	got := 0
	if b.m.w.d.Exists(b.traces[definition]) {
		text, err := b.m.w.d.Read(b.traces[definition])
		if err != nil {
			return err
		}
		for _, line := range strings.Split(strings.TrimSpace(string(text)), "\n") {
			var run map[string]string
			if err := json.Unmarshal([]byte(line), &run); err != nil {
				return err
			}
			got++
		}
	}
	if got != want {
		return fmt.Errorf("the tests of %s ran %d times, not %d\n%s", definition, got, want, b.m.w.report())
	}
	return nil
}

func (b *bloodState) noneRan(definitions ...string) error {
	for _, definition := range definitions {
		if err := b.runs(definition, 0); err != nil {
			return err
		}
	}
	return nil
}

// ranUnmutated is whether definition's selection ran, every run of it over
// the file as it is: the failed baseline and the check of its copy.
func (b *bloodState) ranUnmutated(definition string) error {
	source, err := b.m.w.readIn(b.m.w.dir, b.file)
	if err != nil {
		return err
	}
	text, err := b.m.w.d.Read(b.traces[definition])
	if err != nil {
		return err
	}
	sum := sha256.Sum256(source)
	for _, line := range strings.Split(strings.TrimSpace(string(text)), "\n") {
		var run map[string]any
		if err := json.Unmarshal([]byte(line), &run); err != nil {
			return err
		}
		if run["source_sha256"] != hex.EncodeToString(sum[:]) {
			return fmt.Errorf("a mutant of %s ran\n%s", definition, b.m.w.report())
		}
	}
	return nil
}

// ranOnlyReaching is whether each definition's selection ran once for its
// baseline and once for each of its mutants; no other command is declared,
// so any other run fails.
func (b *bloodState) ranOnlyReaching() error {
	for definition, mutants := range b.ran {
		if err := b.runs(definition, mutants+1); err != nil {
			return err
		}
	}
	return nil
}

func (b *bloodState) problemSays(rule, says string) error {
	object, err := b.m.w.json()
	if err != nil {
		return err
	}
	for _, problem := range objectList(object, "problems") {
		if problem["rule"] == rule && strings.Contains(fmt.Sprint(problem["message"]), says) {
			return nil
		}
	}
	return fmt.Errorf("no problem %s says %q\n%s", rule, says, b.m.w.report())
}

func (b *bloodState) namedAre(first, second string) error {
	// The run named one mutant of each of two definitions.
	b.ran = map[string]int{"shop.cart.Cart.is_empty": 1, "shop.cart.total": 1}
	object, err := b.m.w.json()
	if err != nil {
		return err
	}
	var got []string
	sites := objectList(object, "selected")
	slices.SortFunc(sites, func(a, c map[string]any) int {
		x, _ := strconv.Atoi(fmt.Sprint(a["line"]))
		y, _ := strconv.Atoi(fmt.Sprint(c["line"]))
		return x - y
	})
	for _, site := range sites {
		got = append(got, fmt.Sprint(site["outcome"]))
	}
	if !slices.Equal(got, []string{first, second}) {
		return fmt.Errorf("the named sites are %q\n%s", got, b.m.w.report())
	}
	return nil
}

func (b *bloodState) sampleAgrees(count string) error {
	mutants, err := b.listOf("mutants")
	if err != nil {
		return err
	}
	if want, _ := strconv.Atoi(count); len(mutants) != want {
		return fmt.Errorf("%d mutants sampled, not %s\n%s", len(mutants), count, b.m.w.report())
	}
	for _, mutant := range mutants {
		if mutant["recorded"] != mutant["outcome"] {
			return fmt.Errorf("the sample disagrees: %v\n%s", mutant, b.m.w.report())
		}
	}
	return nil
}
