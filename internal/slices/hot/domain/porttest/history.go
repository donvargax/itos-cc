// Package porttest holds the in-memory fake of the hot domain's History.
package porttest

import (
	"context"

	"github.com/donvargax/itos-cc/internal/slices/hot/domain"
)

// History is a line given whole: its commits and, by commit, the paths each
// changed. Err, when set, is what both methods fail with.
type History struct {
	Given   domain.Line
	Changed map[string][]string
	Err     error
}

var _ domain.History = History{}

// Line is the line given.
func (h History) Line(ctx context.Context) (domain.Line, error) {
	if ctx.Err() != nil {
		return domain.Line{}, context.Cause(ctx)
	}
	return h.Given, h.Err
}

// Paths are the paths given for each of shas.
func (h History) Paths(ctx context.Context, shas []string) (map[string][]string, error) {
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	paths := map[string][]string{}
	for _, sha := range shas {
		paths[sha] = h.Changed[sha]
	}
	return paths, h.Err
}
