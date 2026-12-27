package imports

import (
	"context"
	"strings"

	"github.com/donvargax/itos-cc/internal/lang"
)

// blood resolves Blood's references: it has no imports, so a module is a
// file, and depends on each file declaring a name it uses, a bare or
// relative one in the using item's namespace, or a qualified one from any.
// Only names written out resolve: a method called on a value, v.area(), is
// found by the value's type, which nothing here knows. A name no file of the
// project declares, such as std's, is nothing.
type blood struct{ plain }

func (blood) facts(f *File, src *lang.File) {
	f.topLevel = lang.BloodDeclarations(src)
	f.uses = lang.BloodUses(src)
}

func (blood) index(_ string, files []File) resolver {
	r := bloodResolver{declared: map[string][]string{}}
	for _, f := range files {
		for _, name := range f.topLevel {
			r.declared[name] = appendUnique(r.declared[name], moduleID(f))
		}
	}
	return r
}

type bloodResolver struct {
	declared map[string][]string // qualified name → modules
}

func (bloodResolver) resolve(context.Context, *File, lang.Import) ([]string, string) { return nil, "" }

// unimported lists the modules declaring a name f uses, once each.
func (r bloodResolver) unimported(f *File) []string {
	var out []string
	for _, use := range f.uses {
		for _, to := range r.lookup(use, moduleID(*f)) {
			out = appendUnique(out, to)
		}
	}
	return out
}

// lookup is where the longest declared name use starts with is declared, in
// its own namespace first and then as a qualified name, and none when its
// own file, own, declares it.
func (r bloodResolver) lookup(use lang.BloodUse, own string) []string {
	for n := len(use.Path); n > 0; n-- {
		name := strings.Join(use.Path[:n], ".")
		modules := r.declared[join(use.Namespace, name)]
		// A bare name reaches only its own namespace.
		if len(modules) == 0 && n > 1 {
			modules = r.declared[name]
		}
		for _, m := range modules {
			if m == own {
				return nil
			}
		}
		if len(modules) > 0 {
			return modules
		}
	}
	return nil
}
