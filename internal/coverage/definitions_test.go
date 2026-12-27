package coverage_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/donvargax/itos-cc/internal/coverage"
	"github.com/donvargax/itos-cc/internal/coverage/port"
	"github.com/donvargax/itos-cc/internal/lang"
	langporttest "github.com/donvargax/itos-cc/internal/lang/port/porttest"
)

// counted answers every target with one test, or fails it, and counts what it
// was asked.
type counted struct {
	asked *int
	fail  bool
}

func (c counted) Definitions(context.Context, string, string) ([]port.Definition, error) {
	return nil, nil
}

func (c counted) Reaching(_ context.Context, _, target string) ([]string, error) {
	*c.asked++
	if c.fail {
		return nil, port.ReachFailed{Command: target, Reason: "no"}
	}
	return []string{"t"}, nil
}

func TestDefinitionsAsksEachTargetOnce(t *testing.T) {
	f, err := lang.Parse(t.Context(), langporttest.Surroundings{Dir: "/work"}, lang.Detect("/work/a.blood"), "/work/a.blood", []byte("fn a() -> u64 { 1u64 }\n"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, fail := range []bool{false, true} {
		asked := 0
		d := coverage.NewDefinitions(counted{asked: &asked, fail: fail})
		for range 2 {
			tests, err := d.Tests(t.Context(), f, 0, "/work")
			var failed port.ReachFailed
			if errors.As(err, &failed) != fail || !fail && !slices.Equal(tests, []string{"t"}) {
				t.Fatalf("fail %t: got %v, %v", fail, tests, err)
			}
		}
		if asked != 1 {
			t.Errorf("fail %t: asked %d times, not once", fail, asked)
		}
	}
	if _, err := coverage.NewDefinitions(nil).Tests(t.Context(), f, 0, "/work"); err == nil {
		t.Error("no runner answered")
	}
}
