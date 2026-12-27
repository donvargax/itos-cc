// The steps of crap.feature's Blood scenarios (slice-118). The in-process
// driver's fake test runner answers what BloodRunner declares; no test of a
// Blood package runs, as no command is declared for one.
package features

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/cucumber/godog"
)

// The definitions of the reach package: their complexities are 3, 1, 4, 2
// and 5.
const bloodReachSource = `namespace shop

pub fn orphan(a: u64) -> u64 {
    if a > 1u64 { return 1u64; }
    if a > 2u64 { return 2u64; }
    a
}

pub fn idle() -> u64 {
    1u64
}

pub fn hot(a: u64) -> u64 {
    if a > 1u64 { return 1u64; }
    if a > 2u64 { return 2u64; }
    if a > 3u64 { return 3u64; }
    a
}

pub fn tied(a: u64) -> u64 {
    if a > 1u64 { return 1u64; }
    a
}

pub fn warm(a: u64) -> u64 {
    if a > 1u64 { return 1u64; }
    if a > 2u64 { return 2u64; }
    if a > 3u64 { return 3u64; }
    if a > 4u64 { return 4u64; }
    a
}
`

const bloodPackage = "Package {\n    name: \"shop\"\n    src: \".\"\n    caps: []\n}\n"

// bloodReachState is one Blood scenario's runner.
type bloodReachState struct {
	c      *crapState
	runner BloodRunner
}

func bloodCrapSteps(sc *godog.ScenarioContext, c *crapState) {
	b := &bloodReachState{c: c}
	sc.Step(`^a Blood package whose test runner lists the tests reaching each definition$`, b.reachPackage)
	sc.Step(`^the Blood test runner of the package is not installed$`, func() error {
		b.runner.Missing = true
		return b.declare()
	})
	sc.Step(`^the Blood test runner of the package does not know shop#(\w+)$`, func(name string) error {
		delete(b.runner.Reaching, "shop."+name)
		return b.declare()
	})
	sc.Step(`^a Go module beside it whose place scores 30\.0 and score 20\.0$`, func() error {
		return c.goProject(".", []goFunction{{name: "place", cc: 5}, {name: "score", cc: 4}})
	})
	sc.Step(`^other\.blood holds a definition two tests reach, the only one the runner knows$`, b.other)
	sc.Step(`^a Blood package with an impl of two methods, which its runner knows by the impl$`, b.impl)
	sc.Step(`^the Blood ranking is:$`, b.rankingIs)
	sc.Step(`^its Blood entries, with no coverage or crap, are:$`, func(table *godog.Table) error {
		return b.entriesAre(c.w.stdout, table)
	})
	sc.Step(`^\.metrics/crap\.json records, with no coverage or crap:$`, func(table *godog.Table) error {
		data, err := c.w.readIn(c.w.dir, ".metrics/crap.json")
		if err != nil {
			return fmt.Errorf("no .metrics/crap.json: %v\n%s", err, c.w.report())
		}
		return b.entriesAre(string(data), table)
	})
	sc.Step(`^the CRAP table's rows are "([^"]*)"$`, b.crapRowsAre)
	sc.Step(`^the Blood reach of (.+) is unknown$`, b.unknown)
}

func (b *bloodReachState) declare() error { return b.c.w.d.Blood(b.c.w.dir, b.runner) }

func (b *bloodReachState) reachPackage() error {
	if err := b.c.writeIn(".", map[string]string{"package.blood": bloodPackage, "shop.blood": bloodReachSource}); err != nil {
		return err
	}
	tests := func(names ...string) []string {
		for i := range names {
			names[i] = "shop.tests." + names[i]
		}
		return names
	}
	b.runner = BloodRunner{Reaching: map[string][]string{
		"shop.orphan": nil,
		"shop.idle":   nil,
		// Two call hot, the third reaches it through another definition.
		"shop.hot":  tests("calls hot", "calls hot again", "through total"),
		"shop.tied": tests("a", "b", "c", "d", "e", "f"),
		"shop.warm": tests("a", "b"),
	}}
	return b.declare()
}

func (b *bloodReachState) other() error {
	if err := b.c.writeIn(".", map[string]string{"other.blood": "namespace shop\n\npub fn other() -> u64 {\n    1u64\n}\n"}); err != nil {
		return err
	}
	b.runner.Reaching = map[string][]string{"shop.other": {"shop.tests.a", "shop.tests.b"}}
	return b.declare()
}

func (b *bloodReachState) impl() error {
	if err := b.c.writeIn(".", map[string]string{
		"package.blood": bloodPackage,
		"box.blood": "namespace shop\n\npub struct Box<T> { v: u64 }\n\nimpl<T> std.Eq for Box<T> {\n" +
			"    fn eq(a: Self, b: Self) -> bool { a.v == b.v }\n    fn ne(a: Self, b: Self) -> bool { a.v != b.v }\n}\n",
	}); err != nil {
		return err
	}
	b.runner = BloodRunner{
		Reaching:    map[string][]string{"shop.Eq_for_Box": {"shop.tests.eq", "shop.tests.ne"}},
		Definitions: []BloodDefinition{{File: "box.blood", Name: "shop.Eq_for_Box", Kind: "impl", Signature: "impl<T> std.Eq for Box<T>"}},
	}
	return b.declare()
}

// rankingIs is whether the lines under the Blood table's header are the
// table's rows, in order.
func (b *bloodReachState) rankingIs(table *godog.Table) error {
	w := b.c.w
	var got []string
	in := false
	for _, line := range outputLines(strings.ReplaceAll(w.stdout, "\r\n", "\n")) {
		fields := strings.Fields(line)
		switch {
		case slices.Equal(fields, []string{"REACH", "CC", "CC×REACH"}):
			in = true
		case in && len(fields) >= 4:
			got = append(got, strings.Join(fields[:4], " "))
		}
	}
	var want []string
	for _, row := range table.Rows[1:] {
		want = append(want, fmt.Sprintf("%s %s %s %s", row.Cells[0].Value, row.Cells[1].Value, row.Cells[2].Value, row.Cells[3].Value))
	}
	if !slices.Equal(got, want) {
		return fmt.Errorf("the Blood ranking is %q, not %q\n%s", got, want, w.report())
	}
	return nil
}

// reachEntry is an entry's reach as crap's object or snapshot records it,
// every key kept, so a null is told from a key left out.
type reachEntry map[string]any

func (e reachEntry) id() string { return fmt.Sprintf("%v#%v", e["namespace"], e["name"]) }

func (b *bloodReachState) entries(text string) ([]reachEntry, error) {
	var object struct{ Entries []reachEntry }
	if err := json.Unmarshal([]byte(text), &object); err != nil {
		return nil, fmt.Errorf("no entries: %v\n%s", err, b.c.w.report())
	}
	return object.Entries, nil
}

func (b *bloodReachState) entriesAre(text string, table *godog.Table) error {
	entries, err := b.entries(text)
	if err != nil {
		return err
	}
	if len(entries) != len(table.Rows)-1 {
		return fmt.Errorf("%d entries, not %d\n%s", len(entries), len(table.Rows)-1, b.c.w.report())
	}
	// The snapshot records them as scored, the object ranks them.
	for i, row := range table.Rows[1:] {
		at := i
		if !strings.HasPrefix(b.c.w.stdout, "{") || text != b.c.w.stdout {
			at = slices.IndexFunc(entries, func(e reachEntry) bool { return e.id() == row.Cells[3].Value })
		}
		if at < 0 {
			return fmt.Errorf("no entry is %s\n%s", row.Cells[3].Value, b.c.w.report())
		}
		e := entries[at]
		number := func(cell int) float64 {
			n, _ := strconv.ParseFloat(row.Cells[cell].Value, 64)
			return n
		}
		if e.id() != row.Cells[3].Value || e["test_reach"] != number(0) || e["complexity"] != number(1) || e["reach_product"] != number(2) {
			return fmt.Errorf("entry %d is %v, not %s\n%s", i+1, e, row.Cells[3].Value, b.c.w.report())
		}
		for _, key := range []string{"coverage", "crap"} {
			if value, ok := e[key]; !ok || value != nil {
				return fmt.Errorf("%s has %s %v, not null\n%s", e.id(), key, value, b.c.w.report())
			}
		}
	}
	return nil
}

func (b *bloodReachState) crapRowsAre(names string) error {
	var got []string
	for _, line := range outputLines(strings.ReplaceAll(b.c.w.stdout, "\r\n", "\n"))[1:] {
		m := crapRow.FindStringSubmatch(line)
		if m == nil {
			break
		}
		got = append(got, strings.Fields(m[4])[0])
	}
	if strings.Join(got, ", ") != names {
		return fmt.Errorf("the CRAP table's rows are %q, not %s\n%s", got, names, b.c.w.report())
	}
	return nil
}

// unknown is whether exactly the named entries of the object give no reach
// and no product.
func (b *bloodReachState) unknown(list string) error {
	entries, err := b.entries(b.c.w.stdout)
	if err != nil {
		return err
	}
	var got []string
	for _, e := range entries {
		if e["test_reach"] == nil && e["reach_product"] == nil {
			got = append(got, e.id())
		}
	}
	want := keyList(list)
	slices.Sort(got)
	slices.Sort(want)
	if len(entries) == 0 || !slices.Equal(got, want) {
		return fmt.Errorf("the reach of %q is unknown, not of %q\n%s", got, want, b.c.w.report())
	}
	return nil
}
