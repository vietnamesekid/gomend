// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package flow

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io/fs"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/tools/go/cfg"
)

// parseFunc returns the body of a function that consists of the statements in
// src.
func parseFunc(t *testing.T, src string) (*token.FileSet, *ast.BlockStmt) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "a.go", "package p\n\nfunc _() {\n"+src+"\n}\n", parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	return fset, f.Decls[0].(*ast.FuncDecl).Body
}

// mayReturn reports whether a call may return. Only panic does not.
func mayReturn(call *ast.CallExpr) bool {
	id, ok := call.Fun.(*ast.Ident)
	return !ok || id.Name != "panic"
}

// text returns the source code of n on one line.
func text(fset *token.FileSet, n ast.Node) string {
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, n); err != nil {
		return err.Error()
	}
	return strings.Join(strings.Fields(buf.String()), " ")
}

// paths returns the paths through g, each as a list of what happens on it:
//
//   - x: the statement or expression x is evaluated
//   - x: true, x: false: the condition x is evaluated, with this result
//   - [x]: a select statement chooses the case with the communication x
//   - loop: the path reaches a block for the second time, and ends here
//   - stop: the path ends without a return statement
func paths(fset *token.FileSet, g *Graph) []string {
	var all []string
	onPath := make(map[*Block]bool)
	var walk func(b *Block, path []string)
	walk = func(b *Block, path []string) {
		if onPath[b] {
			all = append(all, strings.Join(append(path, "loop"), "; "))
			return
		}
		onPath[b] = true
		defer delete(onPath, b)

		if b.Comm != nil {
			path = append(path, "["+text(fset, b.Comm)+"]")
		}
		for _, n := range b.Nodes {
			path = append(path, text(fset, n))
		}
		if len(b.Succs) == 0 {
			if b.Return() == nil {
				path = append(path, "stop")
			}
			all = append(all, strings.Join(path, "; "))
			return
		}
		condition := false
		if len(b.Succs) == 2 && b.Succs[0].Comm == nil && len(b.Nodes) > 0 {
			_, condition = b.Nodes[len(b.Nodes)-1].(ast.Expr)
		}
		for i, succ := range b.Succs {
			next := slices.Clone(path)
			if condition {
				next[len(next)-1] += fmt.Sprintf(": %t", i == 0)
			}
			walk(succ, next)
		}
	}
	walk(g.Blocks[0], nil)
	return all
}

// TestNew checks the paths through the corrected graph of a function.
func TestNew(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []string
	}{
		// Statements other than select, which are as in go/cfg.
		{"empty function", ``, []string{"return"}},
		{"if", `if c { x() } else { y() }; z()`, []string{
			"c: true; x(); z(); return",
			"c: false; y(); z(); return",
		}},
		{"loop with a condition", `for c { x() }`, []string{
			"c: true; x(); loop",
			"c: false; return",
		}},
		{"loop that runs once", `for { ch <- x; return }`, []string{
			"ch <- x; return",
		}},
		{"endless loop", `for { x() }`, []string{"x(); loop"}},
		{"range", `for v := range ch { x(v) }`, []string{
			"ch; v; x(v); loop",
			"ch; v; return",
		}},
		{"switch with default first", `switch v { default: x(); case 1: y() }`, []string{
			"v; 1: true; y(); return",
			"v; 1: false; x(); return",
		}},
		{"goto", `x(); if c { goto end }; y(); end: z()`, []string{
			"x(); c: true; z(); return",
			"x(); c: false; y(); z(); return",
		}},
		{"unreachable code", `return; x()`, []string{"return"}},
		{"call that never returns", `if c { panic(1); x() }; y()`, []string{
			"c: true; panic(1); stop",
			"c: false; y(); return",
		}},

		// The choice between the cases of a select statement.
		{"one case", `select { case <-a: x() }; z()`, []string{
			"a; [<-a]; x(); z(); return",
		}},
		{"several cases", `select { case <-a: x(); case <-b: y(); case <-c: }; z()`, []string{
			"a; b; c; [<-a]; x(); z(); return",
			"a; b; c; [<-b]; y(); z(); return",
			"a; b; c; [<-c]; z(); return",
		}},
		{"send and receive", `select { case a <- v: x(); case <-b: y() }`, []string{
			"a; v; b; [a <- v]; x(); return",
			"a; v; b; [<-b]; y(); return",
		}},
		{"default only", `select { default: x() }; z()`, []string{
			"x(); z(); return",
		}},
		{"default first", `select { default: x(); case <-a: y(); case <-b: z() }`, []string{
			"a; b; [<-a]; y(); return",
			"a; b; [<-b]; z(); return",
			"a; b; x(); return",
		}},
		{"default in the middle", `select { case <-a: y(); default: x(); case <-b: z() }`, []string{
			"a; b; [<-a]; y(); return",
			"a; b; [<-b]; z(); return",
			"a; b; x(); return",
		}},
		{"default last", `select { case <-a: y(); case <-b: z(); default: x() }`, []string{
			"a; b; [<-a]; y(); return",
			"a; b; [<-b]; z(); return",
			"a; b; x(); return",
		}},
		{"empty default", `select { case <-a: x(); default: }; z()`, []string{
			"a; [<-a]; x(); z(); return",
			"a; z(); return",
		}},
		{"no cases", `x(); select {}; y()`, []string{"x(); stop"}},
		{"default that blocks forever", `select { case <-a: x(); default: select {} }`, []string{
			"a; [<-a]; x(); return",
			"a; stop",
		}},

		// What a communication evaluates, and when.
		{"define a variable", `select { case v := <-a: x(v) }`, []string{
			"a; [v := <-a]; v; x(v); return",
		}},
		{"assign two variables", `select { case v, ok = <-a: x() }`, []string{
			"a; [v, ok = <-a]; v; ok; x(); return",
		}},
		{"assign to an element", `select { case s[i()] = <-a: x(); case s[j()], m[k()] = <-b: }`, []string{
			"a; b; [s[i()] = <-a]; s[i()]; x(); return",
			"a; b; [s[j()], m[k()] = <-b]; s[j()]; m[k()]; return",
		}},
		{"operands with calls", `select { case <-f(): case g() <- h(1): case v := <-i(): x(v) }`, []string{
			"f(); g(); h(1); i(); [<-f()]; return",
			"f(); g(); h(1); i(); [g() <- h(1)]; return",
			"f(); g(); h(1); i(); [v := <-i()]; v; x(v); return",
		}},
		{"operands that receive", `select { case a <- <-b: case <-<-c: }`, []string{
			"a; <-b; <-c; [a <- <-b]; return",
			"a; <-b; <-c; [<-<-c]; return",
		}},
		{"parentheses", `select { case (<-a): case v := (<-(b)): x(v) }`, []string{
			"a; (b); [(<-a)]; return",
			"a; (b); [v := (<-(b))]; v; x(v); return",
		}},
		{"same channel twice", `select { case <-a: x(); case <-a: y() }`, []string{
			"a; a; [<-a]; x(); return",
			"a; a; [<-a]; y(); return",
		}},

		// Select statements next to other statements.
		{"nested in a case", `select { case <-a: select { case <-b: x(); default: y() }; case <-c: }; z()`, []string{
			"a; c; [<-a]; b; [<-b]; x(); z(); return",
			"a; c; [<-a]; b; y(); z(); return",
			"a; c; [<-c]; z(); return",
		}},
		{"nested in default", `select { case <-a: x(); default: select { case <-b: y() } }; z()`, []string{
			"a; [<-a]; x(); z(); return",
			"a; b; [<-b]; y(); z(); return",
		}},
		{"nested in default only", `select { default: select { case <-b: y() } }`, []string{
			"b; [<-b]; y(); return",
		}},
		{"one after another", `select { case <-a: }; select { case <-b: }`, []string{
			"a; [<-a]; b; [<-b]; return",
		}},
		{"case that returns", `select { case <-a: return; case <-b: x() }; z()`, []string{
			"a; b; [<-a]; return",
			"a; b; [<-b]; x(); z(); return",
		}},
		{"every case returns", `select { case <-a: return; case <-b: panic(1) }; z()`, []string{
			"a; b; [<-a]; return",
			"a; b; [<-b]; panic(1); stop",
		}},
		{"in a branch", `if c { select { case <-a: x() } }; z()`, []string{
			"c: true; a; [<-a]; x(); z(); return",
			"c: false; z(); return",
		}},
		{"unreachable", `return; select { case <-a: x() }`, []string{"return"}},
		{"break and continue", `for { select { case <-a: break; case <-b: continue; case <-c: x() }; y() }`, []string{
			"a; b; c; [<-a]; y(); loop",
			"a; b; c; [<-b]; loop",
			"a; b; c; [<-c]; x(); y(); loop",
		}},
		{"labels", `loop: for { select { case <-a: break loop; case <-b: continue loop; case <-c: goto end }; y() }; z(); end: w()`, []string{
			"a; b; c; [<-a]; z(); w(); return",
			"a; b; c; [<-b]; loop",
			"a; b; c; [<-c]; w(); return",
		}},
		{"labeled", `sel: select { case <-a: if c { break sel }; x(); case <-b: goto sel }; z()`, []string{
			"a; b; [<-a]; c: true; z(); return",
			"a; b; [<-a]; c: false; x(); z(); return",
			"a; b; [<-b]; loop",
		}},
		{"in a function literal", `go func() { select { case <-a: } }(); x()`, []string{
			"go func() { select { case <-a: } }(); x(); return",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fset, body := parseFunc(t, tt.src)
			g := cfg.New(body, mayReturn)
			got := New(g)
			if paths := paths(fset, got); !slices.Equal(paths, tt.want) {
				t.Errorf("paths of %s\ngot:\n\t%s\nwant:\n\t%s", tt.src, strings.Join(paths, "\n\t"), strings.Join(tt.want, "\n\t"))
			}
			if err := verify(body, false, g, got); err != nil {
				t.Error(err)
			}
		})
	}
}

// TestNewNil checks that the lack of a graph is not an error.
func TestNewNil(t *testing.T) {
	if got := New(nil); got != nil {
		t.Errorf("New(nil) = %v, want nil", got)
	}
}

// TestNewCopies checks that the original graph and the corrected one can be
// changed without an effect on each other.
func TestNewCopies(t *testing.T) {
	fset, body := parseFunc(t, `x(); select { case v, ok := <-a: y(v, ok); case <-b: }; if c { z() }`)
	g := cfg.New(body, mayReturn)
	before := g.Format(fset)
	for _, b := range New(g).Blocks {
		clear(b.Nodes)
		clear(b.Succs)
	}
	if after := g.Format(fset); after != before {
		t.Errorf("graph has changed from\n%s\nto\n%s", before, after)
	}
}

// TestSelectModel records how go/cfg models a select statement. If it fails
// after an update of golang.org/x/tools, check that New still corrects the
// graph, and only then change what is expected here.
func TestSelectModel(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			// The communications are in the block before the branch, a body
			// has only the first variable, and the last block is a dead end.
			"without default",
			`select { case v, ok := <-a: x(); case b <- w: y() }`,
			`0 Body: v, ok := <-a; b <- w; -> 2 3
1 SelectDone: return; ->
2 SelectCaseBody: v; x(); -> 1
3 SelectAfterCase: -> 4 5
4 SelectCaseBody: y(); -> 1
5 SelectAfterCase: ->
`,
		},
		{
			// The default case is in the block after the last case.
			"with default",
			`select { default: x(); case <-a: y() }`,
			`0 Body: <-a; -> 2 3
1 SelectDone: return; ->
2 SelectCaseBody: y(); -> 1
3 SelectAfterCase: x(); -> 1
`,
		},
		{
			"without cases",
			`select {}`,
			`0 Body: ->
1 SelectDone: ->
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fset, body := parseFunc(t, tt.src)
			var got strings.Builder
			for _, b := range cfg.New(body, mayReturn).Blocks {
				fmt.Fprintf(&got, "%d %s:", b.Index, b.Kind)
				for _, n := range b.Nodes {
					fmt.Fprintf(&got, " %s;", text(fset, n))
				}
				got.WriteString(" ->")
				for _, succ := range b.Succs {
					fmt.Fprintf(&got, " %d", succ.Index)
				}
				got.WriteString("\n")
			}
			if got.String() != tt.want {
				t.Errorf("golang.org/x/tools/go/cfg has changed how it models select; check that New is still correct\ngot:\n%s\nwant:\n%s", &got, tt.want)
			}
		})
	}
}

// TestOnCycle checks whether the call b() is on a cycle, with and without
// avoiding the block that calls avoid().
func TestOnCycle(t *testing.T) {
	tests := []struct {
		name     string
		src      string
		want     bool // avoiding nothing
		avoiding bool // avoiding the block with avoid()
	}{
		{"no loop", `avoid(); if c { b() }`, false, false},
		{"loop that runs once", `avoid(); for { b(); return }`, false, false},
		{"loop left by break", `avoid(); for { b(); break }`, false, false},
		{"after a loop", `for c { avoid() }; b()`, false, false},
		{"before a loop", `b(); for c { avoid() }`, false, false},
		{"self loop", `if c { avoid() }; for { b() }`, true, true},
		{"self loop that is avoided", `for { avoid(); b() }`, true, false},
		{"always through the avoided block", `for { avoid(); if c { b() } }`, true, false},
		{"sometimes through the avoided block", `for { if c { avoid() }; b() }`, true, true},
		{"avoided block outside the loop", `avoid(); for c { b() }`, true, true},
		{"inner loop", `for { avoid(); for c { b() } }`, true, true},
		{"inner loop that runs once", `for { avoid(); for { b(); break } }`, true, false},
		{"avoided block in an inner loop", `for { for c { avoid() }; b() }`, true, true},
		{"continue around the avoided block", `for c { b(); if d { continue }; avoid() }`, true, true},
		{"post statement", `for ; ; avoid() { b() }`, true, false},
		{"range", `for range s { avoid(); if c { b() } }`, true, false},
		{"goto", `again: b(); if c { avoid(); goto again }`, true, false},
		{"select in a loop", `for { select { case <-x: b(); case <-y: avoid() } }`, true, true},
		{"select case that returns", `for { select { case <-x: b(); return; case <-y: avoid() } }`, false, false},
		{"select with a labeled break", `loop: for { select { case <-x: b(); break loop; case <-y: avoid() } }`, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fset, body := parseFunc(t, tt.src)
			g := New(cfg.New(body, mayReturn))
			find := func(stmt string) *Block {
				t.Helper()
				for _, b := range g.Blocks {
					for _, n := range b.Nodes {
						if text(fset, n) == stmt {
							return b
						}
					}
				}
				t.Fatalf("no block contains %s", stmt)
				return nil
			}
			b, avoid := find("b()"), find("avoid()")
			if got := g.OnCycle(b, nil); got != tt.want {
				t.Errorf("OnCycle(b, nil) = %t, want %t", got, tt.want)
			}
			if got := g.OnCycle(b, avoid); got != tt.avoiding {
				t.Errorf("OnCycle(b, avoid) = %t, want %t", got, tt.avoiding)
			}
			if g.OnCycle(b, b) {
				t.Error("OnCycle(b, b) = true, want false")
			}
		})
	}
}

// TestInspect checks which identifiers are visited in a statement.
func TestInspect(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"no literal", `x = f(y)`, "x f y"},
		{"assigned", `x := func(p T) R { return hidden }; `, "x p T R"},
		{"called immediately", `x = func(p T) R { return hidden }(y)`, "x p T R y"},
		{"go statement", `go func(p T) { hidden() }(<-x)`, "p T x"},
		{"defer statement", `defer func() { hidden() }()`, ""},
		{"argument", `f(func() { hidden() }, x)`, "f x"},
		{"nested", `f(func() { hidden(func() { hidden() }) })`, "f"},
		{"other blocks", `if c { x() }`, "c x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, body := parseFunc(t, tt.src)
			var got []string
			depth := 0
			Inspect(body.List[0], func(n ast.Node) bool {
				if n == nil {
					depth--
					return false
				}
				depth++
				if id, ok := n.(*ast.Ident); ok {
					got = append(got, id.Name)
				}
				return true
			})
			if got := strings.Join(got, " "); got != tt.want {
				t.Errorf("visited %q, want %q", got, tt.want)
			}
			if depth != 0 {
				t.Errorf("after the walk, %d nodes were not followed by a call with nil", depth)
			}
		})
	}
}

// TestInspectSkip checks that nothing in a function literal is visited if the
// function returns false for the literal.
func TestInspectSkip(t *testing.T) {
	_, body := parseFunc(t, `f(func(p T) {}, x)`)
	var got []string
	Inspect(body.List[0], func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			got = append(got, id.Name)
		}
		_, ok := n.(*ast.FuncLit)
		return !ok
	})
	if want := []string{"f", "x"}; !slices.Equal(got, want) {
		t.Errorf("visited %q, want %q", got, want)
	}
}

// TestStandardLibrary checks the graph of every function in the standard
// library, for all platforms and including tests.
func TestStandardLibrary(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping the standard library in short mode")
	}
	out, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(strings.TrimSpace(string(out)), "src")

	dirs := make(map[string][]string) // names of the Go files in each directory
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && (d.Name() == "testdata" || path == filepath.Join(root, "cmd")):
			return filepath.SkipDir
		case !d.IsDir() && filepath.Ext(path) == ".go":
			dir := filepath.Dir(path)
			dirs[dir] = append(dirs[dir], path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	var funcs, selects atomic.Int64
	t.Cleanup(func() {
		t.Logf("checked %d functions and %d select statements", funcs.Load(), selects.Load())
		if funcs.Load() == 0 || selects.Load() == 0 {
			t.Error("the standard library has no functions or no select statements")
		}
	})
	for dir, files := range dirs {
		name, err := filepath.Rel(root, dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(filepath.ToSlash(name), func(t *testing.T) {
			t.Parallel()
			fset := token.NewFileSet()
			for _, file := range files {
				f, err := parser.ParseFile(fset, file, nil, parser.SkipObjectResolution)
				if err != nil {
					t.Fatal(err)
				}
				ast.Inspect(f, func(n ast.Node) bool {
					var typ *ast.FuncType
					var body *ast.BlockStmt
					switch n := n.(type) {
					case *ast.SelectStmt:
						selects.Add(1)
					case *ast.FuncDecl:
						typ, body = n.Type, n.Body
					case *ast.FuncLit:
						typ, body = n.Type, n.Body
					}
					if body != nil {
						funcs.Add(1)
						g := cfg.New(body, mayReturn)
						if err := verify(body, typ.Results != nil, g, New(g)); err != nil {
							t.Errorf("%s: %v", fset.Position(n.Pos()), err)
						}
					}
					return true
				})
			}
		})
	}
}

// verify checks that got is the corrected copy of g, the graph that go/cfg
// builds for a function with the given body. What it expects of select and
// return statements comes from the syntax tree.
func verify(body *ast.BlockStmt, hasResults bool, g *cfg.CFG, got *Graph) error {
	var (
		selects    []*ast.SelectStmt
		empty      int                              // number of select statements without cases
		impossible = make(map[ast.Stmt]bool)        // last cases of select statements without default
		commParts  = make(map[ast.Node]bool)        // communications and their direct operands
		returns    = make(map[*ast.ReturnStmt]bool) // explicit return statements
	)
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			returns[n] = true
		case *ast.SelectStmt:
			selects = append(selects, n)
			comms, hasDefault := cases(n)
			if len(n.Body.List) == 0 {
				empty++
			}
			if len(comms) > 0 && !hasDefault {
				impossible[comms[len(comms)-1]] = true
			}
			for _, clause := range comms {
				before, after := evaluated(clause.Comm)
				commParts[clause.Comm] = true
				for _, n := range append(before, after...) {
					commParts[n] = true
				}
			}
		}
		return true
	})

	// Apart from the communications, the graph is that of go/cfg without the
	// blocks that stand for "no case was chosen".
	same := map[*cfg.Block]*Block{g.Blocks[0]: got.Blocks[0]}
	origin := map[*Block]*cfg.Block{got.Blocks[0]: g.Blocks[0]}
	others := func(nodes []ast.Node) []ast.Node {
		return slices.DeleteFunc(slices.Clone(nodes), func(n ast.Node) bool { return commParts[n] })
	}
	for queue := []*cfg.Block{g.Blocks[0]}; len(queue) > 0; queue = queue[1:] {
		old := queue[0]
		b := same[old]
		if b.Kind != old.Kind || b.Stmt != old.Stmt {
			return fmt.Errorf("%v has kind %v or another statement", old, b.Kind)
		}
		if !slices.Equal(others(b.Nodes), others(old.Nodes)) {
			return fmt.Errorf("%v has other nodes", old)
		}
		var succs []*cfg.Block
		for _, succ := range old.Succs {
			if succ.Kind != cfg.KindSelectAfterCase || !impossible[succ.Stmt] {
				succs = append(succs, succ)
			}
		}
		if len(b.Succs) != len(succs) {
			return fmt.Errorf("%v has %d successors, want %d", old, len(b.Succs), len(succs))
		}
		for i, succ := range succs {
			if same[succ] == nil && origin[b.Succs[i]] == nil {
				same[succ], origin[b.Succs[i]] = b.Succs[i], succ
				queue = append(queue, succ)
			}
			if same[succ] != b.Succs[i] || origin[b.Succs[i]] != succ {
				return fmt.Errorf("successor %d of %v is another block", i, old)
			}
		}
	}

	// The graph lists each reachable block once, in the order of go/cfg.
	var want []*Block
	for _, old := range g.Blocks {
		if b := same[old]; b != nil {
			want = append(want, b)
		}
	}
	if !slices.Equal(got.Blocks, want) {
		return errors.New("Blocks does not consist of the reachable blocks in order")
	}

	// No communication is a node, and each operand is a node once.
	count := make(map[ast.Node]int)
	chosen := 0
	for _, b := range got.Blocks {
		if b.Comm != nil {
			chosen++
		}
		for _, n := range b.Nodes {
			count[n]++
		}
	}
	for _, sel := range selects {
		comms, hasDefault := cases(sel)
		if len(comms) == 0 {
			continue
		}
		var branch *Block // the block before the branch, if it is reachable
		for old, b := range same {
			if slices.Contains(old.Nodes, ast.Node(comms[0].Comm)) {
				branch = b
			}
		}
		times := 0
		if branch != nil {
			times = 1
			chosen -= len(comms)
		}
		var operands []ast.Node
		for _, clause := range comms {
			before, after := evaluated(clause.Comm)
			operands = append(operands, before...)
			if count[clause.Comm] != 0 {
				return errors.New("the communication of a select case is a node")
			}
			for _, n := range append(before, after...) {
				if count[n] != times {
					return fmt.Errorf("an operand of a select case occurs %d times, want %d", count[n], times)
				}
			}
		}
		if branch == nil {
			continue
		}
		if len(branch.Nodes) < len(operands) || !slices.Equal(branch.Nodes[len(branch.Nodes)-len(operands):], operands) {
			return fmt.Errorf("the block before a select branch does not end with the %d operands of the cases", len(operands))
		}

		// Every case can be chosen, and nothing else unless there is a default.
		b := branch
		for i, clause := range comms {
			if i > 0 {
				b = b.Succs[1]
				if len(b.Nodes) > 0 {
					return errors.New("something happens between the choices of a select statement")
				}
			}
			alternatives := 2
			if i == len(comms)-1 && !hasDefault {
				alternatives = 1
			}
			if len(b.Succs) != alternatives {
				return fmt.Errorf("case %d of a select statement is one of %d successors, want %d", i, len(b.Succs), alternatives)
			}
			if b.Succs[0].Comm != clause.Comm || b.Succs[0].Stmt != clause {
				return fmt.Errorf("case %d of a select statement is not the first successor", i)
			}
			if alternatives == 2 && b.Succs[1].Comm != nil {
				return fmt.Errorf("the alternative to case %d of a select statement has a communication", i)
			}
			_, after := evaluated(clause.Comm)
			if nodes := b.Succs[0].Nodes; len(nodes) < len(after) || !slices.Equal(nodes[:len(after)], after) {
				return fmt.Errorf("case %d of a select statement does not start with the variables", i)
			}
		}
	}
	if chosen != 0 {
		return fmt.Errorf("%d blocks have a communication that is not that of a reachable select case", chosen)
	}

	// A path ends with a return statement, a call that never returns, or a
	// select statement without cases.
	for _, b := range got.Blocks {
		ret := b.Return()
		if ret != nil {
			if len(b.Succs) > 0 {
				return errors.New("a block with a return statement has successors")
			}
			// The compiler rejects a function with results if the end of its
			// body can be reached.
			if !returns[ret] && (hasResults || ret.Return != body.Rbrace) {
				return errors.New("the end of the function can be reached")
			}
		}
		if len(b.Succs) > 0 || ret != nil {
			continue
		}
		if len(b.Nodes) > 0 {
			if stmt, ok := b.Nodes[len(b.Nodes)-1].(*ast.ExprStmt); ok {
				if call, ok := stmt.X.(*ast.CallExpr); ok && !mayReturn(call) {
					continue
				}
			}
		}
		if empty--; empty < 0 {
			return fmt.Errorf("a path ends in a block of kind %v for no reason", b.Kind)
		}
	}
	return nil
}

// cases returns the cases of a select statement other than default, and
// whether there is a default.
func cases(sel *ast.SelectStmt) (comms []*ast.CommClause, hasDefault bool) {
	for _, stmt := range sel.Body.List {
		if clause := stmt.(*ast.CommClause); clause.Comm != nil {
			comms = append(comms, clause)
		} else {
			hasDefault = true
		}
	}
	return comms, hasDefault
}

// evaluated returns the expressions that the communication of a select case
// evaluates before a case is chosen, and those that it evaluates after that.
func evaluated(comm ast.Stmt) (before, after []ast.Node) {
	switch comm := comm.(type) {
	case *ast.SendStmt:
		return []ast.Node{comm.Chan, comm.Value}, nil
	case *ast.AssignStmt:
		for _, lhs := range comm.Lhs {
			after = append(after, lhs)
		}
	}
	// The outermost receive is the first one in source order.
	ast.Inspect(comm, func(n ast.Node) bool {
		if slices.Contains(after, n) {
			return false
		}
		if recv, ok := n.(*ast.UnaryExpr); ok && recv.Op == token.ARROW && before == nil {
			before = []ast.Node{recv.X}
		}
		return before == nil
	})
	return before, after
}
