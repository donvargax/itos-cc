// Package hot is the hot command, a slice named for it: its kong struct and
// Run are the UI, and its Handler the application. internal/slices/hot/domain
// measures the changes it reads through the domain's History port, whose Git
// adapter is internal/slices/hot/adapters/git; .metrics/hot.json goes through
// the snapshot store. It holds nothing to any rule, so nothing it measures
// fails it.
package hot

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/slices/hot/domain"
	"github.com/donvargax/itos-cc/internal/snapshot"
	"github.com/donvargax/itos-cc/internal/snapshot/port"
)

// Command is the hot command as cmd assembles it: its name, the line the
// top-level help lists it by, and a fresh command line for each parser.
var Command = cli.Declaration{
	Name: "hot",
	Help: "list the files the most changes touch and how often changes overlap",
	New:  func() any { return &CLI{} },
}

// snapshotName is where the report is written, under .metrics/.
const snapshotName = "hot.json"

// CLI is the hot command's command line.
type CLI struct {
	Since   string   `name:"since" default:"14d" placeholder:"DAYS" help:"measure the changes committed in this many days, such as 14d"`
	Without []string `name:"without" sep:"none" placeholder:"FILE" help:"measure the overlap again without this file, named from the repository's root; may be given again"`
	JSON    bool     `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
}

// Contract is what hot's help says beyond its flags.
func (CLI) Contract() cli.Contract {
	return cli.Contract{
		About: `
Reads the first-parent line of the local branch main, of HEAD where there is
no main, and reports the files the most changes touch, the files changed
together, and how often two changes share a file, of all their pairs and of
adjacent ones. A change is a merge of that line, or each commit where the line
holds no merge at all; its paths are those it changed against its first
parent, both of a rename included. The working tree is never read. It holds
nothing to any rule, so it only measures, and writes .metrics/hot.json.

A file is flagged by its path alone:
  test       a test file of its language, a .feature file, or one under
             test/, tests/, __tests__/ or testdata/
  generated  under generated/ or .metrics/, a name ending in .pb.go, _pb2.py,
             _gen.go, .gen.go, .gen.ts, .g.dart, .freezed.dart, .min.js or
             .min.css, or a tool's lock file
  vendored   under vendor/, node_modules/ or third_party/`,
		JSON: `"revision", "commit", "sample" ("merges" or "commits"), "since", "changes",
   "files": [{"path", "changes", "share", "test", "generated", "vendored"}],
   "pairs": [{"files": [a, b], "changes"}],
   "overlap": {"all": {"overlapping", "of", "share"}, "adjacent": {…}},
   "without": [path], "overlap_without": as "overlap"
   (.metrics/hot.json holds the same, with "version" 1 for "schema" and "ok")`,
		Rules: []string{
			"hot.no-git  the project is in no git repository",
		},
		Exits: []cli.Exit{
			{Code: 0, Meaning: "success, whatever the overlap"},
			{Code: cli.CodeUsage, Meaning: "a usage error: a bad flag or --since"},
			{Code: cli.CodeEnvironment, Meaning: "no git repository"},
		},
		Examples: []string{
			"itos-cc hot",
			"itos-cc hot --since 30d --without tasks/work-items.yaml",
			"itos-cc hot --json",
		},
	}
}

// Handler is the hot command's application: the history it reads, the store
// it writes its snapshot through and the clock its window ends at.
type Handler struct {
	History domain.History
	Store   port.Store
	Now     func() time.Time
}

// Ports are what the hot command reaches the world through, which cmd's
// adapters give it.
type Ports interface {
	HotHistory() domain.History
	SnapshotStore() port.Store
}

// NewHandler is the handler over p's history and store. It reads nothing.
func NewHandler(_ context.Context, p Ports) (Handler, error) {
	return Handler{History: p.HotHistory(), Store: p.SnapshotStore(), Now: time.Now}, nil
}

// recorded is .metrics/hot.json: the report, under the snapshots' version.
type recorded struct {
	Version int `json:"version"`
	domain.Report
}

// Handle measures the changes of the last days, again without the files
// without, and writes .metrics/hot.json.
func (h Handler) Handle(ctx context.Context, days int, without []string) (domain.Report, error) {
	report, err := domain.Measured(ctx, h.History, domain.Query{Days: days, Now: h.Now(), Without: without})
	if err != nil {
		return domain.Report{}, err
	}
	if failure := h.Store.Write(ctx, snapshotName, recorded{Version: snapshot.Version, Report: report}); failure != nil {
		return domain.Report{}, failure
	}
	return report, nil
}

var sinceDays = regexp.MustCompile(`^[0-9]+d$`)

// days is the number --since gives, a whole number of at least one day.
func days(since string) (int, *cli.Problem) {
	if sinceDays.MatchString(since) {
		if n, err := strconv.Atoi(strings.TrimSuffix(since, "d")); err == nil && n > 0 {
			return n, nil
		}
	}
	return 0, cli.NewProblem(cli.CodeUsage, "flags.value-invalid", fmt.Sprintf("--since needs a whole number of days such as 14d, and was given %q", since),
		"Give it one, such as --since 14d.").With("flag", "--since").With("value", since)
}

// Run measures what the command line asks and prints it, or reports why it
// could not, and returns the exit code the UI gives it.
func (c CLI) Run(ctx context.Context, ui *cli.UI, h Handler) int {
	n, problem := days(c.Since)
	if problem != nil {
		return ui.Emit(c.JSON, nil, []*cli.Problem{problem})
	}
	without := make([]string, len(c.Without))
	for i, path := range c.Without {
		without[i] = filepath.ToSlash(path)
	}
	report, err := h.Handle(ctx, n, without)
	if errors.Is(err, domain.ErrNoRepository) {
		return ui.Emit(c.JSON, nil, []*cli.Problem{cli.NewProblem(cli.CodeEnvironment, "hot.no-git",
			"the project is in no git repository, and hot reads its history", "Run it in a clone.")})
	}
	if err != nil {
		return ui.Emit(c.JSON, nil, ui.Problems(err))
	}
	if !c.JSON {
		_, _ = fmt.Fprint(ui.Stdout, text(report))
	}
	return ui.Emit(c.JSON, report, nil)
}

// text is the report a person reads, its numbers the --json object's.
func text(r domain.Report) string {
	var out strings.Builder
	noun := strings.TrimSuffix(r.Sample, "s")
	if r.Changes != 1 {
		noun = r.Sample
	}
	fmt.Fprintf(&out, "sample: %d %s on %s, last %s\n", r.Changes, noun, r.Revision, r.Since)
	out.WriteString("files (changes, share of changes):")
	if len(r.Files) == 0 {
		out.WriteString(" none")
	}
	out.WriteString("\n")
	for _, f := range r.Files {
		var flags []string
		for _, flag := range []struct {
			name string
			set  bool
		}{{"test", f.Test}, {"generated", f.Generated}, {"vendored", f.Vendored}} {
			if flag.set {
				flags = append(flags, flag.name)
			}
		}
		fmt.Fprintf(&out, "  %d  %6s  %s", f.Changes, percent(f.Share), f.Path)
		if len(flags) > 0 {
			fmt.Fprintf(&out, " [%s]", strings.Join(flags, ", "))
		}
		out.WriteString("\n")
	}
	out.WriteString("pairs (changes):")
	if len(r.Pairs) == 0 {
		out.WriteString(" none")
	}
	out.WriteString("\n")
	for _, p := range r.Pairs {
		fmt.Fprintf(&out, "  %d  %s + %s\n", p.Changes, p.Files[0], p.Files[1])
	}
	fmt.Fprintf(&out, "overlap: %s\n", overlap(r.Overlap))
	if len(r.Without) > 0 {
		fmt.Fprintf(&out, "without %s: %s\n", strings.Join(r.Without, ", "), overlap(r.OverlapWithout))
	}
	return out.String()
}

func overlap(o domain.Overlap) string {
	measure := func(m domain.Measure) string {
		return fmt.Sprintf("%d/%d (%s)", m.Overlapping, m.Of, percent(m.Share))
	}
	return fmt.Sprintf("all pairs %s, adjacent %s", measure(o.All), measure(o.Adjacent))
}

func percent(share float64) string { return fmt.Sprintf("%.1f%%", share*100) }
