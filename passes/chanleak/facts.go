// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package chanleak

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"iter"
	"slices"
	"strings"

	"golang.org/x/tools/go/cfg"

	"github.com/vietnamesekid/gomend/internal/flow"
)

// This file finds out which conditions agree. The graph of this function has a
// path that starts the goroutine and returns 0, but no run of the function can
// take it:
//
//	if ok {
//		go func() { ch <- 1 }()
//	}
//	if ok {
//		return <-ch
//	}
//	return 0
//
// A fact is a condition whose value a path has decided, such as "ok is true"
// after the first branch. If the value of a later condition follows from the
// facts, the path goes on with that result only. These are the rules:
//
//   - Two conditions are the same if they have the same structure, and their
//     names refer to the same objects. "x != y" is the negation of "x == y",
//     "x > y" is "y < x", and so on.
//   - If "a && b" is true, or "a || b" is false, there is a fact for each
//     operand. Otherwise there is one for the whole condition.
//   - If x equals a constant, it does not equal another one. Here, nil counts as
//     a constant. "case v" in "switch x" is the condition "x == v".
//   - "x == true" is x, and "x != true" is its negation.
//   - An assignment to a variable ends the facts that mention it. If the new
//     value is a constant or nil, or the zero value because the declaration has
//     no other, there is a fact for it. This is not done if another function can
//     change the variable, as in "done := false; for !done { cond.Wait() }".
//
// Some conditions can change unseen, because they have a call, a field, an
// element, or a variable that another function can change. Two places are still
// taken to agree, as in most programs they do. But when a path comes back to the
// place that decided the fact, it decides again. Otherwise, the loop
// "for scanner.Scan() {}" would never end.
//
// The owner and its senders. A sequence of a sender comes with the facts that do
// not mention variables of the sender. If they contradict those of the owner
// when the sender starts, it does something else on this path. A sequence also
// has the facts about each value that it sends. In this example, there is no
// "send res" after an error was sent, so the owner may return:
//
//	go func() {
//		v, err := work()
//		errc <- err
//		if err == nil {
//			res <- v
//		}
//	}()
//	if err := <-errc; err != nil {
//		return err
//	}
//	<-res
//
// If a sender tests a captured variable that it assigns itself, or that the owner
// assigns after the go statement, it is not clear which value it sees. Such a
// component is not reported.
//
// Everything else is not understood, so the conditions are taken to be
// independent. The package documentation has a list of such cases.

// A fact says that a condition is true or false. The condition is "subject", or
// "subject == constant" if there is a constant.
type fact struct {
	subject  string // text that is equal for equal expressions
	constant string
	value    bool
	vars     []*types.Var // variables in the subject

	// If the condition can change unseen, place is where its value was
	// decided. It is not valid otherwise.
	place token.Pos

	// If copyOf is set, the fact is instead that the subject, a value that was
	// sent, is still equal to this other subject. Only the sender uses it.
	copyOf string
}

// A set of facts is sorted, and is not modified.
type facts []fact

// key returns a text that is equal for equal sets.
func (f facts) key() string {
	var b strings.Builder
	for _, g := range f {
		fmt.Fprintln(&b, g.subject, g.constant, g.value, g.place, g.copyOf)
	}
	return b.String()
}

// value returns the value of the condition of a, and whether it follows from f.
// It does not if a path has come back to the place that decided it.
func (f facts) value(a fact) (value, known bool) {
	for _, g := range f {
		switch {
		case g.subject != a.subject:
		case g.constant == a.constant:
			again := g.place.IsValid() && g.place == a.place
			return g.value, !again
		case g.value && g.constant != "" && a.constant != "":
			known = true // it equals the other constant
		}
	}
	return false, known
}

// with returns f with the fact a instead of one about the same condition.
func (f facts) with(a fact) facts {
	f = slices.DeleteFunc(slices.Clone(f), func(g fact) bool {
		return g.subject == a.subject && g.constant == a.constant
	})
	f = append(f, a)
	slices.SortFunc(f, func(g, h fact) int {
		return cmp.Or(cmp.Compare(g.subject, h.subject), cmp.Compare(g.constant, h.constant))
	})
	return f
}

// copy returns f with the facts about the subject from also for the subject to,
// which has the given variables.
func (f facts) copy(from, to string, vars []*types.Var) facts {
	for _, g := range f {
		if g.subject == from {
			f = f.with(fact{subject: to, constant: g.constant, value: g.value, vars: vars})
		}
	}
	return f
}

// end returns f without the facts that mention one of the variables that match.
// What is known about a value that was sent does not end with the variable that
// it came from.
func (f facts) end(match func(*types.Var) bool) facts {
	for _, g := range f {
		if g.copyOf != "" {
			f = f.copy(g.copyOf, g.subject, nil)
		}
	}
	return slices.DeleteFunc(slices.Clone(f), func(g fact) bool { return slices.ContainsFunc(g.vars, match) })
}

// join returns the facts of f and theirs together. The result is false if they
// contradict each other.
func (f facts) join(theirs facts) (facts, bool) {
	for _, g := range theirs {
		value, known := f.value(g)
		if known && value != g.value {
			return nil, false
		}
		if !known {
			f = f.with(g)
		}
	}
	return f, true
}

// A tracker finds the facts on the paths through the functions of a component. A
// nil tracker does not compare conditions, so there are no facts.
type tracker struct {
	info   *types.Info
	owner  ast.Node
	tags   map[ast.Stmt]ast.Expr // for each case of a switch that is not a type switch; may be nil
	writes []write
	shared map[*types.Var]bool // variables that several functions can change

	// asked counts what decides or asks about a subject: conditions, assignments
	// of known or received values, and sends. One alone is not worth a state.
	asked map[string]int
}

// A write is an assignment to a variable that was declared before.
type write struct {
	v  *types.Var
	x  *ast.Ident
	fn ast.Node // innermost function
}

// newTracker returns a tracker for an owner and its senders. The result is false
// if a sender tests a captured variable that is assigned while it runs.
func newTracker(info *types.Info, owner ast.Node, graph *flow.Graph, senders []*sender) (*tracker, bool) {
	t := &tracker{
		info:   info,
		owner:  owner,
		tags:   make(map[ast.Stmt]ast.Expr),
		shared: make(map[*types.Var]bool),
		asked:  make(map[string]int),
	}
	t.scan(owner)
	t.count(graph)
	for _, s := range senders {
		for v := range t.count(s.graph) {
			for _, w := range t.writes {
				if w.v == v && !inside(v, s.lit) &&
					(inside(w.x, s.lit) || w.fn == owner && w.x.Pos() > s.stmt.Pos()) {
					return nil, false
				}
			}
		}
	}
	return t, true
}

// scan finds the switch statements and the assignments in fn and in the
// functions nested in it.
func (t *tracker) scan(fn ast.Node) {
	ast.Inspect(fn, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			if n != fn {
				t.scan(n)
				return false
			}
		case *ast.SwitchStmt:
			for _, clause := range n.Body.List {
				t.tags[clause] = n.Tag
			}
		case *ast.SendStmt:
			if a, ok := t.describe(n.Value); ok {
				t.asked[a.subject]++ // the owner may ask about the value
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				t.shared[variable(t.info, n.X)] = true
			}
		}
		recv, _ := received(n).(*ast.UnaryExpr)
		for i, x := range targets(n) {
			_, known := t.assigned(n, i, x)
			if a, _ := t.describe(x); known || recv != nil && recv.Op == token.ARROW {
				t.asked[a.subject]++
			}
			if v := variable(t.info, x); v != nil {
				t.writes = append(t.writes, write{v, x, fn})
				if !inside(v, fn) {
					t.shared[v] = true
				}
			}
		}
		return true
	})
}

// count adds the conditions of g to t.asked. It returns their variables.
func (t *tracker) count(g *flow.Graph) map[*types.Var]bool {
	vars := make(map[*types.Var]bool)
	for _, b := range g.Blocks {
		var visit func(x ast.Expr)
		visit = func(x ast.Expr) {
			x, _ = t.normalize(x)
			if a, ok := t.atom(x); ok {
				t.asked[a.subject]++
				if g.OnCycle(b, nil) {
					t.asked[a.subject]++
				}
				for _, v := range a.vars {
					vars[v] = true
				}
			}
			if x, ok := x.(*ast.BinaryExpr); ok && (x.Op == token.LAND || x.Op == token.LOR) {
				visit(x.X)
				visit(x.Y)
			}
		}
		if x := t.condition(b); x != nil {
			visit(x)
		}
	}
	return vars
}

// targets returns the variables that n assigns to, each with its index on the
// left side.
func targets(n ast.Node) iter.Seq2[int, *ast.Ident] {
	var list []ast.Expr
	switch n := n.(type) {
	case *ast.AssignStmt:
		list = n.Lhs
	case *ast.IncDecStmt:
		list = []ast.Expr{n.X}
	case *ast.RangeStmt:
		list = []ast.Expr{n.Key, n.Value}
	case *ast.ValueSpec:
		for _, id := range n.Names {
			list = append(list, id)
		}
	}
	return func(yield func(int, *ast.Ident) bool) {
		for i, x := range list {
			if id, ok := ast.Unparen(x).(*ast.Ident); ok && id.Name != "_" && !yield(i, id) {
				return
			}
		}
	}
}

func inside(x interface{ Pos() token.Pos }, fn ast.Node) bool {
	return fn.Pos() <= x.Pos() && x.Pos() < fn.End()
}

// condition returns the condition at the end of b, or nil if there is none.
func (t *tracker) condition(b *flow.Block) ast.Expr {
	if len(b.Succs) != 2 {
		return nil
	}
	switch succ := b.Succs[0]; succ.Kind {
	case cfg.KindIfThen, cfg.KindForBody:
		return b.Nodes[len(b.Nodes)-1].(ast.Expr)
	case cfg.KindSwitchCaseBody:
		tag, ok := t.tags[succ.Stmt]
		if !ok {
			return nil // type switch
		}
		x := b.Nodes[len(b.Nodes)-1].(ast.Expr)
		if tag != nil {
			x = &ast.BinaryExpr{X: tag, Op: token.EQL, Y: x}
		}
		return x
	}
	return nil
}

// normalize returns a condition that says the same as x, or the opposite, and its
// value if x is true. It is not a negation or a comparison with a boolean
// constant, and a comparison has the operator == or <, with a constant last.
func (t *tracker) normalize(x ast.Expr) (ast.Expr, bool) {
	value := true
	for t.constant(x) == "" {
		x = ast.Unparen(x)
		if not, ok := x.(*ast.UnaryExpr); ok && not.Op == token.NOT {
			x, value = not.X, !value
			continue
		}
		b, ok := x.(*ast.BinaryExpr)
		if !ok {
			break
		}
		op, left, right := b.Op, ast.Unparen(b.X), ast.Unparen(b.Y)
		switch op {
		case token.NEQ:
			op, value = token.EQL, !value
		case token.GTR:
			op, left, right = token.LSS, right, left
		case token.LEQ:
			op, left, right, value = token.LSS, right, left, !value
		case token.GEQ:
			op, value = token.LSS, !value
		}
		if op == token.EQL && t.constant(left) != "" {
			left, right = right, left
		}
		c := t.info.Types[right].Value
		if c == nil || c.Kind() != constant.Bool || types.IsInterface(t.info.TypeOf(left)) {
			return &ast.BinaryExpr{X: left, Op: op, Y: right}, value
		}
		x, value = left, value == constant.BoolVal(c)
	}
	return x, value
}

// atom returns the fact that the normalized condition x is true. The result is
// false if x is not compared.
func (t *tracker) atom(x ast.Expr) (fact, bool) {
	if b, ok := x.(*ast.BinaryExpr); ok && b.Op == token.EQL && t.constant(b.Y) != "" {
		a, ok := t.describe(b.X)
		a.constant = t.constant(b.Y)
		return a, ok
	}
	return t.describe(x)
}

// constant returns a text for the value of x if it is constant or nil, and ""
// otherwise. In an interface, constants of different types are different.
func (t *tracker) constant(x ast.Expr) string {
	switch tv := t.info.Types[x]; {
	case tv.IsNil():
		return "nil"
	case tv.Value != nil:
		return tv.Type.String() + " " + tv.Value.ExactString()
	}
	return ""
}

// describe returns the fact that x is true. The result is false if x is not
// compared, because it receives or has a part that its text does not show.
func (t *tracker) describe(x ast.Expr) (fact, bool) {
	x = ast.Unparen(x)
	a, ok := fact{subject: types.ExprString(x), value: true}, true
	ast.Inspect(x, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			obj := t.info.ObjectOf(n)
			if obj != nil { // not blank
				a.subject += fmt.Sprint(" ", obj.Pos()) // another variable may have the same name
			}
			if v, ok := obj.(*types.Var); ok && !v.IsField() {
				a.vars = append(a.vars, v)
				if t.shared[v] || !inside(v, t.owner) {
					a.place = x.Pos()
				}
			}
		case *ast.CallExpr, *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr:
			a.place = x.Pos()
		case *ast.UnaryExpr:
			ok = ok && n.Op != token.ARROW
		case *ast.FuncLit, *ast.CompositeLit:
			ok = false
		}
		return true
	})
	return a, ok
}

// assume returns f with the facts that follow if x has the given value. The
// result is false if x cannot have it.
func (t *tracker) assume(x ast.Expr, value bool, f facts) (facts, bool) {
	x, same := t.normalize(x)
	value = value == same
	if v, known := evaluate(t.info, x); known {
		return f, v == value
	}
	a, _ := t.atom(x) // there are no facts about a condition that is not compared
	a.value = value
	if v, known := f.value(a); known {
		return f, v == a.value
	}
	if x, ok := x.(*ast.BinaryExpr); ok && (x.Op == token.LAND || x.Op == token.LOR) {
		left, okLeft := t.assume(x.X, value, f)
		if value == (x.Op == token.LAND) { // both operands have the value
			if !okLeft {
				return nil, false
			}
			return t.assume(x.Y, value, left)
		}
		if _, okRight := t.assume(x.Y, value, f); !okLeft && !okRight {
			return nil, false
		}
	}
	if t.asked[a.subject] > 1 {
		f = f.with(a)
	}
	return f, true
}

// A branch is a way in which a path can go on.
type branch struct {
	block *flow.Block
	facts facts
}

// branches returns the ways to go on at the end of b if f holds there.
func (t *tracker) branches(info *types.Info, b *flow.Block, f facts) []branch {
	var list []branch
	if t == nil || t.condition(b) == nil {
		for _, succ := range successors(info, b) {
			list = append(list, branch{succ, f})
		}
		return list
	}
	for i, value := range []bool{true, false} {
		if g, ok := t.assume(t.condition(b), value, f); ok {
			list = append(list, branch{b.Succs[i], g})
		}
	}
	return list
}

// enter returns what is known at the start of b if a path comes there with f.
func (t *tracker) enter(b *flow.Block, f facts) facts {
	if b.Kind == cfg.KindRangeBody || b.Kind == cfg.KindSwitchCaseBody {
		return t.after(b.Stmt, f) // a new iteration or case assigns to variables
	}
	return f
}

// after returns what is known after n if f holds before.
func (t *tracker) after(n ast.Node, f facts) facts {
	if t == nil {
		return f
	}
	// A case in a type switch has its own variable.
	f = f.end(func(v *types.Var) bool { return v == t.info.Implicits[n] })
	for i, x := range targets(n) {
		f = f.end(func(v *types.Var) bool { return v == t.info.ObjectOf(x) })
		if a, ok := t.assigned(n, i, x); ok && t.asked[a.subject] > 1 {
			f = f.with(a)
		}
	}
	return f
}

// assigned returns the fact that holds after the statement n has assigned to x,
// the target with index i. The result is false if the value is not known. That is
// also the case if another function can change x.
func (t *tracker) assigned(n ast.Node, i int, x *ast.Ident) (fact, bool) {
	var values []ast.Expr
	switch n := n.(type) {
	case *ast.AssignStmt:
		if n.Tok == token.ASSIGN || n.Tok == token.DEFINE {
			values = n.Rhs
		}
	case *ast.ValueSpec:
		if len(n.Values) == 0 {
			return t.zero(x)
		}
		values = n.Values
	}
	if i >= len(values) || t.constant(values[i]) == "" { // f() may return several values
		return fact{}, false
	}
	cond, value := t.normalize(&ast.BinaryExpr{X: x, Op: token.EQL, Y: values[i]})
	a, _ := t.atom(cond)
	a.value = value
	return a, !a.place.IsValid()
}

// zero returns the fact that the variable x has the zero value of its type. The
// result is false for a type parameter. If the type is a struct or an array, no
// condition asks about the fact.
func (t *tracker) zero(x *ast.Ident) (fact, bool) {
	a, _ := t.describe(x)
	typ := t.info.TypeOf(x)
	basic, _ := typ.Underlying().(*types.Basic)
	switch {
	case basic == nil:
		a.constant = "nil"
	case basic.Info()&types.IsBoolean != 0:
		a.value = false
	case basic.Info()&types.IsNumeric != 0:
		a.constant = typ.String() + " 0"
	case basic.Info()&types.IsString != 0:
		a.constant = typ.String() + ` ""`
	}
	_, generic := types.Unalias(typ).(*types.TypeParam)
	return a, !generic && !a.place.IsValid()
}

// sends returns what is known after the send statement n, which is the step st.
func (t *tracker) sends(n *ast.SendStmt, st *step, f facts) facts {
	if t == nil {
		return f
	}
	if t.info.Types[n.Value].IsNil() {
		return f.with(fact{subject: st.value, constant: "nil", value: true})
	}
	// A nil pointer that is sent as an interface is not nil any more.
	v := variable(t.info, n.Value)
	if v == nil || !types.Identical(v.Type(), elem(st.ch)) {
		return f
	}
	a, _ := t.describe(n.Value)
	return f.with(fact{subject: st.value, copyOf: a.subject, vars: a.vars})
}

func elem(ch *types.Var) types.Type { return ch.Type().Underlying().(*types.Chan).Elem() }

// outside returns the part of f that has a meaning outside the sender s.
func (t *tracker) outside(s *sender, f facts) facts {
	f = f.end(func(v *types.Var) bool { return inside(v, s.lit) })
	return slices.DeleteFunc(f, func(g fact) bool { return g.copyOf != "" })
}

// receives returns what is known after the statement n, if it is not nil, assigns
// the result of a receive. The value is that of the step st, or st is nil if the
// channel is closed.
func (t *tracker) receives(n ast.Node, st *step, f facts) facts {
	if t == nil || n == nil {
		return f
	}
	f = t.after(n, f)
	for i, x := range targets(n) {
		switch a, _ := t.describe(x); {
		case i == 1:
			f = f.with(fact{subject: a.subject, value: st != nil, vars: a.vars})
		case st != nil && types.Identical(t.info.TypeOf(x), elem(st.ch)):
			f = f.copy(st.value, a.subject, a.vars)
		}
	}
	return f
}
