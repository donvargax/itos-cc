package domain

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strconv"
	"time"
)

// What a report's changes are: the merges of the line where it holds any,
// else each of its commits.
const (
	SampleMerges  = "merges"
	SampleCommits = "commits"
)

// Query is what a report is of: the changes committed in the Days before
// Now, and the files the overlap is measured again Without.
type Query struct {
	Days    int
	Now     time.Time
	Without []string
}

// Report is how the changes of a line overlap.
type Report struct {
	Revision string `json:"revision"`
	Commit   string `json:"commit"`
	Sample   string `json:"sample"`
	Since    string `json:"since"`
	// Changes is how many changes were measured, those that touched no
	// path among them.
	Changes int `json:"changes"`
	// Files are the files touched, the most changed first, and Pairs those
	// changed together, ties in lexical order.
	Files []File `json:"files"`
	Pairs []Pair `json:"pairs"`
	// Overlap is how often changes share a path, and OverlapWithout the
	// same of the same changes less the files Without.
	Overlap        Overlap  `json:"overlap"`
	Without        []string `json:"without"`
	OverlapWithout Overlap  `json:"overlap_without"`
}

// File is one file and the changes that touched it.
type File struct {
	Path    string  `json:"path"`
	Changes int     `json:"changes"`
	Share   float64 `json:"share"`
	Flags
}

// Pair is two files, in lexical order, and the changes that touched both.
type Pair struct {
	Files   [2]string `json:"files"`
	Changes int       `json:"changes"`
}

// Overlap is how many pairs of changes share a path, of all their pairs and
// of the adjacent ones, each pair counted once whatever it shares.
type Overlap struct {
	All      Measure `json:"all"`
	Adjacent Measure `json:"adjacent"`
}

// Measure is Overlapping pairs of changes of Of pairs, and their share, 0
// of none.
type Measure struct {
	Overlapping int     `json:"overlapping"`
	Of          int     `json:"of"`
	Share       float64 `json:"share"`
}

// Measured reads history and reports q's changes of its line.
func Measured(ctx context.Context, history History, q Query) (Report, error) {
	line, err := history.Line(ctx)
	if err != nil {
		return Report{}, err
	}
	report := Report{Revision: line.Revision, Commit: line.Head, Sample: SampleCommits, Since: strconv.Itoa(q.Days) + "d"}
	if slices.ContainsFunc(line.Commits, func(c Commit) bool { return c.Merge }) {
		report.Sample = SampleMerges
	}
	oldest := q.Now.AddDate(0, 0, -q.Days)
	var shas []string
	for _, c := range line.Commits {
		if !c.Committed.Before(oldest) && (c.Merge || report.Sample == SampleCommits) {
			shas = append(shas, c.SHA)
		}
	}
	paths, err := history.Paths(ctx, shas)
	if err != nil {
		return Report{}, err
	}
	changes := make([][]string, len(shas))
	for i, sha := range shas {
		changes[i] = slices.Compact(slices.Sorted(slices.Values(paths[sha])))
	}
	report.Changes = len(changes)
	report.Files, report.Pairs = touched(changes)
	report.Without = append([]string{}, slices.Compact(slices.Sorted(slices.Values(q.Without)))...)
	report.Overlap = overlap(changes, nil)
	report.OverlapWithout = overlap(changes, report.Without)
	return report, nil
}

// touched are the files and pairs of changes, each change's paths sorted
// and distinct.
func touched(changes [][]string) ([]File, []Pair) {
	files, pairs := map[string]int{}, map[[2]string]int{}
	for _, paths := range changes {
		for i, path := range paths {
			files[path]++
			for _, other := range paths[i+1:] {
				pairs[[2]string{path, other}]++
			}
		}
	}
	ranked := []File{}
	for _, path := range slices.Sorted(maps.Keys(files)) {
		ranked = append(ranked, File{Path: path, Changes: files[path], Share: share(files[path], len(changes)), Flags: FlagsOf(path)})
	}
	slices.SortStableFunc(ranked, func(a, b File) int { return cmp.Compare(b.Changes, a.Changes) })
	together := []Pair{}
	for _, pair := range slices.SortedFunc(maps.Keys(pairs), func(a, b [2]string) int { return slices.Compare(a[:], b[:]) }) {
		together = append(together, Pair{Files: pair, Changes: pairs[pair]})
	}
	slices.SortStableFunc(together, func(a, b Pair) int { return cmp.Compare(b.Changes, a.Changes) })
	return ranked, together
}

// overlap measures changes, their order the line's, less the paths without.
func overlap(changes [][]string, without []string) Overlap {
	kept := make([]map[string]bool, len(changes))
	for i, paths := range changes {
		kept[i] = map[string]bool{}
		for _, path := range paths {
			if !slices.Contains(without, path) {
				kept[i][path] = true
			}
		}
	}
	var all, adjacent Measure
	for i := range kept {
		for j := i + 1; j < len(kept); j++ {
			shared := 0
			for path := range kept[i] {
				if kept[j][path] {
					shared = 1
					break
				}
			}
			all.Of, all.Overlapping = all.Of+1, all.Overlapping+shared
			if j == i+1 {
				adjacent.Of, adjacent.Overlapping = adjacent.Of+1, adjacent.Overlapping+shared
			}
		}
	}
	all.Share, adjacent.Share = share(all.Overlapping, all.Of), share(adjacent.Overlapping, adjacent.Of)
	return Overlap{All: all, Adjacent: adjacent}
}

func share(part, of int) float64 {
	if of == 0 {
		return 0
	}
	return float64(part) / float64(of)
}
