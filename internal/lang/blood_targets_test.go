package lang

import (
	"slices"
	"strings"
	"testing"

	"github.com/donvargax/itos-cc/internal/lang/port/porttest"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// These tests hold the names Blood's test runner knows a definition by
// (slice-117), as blood 0.0.19 accepts them, the test blocks a result rests
// on, and the suffixed literals a mutation swaps.

const bloodNames = `fn early() -> u64 { 0u64 }

namespace shop

pub fn free() -> u64 { 1u64 }

fn Cart.new() -> u64 { 0u64 }

pub trait Size {
    fn empty(s: Self) -> bool { true }
}

impl<T>  std.Eq
    for Box<T> where T: Eq {
    fn eq(a: Self, b: Self) -> bool { true }
}

test "frees" { assert free() == 1u64 }
`

func bloodFile(t *testing.T, src string) *File {
	t.Helper()
	f, err := Parse(t.Context(), porttest.Surroundings{}, Detect("shop.blood"), "shop.blood", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.Close)
	return f
}

func TestBloodTargetNamesEachDefinitionAsItsRunnerDoes(t *testing.T) {
	f := bloodFile(t, bloodNames)
	defs := []BloodDefinition{
		{Name: "other.Eq_for_Box", Kind: "impl", Signature: "impl<T> std.Eq for Box<T>"},
		{Name: "shop.free", Kind: "fn", Signature: "impl<T> std.Eq for Box<T>"},
		{Name: "shop.Eq_for_Box", Kind: "impl", Signature: "impl<T> std.Eq for Box<T>"},
	}
	var got []string
	for _, u := range f.Units {
		target := BloodTarget(f, u)
		if target.Impl == "" {
			got = append(got, target.Name)
			continue
		}
		name, err := target.ImplName(defs)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, name)
		if _, err := target.ImplName(nil); err == nil || !strings.Contains(err.Error(), "std.Eq for Box<T>") {
			t.Fatalf("an impl the map does not name: %v", err)
		}
	}
	// The test block is a unit too, which no site of a test file or block is.
	want := []string{"early", "shop.free", "shop.Cart.new", "shop.Size", "shop.Eq_for_Box"}
	if len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
		t.Fatalf("targets %q, want %q", got, want)
	}
}

func TestBloodTestsAreTheTestAndPropBlocks(t *testing.T) {
	blocks, err := BloodTests("shop.blood", []byte(bloodNames))
	if err != nil || blocks != "test \"frees\" { assert free() == 1u64 }\n" {
		t.Fatalf("got %q, %v", blocks, err)
	}
	if blocks, err = BloodTests("shop.blood", []byte("pub fn free() -> u64 { 1u64 }\n")); err != nil || blocks != "" {
		t.Fatalf("with no block: %q, %v", blocks, err)
	}
}

func TestBloodSwapsASuffixedZeroOrOneKeepingItsSuffix(t *testing.T) {
	f := bloodFile(t, "fn n() -> u64 { a(0u64, 1i32, 2u64, 1, 10u64) }\n")
	var got []string
	Walk(f.Root, func(n *sitter.Node) bool {
		if swapped, ok := f.Spec.Mutations.Other(n, f.Src); ok {
			got = append(got, n.Utf8Text(f.Src)+" "+swapped)
		}
		return true
	})
	if want := []string{"0u64 1u64", "1i32 0i32"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
