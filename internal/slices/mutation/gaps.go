package mutation

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/lang"
	mutants "github.com/donvargax/itos-cc/internal/slices/mutation/domain"
)

// GapsFound is what a gap run judged.
type GapsFound struct {
	Records   []mutants.GapRecord
	Excluded  int
	NoSources bool
	// NotGo are the selected sources gaps leaves out because they are not
	// Go, as selected.
	NotGo []string
}

// Gaps judges the mutants of the Go sources q selects by the tests that own
// each one's function. A prefix of the records comes back with the failure
// that stopped the run.
func (h Handler) Gaps(ctx context.Context, q SelectionQuery, say func(string)) (GapsFound, error) {
	files, err := h.files(ctx, q)
	if err != nil {
		return GapsFound{}, err
	}
	found := GapsFound{Excluded: files.Excluded, NoSources: len(files.Sources) == 0}
	var goFiles []string
	for _, f := range files.Sources {
		if spec := lang.Detect(f); spec != nil && spec.Name == "go" {
			goFiles = append(goFiles, sourcePath(h.Dir, f))
		} else {
			found.NotGo = append(found.NotGo, f)
		}
	}
	if len(goFiles) == 0 {
		return found, nil
	}
	root, config, err := h.settings(ctx)
	if err != nil {
		return found, err
	}
	if h.GapRunner == nil {
		return found, errMissing("gap runner")
	}
	if closer, ok := h.GapRunner.(io.Closer); ok {
		defer closer.Close() //nolint:errcheck // it removes the runner's private folder
	}
	in := mutants.GapInputs{Root: root, Tests: config.Tests}
	if config.Tests != nil && config.Tests.List != "" {
		inventory, err := h.listing(root, config).List(ctx, nil)
		if err != nil {
			return found, err
		}
		for _, t := range inventory.Tests {
			in.Scenarios = append(in.Scenarios, t.ID)
		}
	}
	sources, err := mutants.GapSources(ctx, goFiles, h.Tree, h.Surroundings, root)
	if err != nil {
		return found, err
	}
	for _, s := range sources {
		in.Files = append(in.Files, s.File)
	}
	found.Records, err = mutants.Gaps(ctx, h.GapRunner, in, sources, say)
	return found, err
}

func errMissing(what string) error { return fmt.Errorf("mutation %s binding is missing", what) }

// GapRecordJSON is one mutant in --json.
type GapRecordJSON struct {
	Verdict      string   `json:"verdict"`
	File         string   `json:"file"`
	Line         int      `json:"line"`
	Column       int      `json:"column"`
	Original     string   `json:"original"`
	Replacement  string   `json:"replacement"`
	Function     string   `json:"function"`
	OwningTests  []string `json:"owning_tests"`
	WorkBaseline int      `json:"work_baseline"`
	WorkMutant   int      `json:"work_mutant"`
	NextStep     string   `json:"next_step"`
}

type gapsResult struct {
	Mutants []GapRecordJSON `json:"mutants"`
	Summary map[string]int  `json:"summary"`
}

// Run judges, then prints a line a mutant, with what to do next about each
// gap, and a line that counts each verdict. It exits 0 whatever the
// verdicts: report-only, as all mutation is.
func (c Gaps) Run(ctx context.Context, ui *cli.UI, h Handler) int {
	say := func(site string) { _, _ = fmt.Fprintf(ui.Stderr, "judging %s\n", site) }
	found, err := h.Gaps(ctx, SelectionQuery{Paths: c.Paths, Changed: c.Changed}, say)
	result := gapsResult{Mutants: []GapRecordJSON{}, Summary: map[string]int{}}
	counts := mutants.GapCounts(found.Records)
	for _, v := range mutants.GapVerdicts {
		result.Summary[string(v)] = counts[v]
	}
	sayExcluded(ui, found.Excluded)
	if found.NoSources {
		ui.Line("no source files to judge")
	}
	if len(found.NotGo) > 0 && len(found.Records) == 0 && err == nil && !found.NoSources {
		return ui.Emit(c.JSON, result, []*cli.Problem{goOnly(ui, found.NotGo[0])})
	}
	for _, r := range found.Records {
		result.Mutants = append(result.Mutants, GapRecordJSON{
			Verdict: string(r.Verdict), File: r.File, Line: r.Line, Column: r.Column, Original: r.Original, Replacement: r.Replacement,
			Function: r.Function, OwningTests: append([]string{}, r.Owners...), WorkBaseline: r.WorkBaseline, WorkMutant: r.WorkMutant, NextStep: r.NextStep,
		})
		if !c.JSON {
			_, _ = fmt.Fprintln(ui.Stdout, gapLine(r))
		}
	}
	if !c.JSON && len(found.Records) > 0 {
		var parts []string
		for _, v := range mutants.GapVerdicts {
			parts = append(parts, fmt.Sprintf("%d %s", counts[v], v))
		}
		_, _ = fmt.Fprintln(ui.Stdout, "gaps: "+strings.Join(parts, ", "))
	}
	return ui.Emit(c.JSON, result, ui.Problems(readError(err, ui.Rel)))
}

// gapLine is a mutant as a plain line has it: where, the verdict, the change,
// the function and the owners, then the next step of a gap.
func gapLine(r mutants.GapRecord) string {
	line := fmt.Sprintf("%s:%d:%d %s %s → %s in %s; owners: %s", r.File, r.Line, r.Column, r.Verdict, Quote(r.Original), Quote(r.Replacement), r.Function, strings.Join(r.Owners, ", "))
	if r.NextStep != "" {
		line += "; next: " + r.NextStep
	}
	return line
}

// goOnly is the problem of a selection that holds no Go source: gaps judges
// Go, and no other language.
func goOnly(ui *cli.UI, file string) *cli.Problem {
	shown := ui.Show(filepath.ToSlash(file))
	return cli.NewProblem(cli.CodeUsage, "gaps.go-only",
		fmt.Sprintf("%s is not a Go source, and mutation gaps judges Go alone", shown),
		"Name Go sources, or run 'itos-cc mutation run' for other languages.").With("argument", shown.String())
}
