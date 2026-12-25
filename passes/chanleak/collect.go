// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package chanleak

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/ctrlflow"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/edge"
	"golang.org/x/tools/go/ast/inspector"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/vietnamesekid/gomend/internal/flow"
)

// This file finds the channels that can be analyzed completely, the candidates.
// To claim that a goroutine blocks forever, the analyzer must know every send
// and every receive. If any use of a channel could hide one, the channel is
// given up without a report: a missed problem is better than a false one.
//
// The function that creates the channel is its owner. A sender is a function
// literal that a go statement in the owner starts, and that sends on the
// channel or closes it. A candidate meets all of these conditions:
//
//   - It is a local variable defined by "ch := make(chan T)" or
//     "var ch = make(chan T)". The size may also be the literal 0. Another
//     size gives the channel a buffer, or is a constant that someone may have
//     chosen on purpose. The type must be known, which excludes type
//     parameters, and must allow receiving. A declaration with a type, as in
//     "var ch chan<- int = make(chan int)", is given up for simplicity.
//   - A sender sends on it. Goroutines that are started in another way, such as
//     by a call to sync.WaitGroup.Go, are not understood.
//   - The owner is not the main function of a program. When that returns, the
//     program ends, and all goroutines with it.
//   - Every use of the variable is one of the following. Any other use may
//     give the channel to code that sends, receives or closes unseen.
//
// The allowed uses are:
//
//   - A send in a sender. The owner itself would block there, and it is not
//     known when, or whether, a further nested function runs.
//   - A receive in the owner, as an expression, in a select statement or by a
//     range loop. A receive in a nested function may happen at any time, or
//     never.
//   - close(ch) or defer close(ch) in a sender. After a close, receives no
//     longer wait for a send, so it must be known when it happens.
//   - len(ch) and cap(ch) anywhere. They have no effect on the channel.
//
// The number of sends must be known too. A channel is given up if
//
//   - a send is in a select statement with another case or a default, because
//     the sender may not need the receive;
//   - a send can be repeated in one run of the sender;
//   - a send or the start of a sender has no place in the control-flow graph,
//     because it is unreachable or because the function has no graph.
//
// Finally, a sender must not send on or close a channel that is not a candidate
// itself. The owner may use that channel to find out what the sender did. Here
// it is correct not to receive from res after an error, but if errc is given
// up, for example because it has a buffer, the analyzer cannot know that:
//
//	go func() {
//		v, err := work()
//		if err != nil {
//			errc <- err
//			return
//		}
//		res <- v
//	}()
//
// For the same reason, a sender must not let other code use a channel, because
// that code may send on it. With "fail(errc, err)" instead of "errc <- err", the
// send is hidden, but the owner still learns of the error. A sender, with the
// functions nested in it, is therefore given up if it uses any channel for
// something other than a send, a receive, close, len or cap. That includes
// fields, results of calls and new channels, but not channels that can only be
// received from, such as ctx.Done(). The arguments of the go statement are
// evaluated by the owner, so they do not count.
//
// This has a limit: the analyzer does not look into the functions that a sender
// calls, so a send in a method, as in "s.fail(err)", is not seen.

// A candidate is a channel of which every use is understood.
type candidate struct {
	ch         *types.Var    // variable that holds the channel
	make       *ast.CallExpr // call that creates the channel
	owner      ast.Node      // *ast.FuncDecl or *ast.FuncLit that contains the call
	graph      *flow.Graph   // graph of the owner
	lengthUsed bool          // whether len(ch) or cap(ch) is used
	senders    []*sender     // in source order; at least one
}

// A sender is a goroutine that sends on candidates or closes them. Channels that
// have a sender in common point to the same one.
type sender struct {
	stmt     *ast.GoStmt  // statement in the owner that starts the goroutine
	lit      *ast.FuncLit // function that the goroutine runs
	graph    *flow.Graph  // graph of lit
	channels []*types.Var // channels that lit sends on or closes, in order of first use; all are candidates
}

// collect returns the candidates of a package in source order.
func collect(pass *analysis.Pass) []*candidate {
	c := &collector{
		info:    pass.TypesInfo,
		cfgs:    pass.ResultOf[ctrlflow.Analyzer].(*ctrlflow.CFGs),
		graphs:  make(map[ast.Node]*flow.Graph),
		senders: make(map[*ast.GoStmt]*sender),
	}
	var cands []*candidate
	root := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector).Root()
	for call := range root.Preorder((*ast.CallExpr)(nil)) {
		if ch := c.definedBy(call); ch != nil {
			if cand := c.candidate(ch, call); cand != nil {
				cands = append(cands, cand)
			}
		}
	}
	return pruneGroups(cands)
}

// pruneGroups removes the candidates with a sender that sends on or closes a
// channel that is not in the list. Each removal can cause others.
func pruneGroups(cands []*candidate) []*candidate {
	known := make(map[*types.Var]bool)
	for _, cand := range cands {
		known[cand.ch] = true
	}
	unknown := func(ch *types.Var) bool { return !known[ch] }
	incomplete := func(s *sender) bool { return slices.ContainsFunc(s.channels, unknown) }
	for {
		n := len(cands)
		cands = slices.DeleteFunc(cands, func(cand *candidate) bool {
			if slices.ContainsFunc(cand.senders, incomplete) {
				delete(known, cand.ch)
				return true
			}
			return false
		})
		if len(cands) == n {
			return cands
		}
	}
}

// A collector finds the candidates of one package.
type collector struct {
	info    *types.Info
	cfgs    *ctrlflow.CFGs
	graphs  map[ast.Node]*flow.Graph // by *ast.FuncDecl or *ast.FuncLit
	senders map[*ast.GoStmt]*sender  // nil if the goroutine is not understood
}

// definedBy returns the variable that is defined with the value of call, if
// call creates an unbuffered channel, and nil otherwise.
func (c *collector) definedBy(call inspector.Cursor) *types.Var {
	n := call.Node().(*ast.CallExpr)
	if c.builtin(n) != "make" {
		return nil
	}
	// The underlying type of a type parameter is an interface.
	if t, ok := c.info.TypeOf(n).Underlying().(*types.Chan); !ok || t.Dir() != types.SendRecv {
		return nil
	}
	if len(n.Args) > 1 {
		if size, ok := n.Args[1].(*ast.BasicLit); !ok || size.Value != "0" {
			return nil
		}
	}

	var id *ast.Ident
	value := call.UnparenEnclosing()
	switch kind, i := value.ParentEdge(); kind {
	case edge.AssignStmt_Rhs:
		id, _ = value.Parent().Node().(*ast.AssignStmt).Lhs[i].(*ast.Ident)
	case edge.ValueSpec_Values:
		if spec := value.Parent().Node().(*ast.ValueSpec); spec.Type == nil {
			id = spec.Names[i]
		}
	}
	// An assignment to an existing variable is a use of it, not a definition,
	// even if the statement defines others.
	ch, _ := c.info.Defs[id].(*types.Var)
	return ch
}

// candidate returns the candidate for a channel that is created by call, or nil
// if a use of ch is not allowed. It does not check the other channels of the
// senders.
func (c *collector) candidate(ch *types.Var, call inspector.Cursor) *candidate {
	owner, ok := enclosingFunc(call)
	if !ok {
		return nil // package-level variable
	}
	if decl, ok := owner.Node().(*ast.FuncDecl); ok && decl.Recv == nil && decl.Name.Name == "main" && ch.Pkg().Name() == "main" {
		return nil
	}
	cand := &candidate{
		ch:    ch,
		make:  call.Node().(*ast.CallExpr),
		owner: owner.Node(),
		graph: c.graph(owner.Node()),
	}
	var closers []inspector.Cursor // functions that close ch
	for id := range owner.Preorder((*ast.Ident)(nil)) {
		if c.info.Uses[id.Node().(*ast.Ident)] != ch {
			continue
		}
		in, _ := enclosingFunc(id)
		expr := id.UnparenEnclosing()
		switch c.useOf(expr) {
		case useSend:
			s := c.sender(expr.Parent(), cand.owner)
			if s == nil {
				return nil
			}
			if !slices.Contains(cand.senders, s) {
				cand.senders = append(cand.senders, s)
			}
		case useReceive:
			if in != owner {
				return nil
			}
		case useClose:
			closers = append(closers, in)
		case useLength:
			cand.lengthUsed = true
		default:
			return nil
		}
	}
	if len(cand.senders) == 0 {
		return nil
	}
	for _, fn := range closers {
		s := c.goroutine(fn, cand.owner)
		if s == nil {
			return nil
		}
		if !slices.Contains(cand.senders, s) {
			cand.senders = append(cand.senders, s)
		}
	}
	return cand
}

// A use is what a program does with a channel in one place.
type use int

const (
	useUnknown use = iota
	useSend
	useReceive
	useClose
	useLength
)

// useOf returns the use of the channel expr, which is not in parentheses.
func (c *collector) useOf(expr inspector.Cursor) use {
	parent := expr.Parent()
	switch expr.ParentEdgeKind() {
	case edge.SendStmt_Chan:
		return useSend
	case edge.RangeStmt_X:
		return useReceive
	case edge.UnaryExpr_X:
		if parent.Node().(*ast.UnaryExpr).Op == token.ARROW {
			return useReceive
		}
	case edge.CallExpr_Args:
		switch c.builtin(parent.Node().(*ast.CallExpr)) {
		case "close":
			// "go close(ch)" closes the channel in another goroutine.
			if parent.ParentEdgeKind() != edge.GoStmt_Call {
				return useClose
			}
		case "len", "cap":
			return useLength
		}
	}
	return useUnknown
}

// sender returns the goroutine that executes the statement send, or nil if it is
// not started by a go statement in owner, or is not understood. It checks only
// this send, so it must be called for each one.
func (c *collector) sender(send inspector.Cursor, owner ast.Node) *sender {
	fn, _ := enclosingFunc(send)
	s := c.goroutine(fn, owner)
	if s == nil {
		return nil
	}
	// Check that the send happens at most once, and has no alternative.
	block := findBlock(s.graph, send.Node())
	if block == nil || s.graph.OnCycle(block, nil) {
		return nil
	}
	if send.ParentEdgeKind() == edge.CommClause_Comm {
		cases := send.Parent().Parent().Node().(*ast.BlockStmt)
		if len(cases.List) > 1 {
			return nil
		}
	}
	return s
}

// goroutine returns the goroutine that runs the function fn, or nil if it is not
// started by a go statement in owner, or is not understood.
func (c *collector) goroutine(fn inspector.Cursor, owner ast.Node) *sender {
	lit, ok := fn.Node().(*ast.FuncLit)
	if !ok {
		return nil
	}
	fun := fn.UnparenEnclosing()
	if fun.ParentEdgeKind() != edge.CallExpr_Fun || fun.Parent().ParentEdgeKind() != edge.GoStmt_Call {
		return nil
	}
	stmt := fun.Parent().Parent().Node().(*ast.GoStmt)
	if findBlock(c.graph(owner), stmt) == nil {
		return nil // unreachable, or in a function nested in owner
	}
	s, ok := c.senders[stmt]
	if !ok {
		if channels, ok := c.channels(fn); ok {
			s = &sender{stmt: stmt, lit: lit, graph: c.graph(lit), channels: channels}
		}
		c.senders[stmt] = s
	}
	return s
}

// channels returns the variables that hold the channels that the function
// literal lit sends on or closes. The result is false if one of the channels is
// not simply a variable, or if lit has an unknown use of a channel that can be
// sent on. Functions nested in lit are included.
func (c *collector) channels(lit inspector.Cursor) ([]*types.Var, bool) {
	var list []*types.Var
	for cur := range lit.Preorder() {
		expr, ok := cur.Node().(ast.Expr)
		if !ok {
			continue
		}
		switch c.useOf(cur.UnparenEnclosing()) {
		case useSend, useClose:
			id, _ := ast.Unparen(expr).(*ast.Ident)
			ch, _ := c.info.Uses[id].(*types.Var)
			if ch == nil {
				return nil, false
			}
			if !slices.Contains(list, ch) {
				list = append(list, ch)
			}
		case useUnknown:
			if tv := c.info.Types[expr]; tv.IsValue() && canSend(tv.Type) {
				return nil, false
			}
		}
	}
	return list, true
}

// canSend reports whether a value of type t is a channel that can be sent on.
// If t is a tuple or a type parameter, one such channel among its elements or
// in its constraint is enough.
func canSend(t types.Type) bool {
	switch t := t.Underlying().(type) {
	case *types.Chan:
		return t.Dir() != types.RecvOnly
	case *types.Tuple:
		for v := range t.Variables() {
			if canSend(v.Type()) {
				return true
			}
		}
	case *types.Interface: // of a type parameter, if it has a union
		for e := range t.EmbeddedTypes() {
			if canSend(e) {
				return true
			}
		}
	case *types.Union:
		for term := range t.Terms() {
			if canSend(term.Type()) {
				return true
			}
		}
	}
	return false
}

// builtin returns the name of the built-in function that call calls, or "" if
// it calls something else.
func (c *collector) builtin(call *ast.CallExpr) string {
	if b, ok := typeutil.Callee(c.info, call).(*types.Builtin); ok {
		return b.Name()
	}
	return ""
}

// graph returns the control-flow graph of fn, which is an *ast.FuncDecl or an
// *ast.FuncLit. The result is nil if there is none.
func (c *collector) graph(fn ast.Node) *flow.Graph {
	g, ok := c.graphs[fn]
	if !ok {
		switch fn := fn.(type) {
		case *ast.FuncDecl:
			g = flow.New(c.cfgs.FuncDecl(fn))
		case *ast.FuncLit:
			g = flow.New(c.cfgs.FuncLit(fn))
		}
		c.graphs[fn] = g
	}
	return g
}

// enclosingFunc returns the innermost function declaration or literal that
// contains the node at cur, other than that node itself. The result is false if
// the node is not in a function.
func enclosingFunc(cur inspector.Cursor) (inspector.Cursor, bool) {
	for fn := range cur.Parent().Enclosing((*ast.FuncDecl)(nil), (*ast.FuncLit)(nil)) {
		return fn, true
	}
	return inspector.Cursor{}, false
}

// findBlock returns the block of g in which the statement stmt is executed, or
// nil if there is none or g is nil.
func findBlock(g *flow.Graph, stmt ast.Node) *flow.Block {
	if g == nil {
		return nil
	}
	for _, b := range g.Blocks {
		if b.Comm == stmt || slices.Contains(b.Nodes, stmt) {
			return b
		}
	}
	return nil
}
