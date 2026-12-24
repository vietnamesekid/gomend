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
	analysistest.Run(t, analysistest.TestData(), Analyzer, "basic", "basic/command", "correlated", "loops", "multisend", "twochannels")
}

// TestDiagnostic checks the parts of a diagnostic that depend on positions.
func TestDiagnostic(t *testing.T) {
	const src = `package p

func cond() bool

func returns() int {
	ch := make(chan int) // want "function can return at line 11 before the value"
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
	ch := make(chan int) // want "function can return at line 25 before the value"
	go func() { ch <- 1 }()
	if cond() {
		<-ch
	}
}

func firstInSource() int {
	ch := make(chan int) // want "function can return at line 34 before the value"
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

func secondSend() {
	ch := make(chan int) // want "function can return at line 56 before the value"
	go func() {
		ch <- 1
		ch <- 2
	}()
	<-ch
}

func eitherSend() {
	ch := make(chan int) // want "function can return at line 69 before the value"
	go func() {
		if cond() {
			goto last
		}
		ch <- 1
		return
	last:
		ch <- 2
	}()
}

func eitherSender() {
	ch := make(chan int) // want "function can return at line 80 before the value"
	go func() {
		if cond() {
			return
		}
		ch <- 1
	}()
	go func() { ch <- 2 }()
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
		"50:8 make(chan int)",
		"\t53:3 ch <- 2: the goroutine blocks here",
		"\t56:1: the function returns here",
		"59:8 make(chan int)",
		"\t64:3 ch <- 1: the goroutine blocks here",
		"\t69:1: the function returns here",
		"72:8 make(chan int)",
		"\t77:3 ch <- 1: the goroutine blocks here",
		"\t80:1: the function returns here",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestLimits checks code that just meets a limit of the analyzer, and code that
// just exceeds it.
func TestLimits(t *testing.T) {
	// sequences returns a sender with n sequences: one is empty, and the others
	// have four sends each. Two senders with different ids are independent.
	sequences := func(n, id int) string {
		var b strings.Builder
		fmt.Fprintf(&b, "\tgo func() {\n\t\tswitch number(%d) {\n", id)
		for i := range n - 1 {
			fmt.Fprintf(&b, "\t\tcase %d:\n", i)
			for bit := range 4 {
				fmt.Fprintf(&b, "\t\t\t%c <- 1\n", "ab"[i>>bit&1])
			}
		}
		b.WriteString("\t\t}\n\t}()\n")
		return b.String()
	}
	sends := func(n int) string {
		return "\tgo func() {\n" + strings.Repeat("\t\ta <- 1\n", n) + "\t}()\n\tgo func() { b <- 1 }()\n"
	}
	// deferred returns a sender that never ends, and so has only one sequence.
	// It can defer the closes of n channels, in 2^(n-1) ways if those that are
	// the beginning of another do not count.
	deferred := func(n int) string {
		var channels, sends, closes strings.Builder
		for i := range n {
			fmt.Fprintf(&channels, "\tc%d := make(chan int)\n", i)
			fmt.Fprintf(&sends, "\t\tc%d <- 1\n", i)
			fmt.Fprintf(&closes, "\t\tif <-other {\n\t\t\tdefer close(c%d)\n\t\t}\n", i)
		}
		return channels.String() + "\tgo func() {\n\t\ta <- 1\n\t\tb <- 1\n" + sends.String() + closes.String() + "\t\tfor {\n\t\t}\n\t}()\n\tif cond() {\n\t\treturn\n\t}\n\t<-a\n"
	}
	// The channels a and b are judged separately in these functions. The walk
	// has two states for the events of the channel, one for the end of the first
	// block, and two for each branch. It starts again for each sequence. A
	// condition with a receive never agrees with another one.
	const oneSequence = "\tgo func() { a <- 1 }()\n\tgo func() { b <- 1 }()\n"
	const twoSequences = "\tgo func() {\n\t\tif cond() {\n\t\t\ta <- 1\n\t\t}\n\t}()\n\tgo func() { b <- 1 }()\n"
	branches := func(n int) string { return strings.Repeat("\tif <-other {\n\t\tuse()\n\t}\n", n) }
	// correlated has n conditions that all matter again later, so there are 2^n
	// states between the two parts.
	correlated := func(n int) string {
		var part strings.Builder
		for i := range n {
			fmt.Fprintf(&part, "\tif bits[%d] {\n\t\tuse()\n\t}\n", i)
		}
		return strings.Repeat(part.String(), 2)
	}
	// independent has n conditions that each matter only once.
	independent := func(n int) string {
		return strings.Replace(correlated(n), correlated(n)[:len(correlated(n))/2], "", 1)
	}
	// inSender returns a sender that first executes the statements.
	inSender := func(stmts string) string {
		return "\tgo func() {\n" + stmts + "\t\ta <- 1\n\t\tb <- 1\n\t}()\n"
	}

	var src strings.Builder
	src.WriteString("package p\n\nfunc cond() bool\nfunc number(int) int\nfunc use()\n\nvar other chan bool\nvar bits []bool\n")
	for _, test := range []struct {
		name string
		body string
		want string // channels that are reported, of a and b
	}{
		{"okSixteenSequences", sequences(16, 1), "ab"},
		{"tooManySequences", sequences(17, 1), ""},
		{"farTooManySequences", "\tgo func() {\n" + strings.Repeat("\t\tif <-other {\n\t\t\ta <- 1\n\t\t} else {\n\t\t\tb <- 1\n\t\t}\n", 40) + "\t}()\n", ""},
		{"eightSends", sends(8), "ab"},
		{"tooManySends", sends(9), "b"},
		{"combinations", sequences(4, 1) + sequences(16, 2), "ab"},
		{"tooManyCombinations", sequences(5, 1) + sequences(13, 2), ""},
		{"deferred", deferred(5), "ab"},
		{"tooManyDeferred", deferred(6), ""},
		{"states", oneSequence + branches(4998), "ab"},
		{"tooManyStates", oneSequence + branches(4999), ""},
		{"statesOfTwoSequences", twoSequences + branches(2498), "ab"},
		{"tooManyStatesOfTwoSequences", twoSequences + branches(2499), "b"},
		{"correlated", oneSequence + correlated(8), "ab"},
		{"tooManyCorrelated", oneSequence + correlated(12), ""},
		{"independent", oneSequence + independent(20), "ab"},
		{"statesInSender", inSender("\t\tbits := bits\n" + correlated(8)), "a"},
		{"tooManyStatesInSender", inSender("\t\tbits := bits\n" + correlated(12)), ""},
		{"sequencesWithFacts", inSender(correlated(3)), "a"},
		{"tooManySequencesWithFacts", inSender(correlated(5)), ""},
	} {
		fmt.Fprintf(&src, "\nfunc %s() {\n", test.name)
		for _, ch := range []string{"a", "b"} {
			fmt.Fprintf(&src, "\t%s := make(chan int)", ch)
			if strings.Contains(test.want, ch) {
				fmt.Fprintf(&src, " // want \"sending to %s: function can return\"", ch)
			}
			src.WriteString("\n")
		}
		_, _ = src.WriteString(test.body + "}\n")
	}
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{"p/p.go": src.String()})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	analysistest.Run(t, dir, Analyzer, "p")
}
