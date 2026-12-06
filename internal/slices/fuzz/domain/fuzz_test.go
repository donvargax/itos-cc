package domain_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/donvargax/itos-cc/internal/slices/fuzz/domain"
	"github.com/donvargax/itos-cc/internal/slices/fuzz/domain/porttest"
)

func module() *porttest.Toolchain {
	return &porttest.Toolchain{Module: "example.com/m", Held: []porttest.Target{
		{Dir: "parse", Name: "FuzzParse", Elapsed: time.Second},
		{Dir: "parse", Name: "FuzzFormat", Input: "go test fuzz v1\nint(7)\n", Elapsed: 2 * time.Second},
		{Dir: ".", Name: "FuzzRoot", Elapsed: 3 * time.Second},
		{Dir: "codec", Name: "FuzzDecode", Elapsed: 4 * time.Second},
	}}
}

func TestEveryTargetOfEveryPackageRunsAloneForFuzztime(t *testing.T) {
	tc := module()
	var each []string
	results, err := domain.Run(context.Background(), tc, nil, 5*time.Second, func(r domain.Result) { each = append(each, r.Target) })
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"example.com/m FuzzRoot 5s", "example.com/m/codec FuzzDecode 5s", "example.com/m/parse FuzzParse 5s", "example.com/m/parse FuzzFormat 5s"}
	if !reflect.DeepEqual(tc.Ran, want) {
		t.Fatalf("ran %v, want %v", tc.Ran, want)
	}
	if len(results) != 4 || !reflect.DeepEqual(each, []string{"FuzzRoot", "FuzzDecode", "FuzzParse", "FuzzFormat"}) {
		t.Fatalf("results %v, each %v", results, each)
	}
}

func TestAFailingTargetStopsNoOtherAndNamesItsInput(t *testing.T) {
	results, err := domain.Run(context.Background(), module(), []string{"./parse"}, time.Second, func(domain.Result) {})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0].Outcome != domain.OK || results[1].Outcome != domain.Failed {
		t.Fatalf("results %+v", results)
	}
	want := []domain.Input{{Path: "parse/testdata/fuzz/FuzzFormat/" + porttest.Seed, Contents: "go test fuzz v1\nint(7)\n"}}
	if !reflect.DeepEqual(results[1].Inputs, want) || results[0].Inputs == nil || len(results[0].Inputs) != 0 {
		t.Fatalf("inputs %+v and %+v", results[0].Inputs, results[1].Inputs)
	}
	if results[1].DurationMS != 2000 {
		t.Fatalf("duration %d", results[1].DurationMS)
	}
}

func TestPackagePatternsSelectPackages(t *testing.T) {
	for pattern, want := range map[string][]string{
		"./...":         {"example.com/m", "example.com/m/codec", "example.com/m/parse"},
		"./codec":       {"example.com/m/codec"},
		"./parse/...":   {"example.com/m/parse"},
		".":             {"example.com/m"},
		"./nothing/...": nil,
	} {
		packages, _ := module().Packages(context.Background(), []string{pattern})
		var got []string
		for _, p := range packages {
			got = append(got, p.Path)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", pattern, got, want)
		}
	}
}

func TestAToolFailureStopsTheRun(t *testing.T) {
	tc := module()
	tc.Err = errors.New("no go")
	if _, err := domain.Run(context.Background(), tc, nil, time.Second, func(domain.Result) {}); !errors.Is(err, tc.Err) {
		t.Fatalf("error %v", err)
	}
}
