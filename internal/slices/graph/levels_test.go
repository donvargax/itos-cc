package graph

import (
	"errors"
	"strings"
	"testing"

	"github.com/donvargax/itos-cc/internal/cli"
)

func TestParseLevelsRefusesALevelWithoutNameOrPaths(t *testing.T) {
	for text, key := range map[string]string{
		"graph: {levels: [{paths: [a/**]}]}":                     "graph.levels[0]",
		"graph: {levels: [{name: a, paths: [a/**]}, {name: b}]}": "graph.levels[1]",
		"graph: {levels: [{name: a, paths: [\"a/[x\"]}]}":        "graph.levels[0].paths[0]",
	} {
		_, err := ParseLevels([]byte(text))
		var p *cli.Problem
		if !errors.As(err, &p) || p.Rule != "config.invalid" || !strings.Contains(p.Message, key) {
			t.Errorf("%s: got %v, want config.invalid at %s", text, err, key)
		}
	}
}

func TestMarkAgainstMarksOnlyHigherToLower(t *testing.T) {
	levels, err := ParseLevels([]byte("graph: {levels: [{name: domain, paths: ['d/**']}, {name: adapters, paths: ['a/**']}]}"))
	if err != nil {
		t.Fatal(err)
	}
	g := &Graph{
		Nodes: []*Node{
			{ID: "r/d", Kind: "module", Files: []string{"d/x.go"}},
			{ID: "r/a", Kind: "module", Files: []string{"a/x.go"}},
			{ID: "r/u", Kind: "module", Files: []string{"u/x.go"}},
		},
		Edges: []Edge{{From: "r/d", To: "r/a"}, {From: "r/a", To: "r/d"}, {From: "r/d", To: "r/u"}, {From: "r/d", To: "r/d"}},
	}
	markAgainst(g, levels)
	if m := g.Edges[0].AgainstLevels; m == nil || m.From != "domain" || m.To != "adapters" {
		t.Errorf("upward edge mark = %+v", m)
	}
	for i := 1; i < 4; i++ {
		if g.Edges[i].AgainstLevels != nil {
			t.Errorf("edge %d marked %+v", i, g.Edges[i].AgainstLevels)
		}
	}
}
