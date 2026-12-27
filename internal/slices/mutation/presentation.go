package mutation

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/donvargax/itos-cc/internal/cli"
	selport "github.com/donvargax/itos-cc/internal/selection/port"
	mutants "github.com/donvargax/itos-cc/internal/slices/mutation/domain"
)

// Presentation owns shared mutation wording. Remaining cmd handlers delegate
// here until they move; caller context reaches any actual file observation.
type Presentation struct {
	UI         *cli.UI
	JSON       bool
	ReportOnly bool
	// Rules are checks.mutation as declared, Uncovered what the run judges
	// uncovered by, "" for none, and Sampling whether it is sample's, whose
	// flaky outcomes are held by sample's rule.
	Rules     mutants.MutationChecks
	Uncovered string
	Sampling  bool
	Root      string
	Tree      selport.Tree
	Problems  []*cli.Problem
}

func (p *Presentation) report(problem *cli.Problem) { p.Problems = append(p.Problems, problem) }

// judge marks each finding the project does not hold, and with
// --report-only every one, advisory: it stays in the report and leaves the
// exit status alone. A finding is held when checks.mutation declares its
// rule, a stale exception by the entry itself. Every other problem, a failed
// baseline, preparation or selection, coverage evidence a declared check
// lacks, or an interrupt, keeps its status.
func (p *Presentation) judge() {
	for _, problem := range p.Problems {
		if held, finding := p.held(problem.Rule); finding {
			problem.Advisory = p.ReportOnly || !held
		}
	}
}

// held says whether rule is a finding, and whether the project holds it.
func (p *Presentation) held(rule string) (held, finding bool) {
	if rule == "mutation.flaky" && p.Sampling {
		return p.Rules.Sample, true
	}
	switch rule {
	case "mutation.survived":
		return p.Rules.Survivors, true
	case "mutation.flaky":
		return p.Rules.Flaky, true
	case "mutation.uncovered", "mutation.uncovered-statement":
		return p.Uncovered != "", true
	case "mutation.missing", "mutation.stale":
		return p.Rules.Freshness, true
	case "mutation.mismatch":
		return p.Rules.Sample, true
	case "mutation.exception-stale":
		return true, true
	}
	return false, false
}

// warned are the rules a fail-fast run only reports, which never stop it.
func warned(rules mutants.MutationChecks, uncovered string, reportOnly bool) map[string]bool {
	p := Presentation{Rules: rules, Uncovered: uncovered, ReportOnly: reportOnly}
	out := map[string]bool{}
	for _, rule := range []string{"mutation.survived", "mutation.flaky", "mutation.uncovered", "mutation.uncovered-statement", "mutation.exception-stale"} {
		if held, _ := p.held(rule); !held || reportOnly {
			out[rule] = true
		}
	}
	return out
}

// uncoveredFlag is --fail-uncovered as given: "functions", "lines" or "".
func uncoveredFlag(fail, lines bool) string {
	switch {
	case lines:
		return mutants.UncoveredLines
	case fail:
		return mutants.UncoveredFunctions
	}
	return ""
}

// baselineFailed is the problem of the file rel whose baseline failed, so
// none of its mutants was done, judged or run, before command runs again:
// its tests fail, or, when copied is the tree a worker's copy held and
// they pass in the project's own folder, they fail only in that copy,
// which holds copied alone and left out leftOut, what git ignores and
// the checkouts of other repositories it does not track, by their paths
// from the project root (slice-43): the first five of them,
// and the first the example of mutation.copy that brings it back.
func (p *Presentation) baselineFailed(rel, copied string, leftOut []string, done, command string) *cli.Problem {
	if copied == "" {
		return cli.NewProblem(cli.CodeNo, "mutation.baseline-failed", rel+": its tests fail before any mutant, so none was "+done,
			"Make its tests pass, then run "+command+" again.").With("file", rel)
	}
	name := p.UI.Rel(copied)
	if name == "." {
		name = filepath.Base(copied)
	}
	message := rel + ": its tests pass in the project but fail in the worker's copy of " + name + ", so none was " + done
	if len(leftOut) == 0 {
		return cli.NewProblem(cli.CodeNo, "mutation.baseline-failed", message,
			"The copy holds "+name+" alone: its tests read something outside it.").With("file", rel)
	}
	const named = 5
	listed := strings.Join(leftOut[:min(named, len(leftOut))], ", ")
	if len(leftOut) > named {
		listed += fmt.Sprintf(" and %d more", len(leftOut)-named)
	}
	example := leftOut[0]
	if strings.HasSuffix(example, "/") {
		example += "**"
	}
	return cli.NewProblem(cli.CodeNo, "mutation.baseline-failed", message+"; the copy left out what git ignores and other repositories' checkouts: "+listed,
		"If its tests read what it left out, name it in mutation.copy in itos-cc.yaml, such as mutation: {copy: ["+example+"]}; else they read something outside "+name+", which the copy holds alone.").With("file", rel)
}

// Failed reports each survivor of items, mutants of function in the file
// rel, and, with failUncovered, each uncovered mutant on a line it fails,
// then each flaky one, which is neither (flaky).
func (p *Presentation) Failed(rel, function string, items []mutants.Mutant, failUncovered func(line int) bool) {
	for _, m := range items {
		switch {
		case m.Flaky:
		case m.Outcome == mutants.Survived && m.Excepted == "":
			p.Mutant(rel, function, m, "mutation.survived", "survived", "survived",
				fmt.Sprintf("Add a test that fails with this change. If no test can, as the change changes no behaviour, except it with 'itos-cc mutation except %s:%d:%d --reason …'.",
					rel, m.Line, m.Column))
		case m.Outcome == mutants.Uncovered && failUncovered != nil && failUncovered(m.Line):
			p.Mutant(rel, function, m, "mutation.uncovered", "uncovered", "is uncovered: no test executes its line",
				"Add a test that executes this line and fails with this change.")
		}
	}
	for _, m := range items {
		if m.Flaky {
			p.flaky(rel, function, m)
		}
	}
}

// flaky lists m, a flaky mutant of function in the file rel, on stdout,
// as "flaky <original> → <replacement> in <function>, <file> line <line>
// column <column>: <outcome>, <outcome>", every outcome its runs gave in
// run order, and reports it as mutation.flaky, with a sampled mutant's
// fields: recorded and outcome its first outcome, outcomes, and scope. Its
// tests decide it differently with nothing changed, so the fix is
// sample's, in them.
func (p *Presentation) flaky(rel, function string, m mutants.Mutant) {
	now := strings.Join(m.Outcomes, ", ")
	if !p.JSON {
		_, _ = fmt.Fprintf(p.UI.Stdout, "  flaky %s → %s in %s, %s: %s\n",
			Quote(m.Original), Quote(m.Replacement), function, SiteAt(p.UI.Show(rel), m.Line, m.Column), now)
	} else if p.ReportOnly {
		p.UI.Line(fmt.Sprintf("flaky %s → %s in %s, %s: %s",
			Quote(m.Original), Quote(m.Replacement), function, SiteAt(p.UI.Show(rel), m.Line, m.Column), now))
	}
	problem := cli.NewProblem(cli.CodeNo, "mutation.flaky",
		fmt.Sprintf("%s:%d:%d: %s → %s in %s is flaky: its runs gave %s, so its tests decide it differently with nothing changed",
			rel, m.Line, m.Column, Quote(m.Original), Quote(m.Replacement), function, now),
		flakyFix).
		With("file", rel).With("line", m.Line).With("column", m.Column).With("function", function).
		With("original", m.Original).With("replacement", m.Replacement).
		With("recorded", m.Outcome).With("outcome", m.Outcome).With("outcomes", m.Outcomes).With("scope", m.TestScope())
	problem.Shown = true
	p.report(problem)
}

func (p *Presentation) Mutant(rel, function string, m mutants.Mutant, rule, what, verdict, fix string) {
	if !p.JSON {
		_, _ = fmt.Fprintf(p.UI.Stdout, "  %s %s → %s in %s, %s\n", what,
			Quote(m.Original), Quote(m.Replacement), function, SiteAt(p.UI.Show(rel), m.Line, m.Column))
	} else if p.ReportOnly && rule == "mutation.survived" {
		p.UI.Line(fmt.Sprintf("survived %s → %s in %s, %s",
			Quote(m.Original), Quote(m.Replacement), function, SiteAt(p.UI.Show(rel), m.Line, m.Column)))
	}
	problem := cli.NewProblem(cli.CodeNo, rule,
		fmt.Sprintf("%s:%d:%d: %s → %s in %s %s", rel, m.Line, m.Column, Quote(m.Original), Quote(m.Replacement), function, verdict),
		fix).
		With("file", rel).With("line", m.Line).With("column", m.Column).With("function", function).
		With("original", m.Original).With("replacement", m.Replacement)
	problem.Shown = true
	p.report(problem)
}

func (p *Presentation) CoverageProblem(language, file, function string, line int, rule, message string) {
	if !p.JSON {
		_, _ = fmt.Fprintf(p.UI.Stdout, "  %s %s:%d in %s\n", strings.TrimPrefix(rule, "mutation."), p.UI.Show(file), line, function)
	}
	fix := "Add a test that executes the uncovered " + LanguageName(language) + " code, then run mutation run again."
	if rule == "mutation.coverage-unsupported" {
		fix = "Strict coverage cannot prove inputs beyond the inventoried root: keep them inside it, or judge this code without --fail-uncovered."
	}
	problem := cli.NewProblem(cli.CodeNo, rule, fmt.Sprintf("%s:%d in %s %s", file, line, function, message), fix).
		With("file", file).With("function", function).With("line", line)
	problem.Shown = true
	p.report(problem)
}

func (p *Presentation) StaleExceptions(ctx context.Context, rel string, stale []mutants.StaleException) {
	for _, e := range stale {
		at, shown := fmt.Sprintf("%s:%d:%d", rel, e.Line, e.Column), SiteAt(p.UI.Show(rel), e.Line, e.Column)
		if e.Line == 0 {
			at, shown = rel, p.UI.Show(rel).String()
		}
		change := fmt.Sprintf("%s → %s in %s", Quote(e.Original), Quote(e.Replacement), e.Function)
		var newFile string
		if e.Why == mutants.ExceptionMoved {
			newFile = p.UI.Rel(sourcePath(p.Root, e.NewFile))
		}
		if !p.JSON {
			why := e.Why
			if newFile != "" {
				why += " to " + p.UI.Show(newFile).String()
			}
			var identity string
			if e.Identity != "" {
				identity = ", identity " + e.Identity
			}
			_, _ = fmt.Fprintf(p.UI.Stdout, "  exception-stale %s, %s (%s)%s\n", change, shown, why, identity)
		}
		var message, fix string
		switch e.Why {
		case mutants.ExceptionKilled:
			message = fmt.Sprintf("%s: %s is excepted in %s, but the tests now kill it", at, change, "itos-cc.yaml")
			fix = pruneKilledFix
		case mutants.ExceptionChanged:
			message = fmt.Sprintf("%s: the entry in %s for %s was written for another version of the function", at, "itos-cc.yaml", change)
			fix = "Run 'itos-cc mutation except --renew' after mutation run: it carries the entry over, keeping its reason, when its mutant is unchanged. " +
				"If it is not renewed and the mutant still survives and changes no behaviour, except it at its site now with 'itos-cc mutation except " + rel + ":<line>:<column>', " +
				"which replaces this entry and keeps its reason unless --reason gives another; otherwise remove its entry from " + "itos-cc.yaml" + "."
			fix = repointFirst(e.Identity, fix)
			if e.Rehashable {
				message = fmt.Sprintf("%s: the entry in %s for %s was written under itos-cc's previous hash, and the function changed only in what the hash now leaves out", at, "itos-cc.yaml", change)
				fix = rehashFix + " Otherwise " + strings.ToLower(fix[:1]) + fix[1:]
			}
		case mutants.ExceptionGone:
			message = fmt.Sprintf("%s: the entry in %s for %s names a site the function no longer has", at, "itos-cc.yaml", change)
			if e.Line == 0 {
				message = fmt.Sprintf("%s: the entry in %s for %s names a function the file no longer has", at, "itos-cc.yaml", change)
				if p.Tree == nil {
					p.report(cli.Internal(errors.New("mutation source tree binding is missing")))
					continue
				}
				if !p.Tree.Exists(ctx, sourcePath(p.Root, e.File)) {
					message = fmt.Sprintf("%s: the entry in %s for %s names a file that is gone", at, "itos-cc.yaml", change)
				}
			}
			fix = pruneFix
		case mutants.ExceptionExcluded:
			message = fmt.Sprintf("%s: the entry in %s for %s names a source that its exclude leaves out, which no command mutates", at, "itos-cc.yaml", change)
			fix = pruneFix
		case mutants.ExceptionMoved:
			message = fmt.Sprintf("%s: the entry in %s for %s names a file that is gone; its function is in %s now, where the entry still excepts the mutant",
				at, "itos-cc.yaml", change, newFile)
			fix = fmt.Sprintf("Change the entry's file in %s from %s to %s, where its function is now.", "itos-cc.yaml", e.File, e.NewFile)
		}
		problem := cli.NewProblem(cli.CodeNo, "mutation.exception-stale", message, fix)
		for key, value := range p.StaleSubject(rel, e) {
			problem = problem.With(key, value)
		}
		problem.Shown = true
		p.report(problem)
	}
}

func (p *Presentation) StaleSubject(rel string, e mutants.StaleException) map[string]any {
	subject := map[string]any{"file": rel, "function": e.Function, "column": e.Column,
		"original": e.Original, "replacement": e.Replacement, "why": e.Why}
	if e.Line != 0 {
		subject["line"] = e.Line
	}
	if e.Why == mutants.ExceptionMoved {
		subject["new_file"] = p.UI.Rel(sourcePath(p.Root, e.NewFile))
	}
	if e.Identity != "" {
		subject["identity"] = e.Identity
	}
	return subject
}

// repointFirst is fix, the fix of a stale entry, after the sentence that names
// identity, the command that re-points the entry with no mutation run; fix
// alone with no identity. An identity does not say the mutant survived, and the
// entry's reason was written for another version of the function, so the
// sentence asks for a read of it first.
func repointFirst(identity, fix string) string {
	if identity == "" {
		return fix
	}
	return "Read the function first, as the entry's reason was written for another version of it. If that reason still holds, run itos-cc mutation except '" + identity +
		"', which runs nothing and keeps the entry's reason unless you give another. " + fix
}

// FailedSelections reports each selection of listed tests in failed that
// reported does not hold yet as tests.selection-failed, showing its output
// in plain output, and adds it to reported. command is the one to run again.
func (p *Presentation) FailedSelections(failed []mutants.FailedSelection, reported map[string]bool, command string) {
	for _, f := range failed {
		key := strings.Join(slices.Sorted(slices.Values(f.IDs)), " ")
		if reported[key] {
			continue
		}
		reported[key] = true
		ids := strings.Join(f.IDs, " ")
		if !p.JSON {
			_, _ = fmt.Fprintf(p.UI.Stdout, "listed tests %s fail without any mutant\n%s\n", ids, Tail(f.Output, 20))
		}
		p.report(cli.NewProblem(cli.CodeNo, "tests.selection-failed",
			fmt.Sprintf("the listed tests %s fail without any mutant, so no mutant that would run them was judged: %s", ids, f.Command),
			fmt.Sprintf("Make them pass when they run alone, as that command runs them, then run %s again.", command)).
			With("ids", f.IDs).With("command", f.Command).With("exit_code", f.ExitCode))
	}
}

// reportedLines is how many lines of each end of a failing baseline's
// output its report gives.
const reportedLines = 20

// HeadAndTail is o, a failing baseline's output, as its report gives it
// (issue #47): whole, its trailing newlines dropped, when it holds no more
// than twice n lines, else its first n lines and its last n, with one
// line between them saying how many lines were left out, those its run
// did not keep among them. A cause printed first, as Vitest prints it,
// and the bulk after both show.
func HeadAndTail(o mutants.Output, n int) string {
	if !o.Cut {
		lines := strings.Split(strings.TrimRight(o.Text, "\n"), "\n")
		if len(lines) <= 2*n {
			return strings.Join(lines, "\n")
		}
		return leftOutBetween(lines[:n], len(lines)-2*n, lines[len(lines)-n:])
	}
	head := strings.Split(o.Text[:o.At], "\n")
	rest := strings.TrimRight(o.Text[o.At:], "\n")
	tail := strings.Split(rest, "\n")
	total := strings.Count(o.Text[:o.At], "\n") + o.LeftOut + strings.Count(rest, "\n") + 1
	head, tail = head[:min(n, len(head))], tail[max(0, len(tail)-n):]
	return leftOutBetween(head, max(0, total-len(head)-len(tail)), tail)
}

// leftOutBetween is head, a line saying left lines were left out, then
// tail.
func leftOutBetween(head []string, left int, tail []string) string {
	said := fmt.Sprintf("… %d lines left out …", left)
	if left == 1 {
		said = "… 1 line left out …"
	}
	return strings.Join(slices.Concat(head, []string{said}, tail), "\n")
}

// Tail is the last lines of s, its trailing newlines dropped.
func Tail(s string, lines int) string {
	parts := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(parts) > lines {
		parts = parts[len(parts)-lines:]
	}
	return strings.Join(parts, "\n")
}
