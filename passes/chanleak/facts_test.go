// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package chanleak

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"golang.org/x/tools/go/cfg"

	"github.com/vietnamesekid/gomend/internal/flow"
)

// TestAssume checks what the value of one condition says about another one.
func TestAssume(t *testing.T) {
	const src = `package p

func f(a, b bool, n, m int, x any, s string, list []int, g func() bool) {
	if %s {
		return
	}
	if %s {
		return
	}
}
`
	for _, test := range []struct {
		x, y string
		want string // possible values of x and y together: T for true, F for false
	}{
		{"a", "a", "TT FF"},
		{"a", "!(a)", "TF FT"},
		{"a", "b", "TT TF FT FF"},
		{"a && b", "a", "TT FT FF"},
		{"a || b", "b", "TT TF FF"},
		{"!(a || b)", "a", "TF FT FF"},
		{"a && b", "a && b", "TT FF"},
		{"a", "a || b", "TT FT FF"},
		{"a && !a", "b", "FT FF"},
		{"a", "a && !a", "TF FF"},
		{"n == 1", "1 != n", "TF FT"},
		{"n == 1", "n == 2", "TF FT FF"},
		{"n != 1", "n == 2", "TT TF FF"},
		{"n == 1", "m == 1", "TT TF FT FF"},
		{"n < m", "m > n", "TT FF"},
		{"n < m", "n >= m", "TF FT"},
		{"n <= m", "m < n", "TF FT"},
		{"n < m", "m < n", "TT TF FT FF"},
		{"n < 2", "n == 2", "TT TF FT FF"},
		{"x == nil", "x == 1", "TF FT FF"},
		{"x == int8(1)", "x == int16(1)", "TF FT FF"},
		{"g()", "g()", "TT FF"},
		{"list[0] == 1", "list[0] == 1", "TT FF"},
		{"s[1:] == s", "s[:1] == s", "TT TF FT FF"},
		{"x == [1]int{1}", "x == [1]int{2}", "TT TF FT FF"},
		{"func() bool { return a }()", "func() bool { return b }()", "TT TF FT FF"},
		{"a == true", "a", "TT FF"},
		{"a != true", "a", "TF FT"},
		{"false == a", "a", "TF FT"},
		{"false != !a", "a", "TF FT"},
		{"(a && b) == true", "a", "TT FT FF"},
		{"x == true", "x == false", "TF FT FF"},
		{"1 < 2", "a", "TT TF"},
	} {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "p.go", fmt.Sprintf(src, test.x, test.y), 0)
		if err != nil {
			t.Fatal(err)
		}
		info := &types.Info{
			Types: make(map[ast.Expr]types.TypeAndValue),
			Defs:  make(map[*ast.Ident]types.Object),
			Uses:  make(map[*ast.Ident]types.Object),
		}
		if _, err := new(types.Config).Check("p", fset, []*ast.File{file}, info); err != nil {
			t.Fatal(err)
		}
		fn := file.Decls[0].(*ast.FuncDecl)
		graph := flow.New(cfg.New(fn.Body, func(*ast.CallExpr) bool { return true }))
		tr, ok := newTracker(info, fn, graph, nil)
		if !ok {
			t.Fatal("no tracker")
		}
		x, y := fn.Body.List[0].(*ast.IfStmt).Cond, fn.Body.List[1].(*ast.IfStmt).Cond
		got := ""
		for _, values := range []string{"TT", "TF", "FT", "FF"} {
			f, ok := tr.assume(x, values[0] == 'T', nil)
			if ok {
				_, ok = tr.assume(y, values[1] == 'T', f)
			}
			if ok {
				got += " " + values
			}
		}
		if got != " "+test.want {
			t.Errorf("%q, %q: got%s, want %s", test.x, test.y, got, test.want)
		}
	}
}
