// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package chanleak

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/vietnamesekid/gomend/internal/flow"
)

// candidates reports what collect finds, at the make call of each candidate. A
// message has the name of the channel and, for each sender, the channels that
// it sends on or closes:
//
//	res: sender of errc, res; sender of res; length used
//
// Every channel without such a message is thereby shown not to be a candidate.
var candidates = &analysis.Analyzer{
	Name:     "candidates",
	Doc:      "report the channels that collect accepts",
	Requires: Analyzer.Requires,
	Run: func(pass *analysis.Pass) (any, error) {
		list := collect(pass)
		if err := checkCandidates(list); err != nil {
			return nil, err
		}
		for _, cand := range list {
			var parts []string
			for _, s := range cand.senders {
				var names []string
				for _, ch := range s.channels {
					names = append(names, ch.Name())
				}
				parts = append(parts, "sender of "+strings.Join(names, ", "))
			}
			if cand.lengthUsed {
				parts = append(parts, "length used")
			}
			pass.Reportf(cand.make.Pos(), "%s: %s", cand.ch.Name(), strings.Join(parts, "; "))
		}
		return nil, nil
	},
}

// checkCandidates checks what a message does not show: the order, the graphs,
// and that candidates share the data of the functions they have in common.
func checkCandidates(list []*candidate) error {
	if !slices.IsSortedFunc(list, func(a, b *candidate) int { return int(a.make.Pos() - b.make.Pos()) }) {
		return errors.New("candidates are not in source order")
	}
	graphs := make(map[ast.Node]*flow.Graph)
	senders := make(map[*ast.GoStmt]*sender)
	for _, cand := range list {
		if g, ok := graphs[cand.owner]; ok && g != cand.graph {
			return errors.New("two graphs for one owner")
		}
		graphs[cand.owner] = cand.graph
		for _, s := range cand.senders {
			if old, ok := senders[s.stmt]; ok && old != s {
				return errors.New("two senders for one go statement")
			}
			senders[s.stmt] = s
			if ast.Unparen(s.stmt.Call.Fun) != ast.Expr(s.lit) {
				return errors.New("go statement does not start the literal")
			}
			if findBlock(cand.graph, s.stmt) == nil {
				return errors.New("go statement is not in the graph of the owner")
			}
			if s.graph == nil {
				return errors.New("sender without a graph")
			}
			if !slices.Contains(s.channels, cand.ch) {
				return errors.New("candidate is not in the group of its sender")
			}
		}
	}
	return nil
}

func TestCollect(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), candidates, "escape", "silent", "silent/command")
}

// TestNoGraph checks an owner that has a body but no control-flow graph. The
// ctrlflow analyzer treats some functions of well-known packages specially, so
// the package must have the path of one of them.
func TestNoGraph(t *testing.T) {
	const body = "() {\n" +
		"\tch := make(chan int)%s\n" +
		"\tgo func() { ch <- 1 }()\n" +
		"\t<-ch\n" +
		"}\n"
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"k8s.io/klog/klog.go": "package klog\n\n" +
			"func Exit" + strings.Replace(body, "%s", "", 1) + "\n" +
			"func Info" + strings.Replace(body, "%s", ` // want "^ch: sender of ch$"`, 1),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	analysistest.Run(t, dir, candidates, "k8s.io/klog")
}

func TestAnalyzer(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), Analyzer, "basic", "basic/command")
}

// TestDiagnostic checks the parts of a diagnostic that depend on positions.
func TestDiagnostic(t *testing.T) {
	const src = `package p

func cond() bool

func returns() int {
	ch := make(chan int) // want "function can return at line 11 without"
	go func() {
		ch <- 1
	}()
	if cond() {
		return 1
	}
	if cond() {
		return 2
	}
	return <-ch
}

func ends() {
	ch := make(chan int) // want "function can return at line 25 without"
	go func() { ch <- 1 }()
	if cond() {
		<-ch
	}
}

func firstInSource() int {
	ch := make(chan int) // want "function can return at line 34 without"
	go func() { ch <- 1 }()
	if cond() {
		goto last
	}
first:
	return 1
last:
	if cond() {
		goto first
	}
	return 2
}

func replaced() {
	for {
		ch := make(chan int) // want "replaced"
		go func() { ch <- 1 }()
	}
}
`
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{"p/p.go": src})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()

	var got []string
	for _, r := range analysistest.Run(t, dir, Analyzer, "p") {
		text := func(pos, end token.Pos) string {
			p := r.Pass.Fset.Position(pos)
			if !end.IsValid() {
				return fmt.Sprintf("%d:%d", p.Line, p.Column)
			}
			return fmt.Sprintf("%d:%d %s", p.Line, p.Column, src[p.Offset:r.Pass.Fset.Position(end).Offset])
		}
		for _, d := range r.Diagnostics {
			if d.Category != "report" || len(d.SuggestedFixes) > 0 {
				t.Errorf("%s: category %q and %d fixes, want report and none", text(d.Pos, d.End), d.Category, len(d.SuggestedFixes))
			}
			got = append(got, text(d.Pos, d.End))
			for _, rel := range d.Related {
				got = append(got, "\t"+text(rel.Pos, rel.End)+": "+rel.Message)
			}
		}
	}
	want := []string{
		"6:8 make(chan int)",
		"\t8:3 ch <- 1: the goroutine blocks here",
		"\t11:3: the function returns here",
		"20:8 make(chan int)",
		"\t21:14 ch <- 1: the goroutine blocks here",
		"\t25:1: the function returns here",
		"28:8 make(chan int)",
		"\t29:14 ch <- 1: the goroutine blocks here",
		"\t34:2: the function returns here",
		"44:9 make(chan int)",
		"\t45:15 ch <- 1: the goroutine blocks here",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
