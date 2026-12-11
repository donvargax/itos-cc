package domain

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"

	"github.com/donvargax/itos-cc/internal/coverage"
)

func piece(total, covered float64) coverage.Piece {
	return coverage.Piece{Total: total, Covered: covered}
}

func measured(files map[string][]coverage.Piece) Measured {
	root := filepath.FromSlash("/proj")
	byFile := map[string][]coverage.Piece{}
	for name, pieces := range files {
		byFile[filepath.Join(root, filepath.FromSlash(name))] = pieces
	}
	return Measured{Root: root, Report: coverage.FromPieces(byFile)}
}

func TestPackagesSumPiecesPerPackageAndSkipEmptyOnes(t *testing.T) {
	m := measured(map[string][]coverage.Piece{
		"a/x.go":     {piece(2, 2), piece(2, 0)},
		"a/y.go":     {piece(4, 4)},
		"main.go":    {piece(1, 1)},
		"kinds/k.go": {piece(0, 0)},
		"b/z.go":     {piece(3, 0)},
	})
	got := Packages(m)
	want := []Package{{Name: ".", Statements: 1, Covered: 1, Percent: 100}, {Name: "a", Statements: 8, Covered: 6, Percent: 75}, {Name: "b", Statements: 3, Percent: 0}}
	if len(got) != len(want) {
		t.Fatalf("packages = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("package %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestAFigureIsRoundedToATenthBeforeItIsComparedWithItsFloor(t *testing.T) {
	m := measured(map[string][]coverage.Piece{"p/p.go": {piece(2500, 1999)}})
	packages, below := Hold(Packages(m), Settings{Floors: []Floor{{Paths: []string{"p"}, Percent: 80}}}, nil)
	if len(below) != 0 || packages[0].Percent != 80 || packages[0].Status != OK {
		t.Fatalf("79.96%% against 80: %+v, below %+v", packages, below)
	}
	_, below = Hold(Packages(m), Settings{Floors: []Floor{{Paths: []string{"p"}, Percent: 80.1}}}, nil)
	if len(below) != 1 {
		t.Fatalf("80.0%% against 80.1 is not below: %+v", below)
	}
}

func TestHoldTakesTheFirstMatchingFloorThenTheDefaultThenNone(t *testing.T) {
	packages := []Package{{Name: "internal/x/domain", Percent: 50}, {Name: "internal/y", Percent: 50}, {Name: "z", Percent: 50}}
	ninety, forty := 90.0, 40.0
	s := Settings{Default: &forty, Floors: []Floor{{Paths: []string{"internal/**/domain"}, Percent: ninety}, {Paths: []string{"internal/**"}, Percent: 10}}}
	got, below := Hold(packages, s, nil)
	if *got[0].Floor != 90 || got[0].Status != Below || *got[1].Floor != 10 || *got[2].Floor != 40 || len(below) != 1 {
		t.Fatalf("held %+v, below %+v", got, below)
	}
	got, below = Hold(packages, Settings{}, nil)
	if got[2].Floor != nil || got[2].Status != NoFloor || len(below) != 0 {
		t.Fatalf("with no floor: %+v, below %+v", got, below)
	}
	override := 60.0
	got, _ = Hold(packages, Settings{Default: &forty}, &override)
	if *got[0].Floor != 60 {
		t.Fatalf("override: %+v", got[0])
	}
}

type fakeMeasurer struct {
	req Request
	m   Measured
	err error
}

func (f *fakeMeasurer) Measure(_ context.Context, req Request, _ io.Writer) (Measured, error) {
	f.req = req
	return f.m, f.err
}

func TestRunAsksTheMeasurerForTheScenarioCommandAndReadsItsReport(t *testing.T) {
	f := &fakeMeasurer{m: measured(map[string][]coverage.Piece{"a/a.go": {piece(1, 1)}})}
	got, err := Run(context.Background(), f, Settings{ScenarioCommand: "go test ./f", Binaries: []string{"./cmd/..."}}, io.Discard)
	if err != nil || len(got) != 1 || f.req.ScenarioCommand != "go test ./f" || f.req.Binaries[0] != "./cmd/..." {
		t.Fatalf("got %+v, %v, request %+v", got, err, f.req)
	}
	boom := ScenarioFailed{Command: "x", Err: errors.New("exit 1")}
	if _, err := Run(context.Background(), &fakeMeasurer{err: boom}, Settings{}, io.Discard); !errors.As(err, &ScenarioFailed{}) {
		t.Fatalf("a failed run is returned as it failed: %v", err)
	}
}
