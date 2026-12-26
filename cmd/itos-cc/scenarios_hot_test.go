package main

import (
	"context"
	"maps"
	"slices"
	"time"

	hotdomain "github.com/donvargax/itos-cc/internal/slices/hot/domain"
	hotporttest "github.com/donvargax/itos-cc/internal/slices/hot/domain/porttest"
	mutantstest "github.com/donvargax/itos-cc/internal/slices/mutation/domain/porttest"
)

// memoryTouched is hot's History over the in-process driver's fixture
// repository: main's first-parent line, else HEAD's, and the paths that
// differ between each commit and its first parent. The fixture keeps no
// dates, so every commit is made now.
func memoryTouched(history mutantstest.History) hotporttest.History {
	repository := history.Repository
	if repository == nil {
		return hotporttest.History{Err: hotdomain.ErrNoRepository}
	}
	line := hotdomain.Line{Revision: "HEAD"}
	if repository.Branches["main"] && repository.Refs["main"] != "" {
		line.Revision, line.Head = "main", repository.Refs["main"]
	} else if head, failure := history.Head(context.Background()); failure == nil {
		line.Head = head
	}
	changed := map[string][]string{}
	for id := line.Head; id != ""; {
		commit := repository.Commits[id]
		var before map[string]string
		parent := ""
		if len(commit.Parents) > 0 {
			parent = commit.Parents[0]
			before = repository.Commits[parent].Files
		}
		all := map[string]bool{}
		for path := range maps.Keys(before) {
			all[path] = true
		}
		for path := range maps.Keys(commit.Files) {
			all[path] = true
		}
		for _, path := range slices.Sorted(maps.Keys(all)) {
			old, was := before[path]
			now, is := commit.Files[path]
			if was != is || old != now {
				changed[id] = append(changed[id], path)
			}
		}
		line.Commits = append(line.Commits, hotdomain.Commit{SHA: id, Committed: time.Now(), Merge: len(commit.Parents) > 1})
		id = parent
	}
	return hotporttest.History{Given: line, Changed: changed}
}
