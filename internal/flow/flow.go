// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package flow provides control-flow graphs that gomend's analyzers can use to
// find out what happens on each path through a function.
//
// The graphs are corrected copies of those of [golang.org/x/tools/go/cfg].
// That package models a select statement as if it performed the sends and
// receives of all its cases, and then chose one. It also adds a path on which
// no case is chosen. An analyzer that trusts such a graph finds receives that
// never happen, and functions that end where they in fact wait.
//
// In a graph made by [New], a select statement works as the language defines
// it:
//
//   - The block before the branch evaluates the operands of every case, in
//     source order: the channel, and for a send also the value. In
//     "case ch <- f():", f is always called.
//   - Each path then enters the body of one case, or the default case if there
//     is one. There is no other path.
//   - [Block.Comm] of the body is the send or receive that took place on entry.
//     It is not one of the Nodes of any block. If it assigns to variables,
//     the Nodes of the body start with the left sides of the assignment.
//
// These facts hold for the whole graph:
//
//   - Every block can be reached from the entry.
//   - If a block ends with a condition, Succs[0] is the block for true and
//     Succs[1] the one for false. In a switch statement with a tag, the
//     condition is that the tag equals the last node. If Succs[0] has a Comm,
//     the branch belongs to a select statement, and the last node is an
//     operand, not a condition.
//   - A path that ends in a block without a [Block.Return] blocks forever,
//     panics, or stops the goroutine or the program. A function that falls off
//     its end has a return statement there, as in go/cfg.
//
// An analyzer gets the original graph from the ctrlflow analyzer, which knows
// which calls never return. This example visits everything that a function
// does itself:
//
//	cfgs := pass.ResultOf[ctrlflow.Analyzer].(*ctrlflow.CFGs)
//	g := flow.New(cfgs.FuncDecl(decl))
//	if g == nil {
//		return // no body, or not analyzed
//	}
//	seen := make(map[*flow.Block]bool)
//	var walk func(b *flow.Block)
//	walk = func(b *flow.Block) {
//		if seen[b] {
//			return
//		}
//		seen[b] = true
//		if b.Comm != nil {
//			// This send or receive happens first. Its operands were
//			// visited in an earlier block, so do not inspect them again.
//		}
//		for _, n := range b.Nodes {
//			flow.Inspect(n, func(n ast.Node) bool {
//				// Look for sends, receives, calls and so on.
//				return true
//			})
//		}
//		for _, succ := range b.Succs {
//			walk(succ)
//		}
//	}
//	walk(g.Blocks[0])
//
// Some limits of go/cfg remain. A graph does not show that the right operand
// of && or || may not be evaluated, that a call may panic, or that a function
// may still return after a panic because a deferred function recovers. A range
// loop has no node for the next element: it is taken, or received from a
// channel, on the edge from the block of kind [cfg.KindRangeLoop] to the body.
// The variables of the loop are nodes of the block before the loop, although
// they are assigned in each iteration.
package flow

import (
	"go/ast"
	"go/token"

	"golang.org/x/tools/go/cfg"
)

// A Graph is the control-flow graph of one function. It does not include the
// function literals in that function, which have their own graphs.
type Graph struct {
	Blocks []*Block // Blocks[0] is the entry; all blocks are reachable from it
}

// A Block is a list of statements and expressions that are evaluated one after
// the other.
type Block struct {
	Nodes []ast.Node    // statements, expressions and ValueSpecs, in order
	Succs []*Block      // blocks that can be next: at most two
	Kind  cfg.BlockKind // purpose of the block
	Stmt  ast.Stmt      // statement that gave rise to the block; see [cfg.BlockKind]

	// Comm is the send or receive that a select statement has chosen, if the
	// block is the body of that case, and nil otherwise. It happens before
	// the Nodes, but its operands were evaluated before the choice.
	Comm ast.Stmt
}

// New returns a corrected copy of g, which is not modified. The order of the
// blocks is that of g.
//
// New returns nil if g is nil. The ctrlflow analyzer has no graph for a
// function without a body, nor for some functions with one that it treats
// specially, such as runtime.Goexit.
func New(g *cfg.CFG) *Graph {
	if g == nil {
		return nil
	}

	// Find what to correct. Every select statement has a block of kind
	// KindSelectDone, even if nothing reaches it.
	replace := make(map[ast.Node][]ast.Node) // nodes to replace by others
	impossible := make(map[ast.Stmt]bool)    // cases with no alternative left
	for _, b := range g.Blocks {
		sel, ok := b.Stmt.(*ast.SelectStmt)
		if !ok {
			continue
		}
		var last *ast.CommClause // last case other than default
		hasDefault := false
		for _, stmt := range sel.Body.List {
			clause := stmt.(*ast.CommClause)
			if clause.Comm == nil {
				hasDefault = true
				continue
			}
			last = clause
			// In go/cfg, the block before the branch contains the whole
			// communication, and the body only the first variable.
			replace[clause.Comm] = operands(clause.Comm)
			if assign, ok := clause.Comm.(*ast.AssignStmt); ok {
				replace[assign.Lhs[0]] = nodes(assign.Lhs...)
			}
		}
		if last != nil && !hasDefault {
			impossible[last] = true
		}
	}

	// Copy the blocks that are reachable without the paths on which a select
	// statement chooses no case. The block after a case is reached if that
	// case and those before it are not chosen.
	copies := make(map[*cfg.Block]*Block)
	var visit func(old *cfg.Block) *Block
	visit = func(old *cfg.Block) *Block {
		if b := copies[old]; b != nil {
			return b
		}
		b := &Block{Kind: old.Kind, Stmt: old.Stmt}
		copies[old] = b
		if old.Kind == cfg.KindSelectCaseBody {
			b.Comm = old.Stmt.(*ast.CommClause).Comm
		}
		for _, n := range old.Nodes {
			if others, ok := replace[n]; ok {
				b.Nodes = append(b.Nodes, others...)
			} else {
				b.Nodes = append(b.Nodes, n)
			}
		}
		for _, succ := range old.Succs {
			if succ.Kind != cfg.KindSelectAfterCase || !impossible[succ.Stmt] {
				b.Succs = append(b.Succs, visit(succ))
			}
		}
		return b
	}
	visit(g.Blocks[0])

	graph := new(Graph)
	for _, old := range g.Blocks {
		if b := copies[old]; b != nil {
			graph.Blocks = append(graph.Blocks, b)
		}
	}
	return graph
}

// operands returns the expressions that a select statement evaluates for the
// communication of a case before it chooses one.
func operands(comm ast.Stmt) []ast.Node {
	var recv ast.Expr
	switch comm := comm.(type) {
	case *ast.SendStmt:
		return nodes(comm.Chan, comm.Value)
	case *ast.ExprStmt:
		recv = comm.X
	case *ast.AssignStmt:
		recv = comm.Rhs[0]
	}
	if unary, ok := ast.Unparen(recv).(*ast.UnaryExpr); ok && unary.Op == token.ARROW {
		return nodes(unary.X)
	}
	return nodes(recv) // not valid Go
}

// nodes returns the expressions as nodes.
func nodes(exprs ...ast.Expr) []ast.Node {
	list := make([]ast.Node, len(exprs))
	for i, expr := range exprs {
		list[i] = expr
	}
	return list
}

// Return returns the return statement at the end of the block, or nil if there
// is none. If the function falls off its end there, the statement is not in the
// source code, and its position is that of the closing brace.
func (b *Block) Return() *ast.ReturnStmt {
	if len(b.Nodes) == 0 {
		return nil
	}
	ret, _ := b.Nodes[len(b.Nodes)-1].(*ast.ReturnStmt)
	return ret
}

// OnCycle reports whether execution can go from b back to b without passing
// through avoid, which may be nil. The result is false if avoid is b.
//
// A loop statement is not always a cycle. For example, the body of a loop that
// ends with a return statement runs at most once.
func (g *Graph) OnCycle(b, avoid *Block) bool {
	seen := map[*Block]bool{avoid: true}
	stack := []*Block{b}
	for len(stack) > 0 {
		last := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, succ := range last.Succs {
			if seen[succ] {
				continue
			}
			if succ == b {
				return true
			}
			seen[succ] = true
			stack = append(stack, succ)
		}
	}
	return false
}

// Inspect is like [ast.Inspect], but does not enter the bodies of function
// literals, because each literal has its own graph. That includes a literal
// that is called immediately, and n itself if it is a literal. The literal and
// its type are visited, as are the arguments of a call to it.
func Inspect(n ast.Node, f func(ast.Node) bool) {
	ast.Inspect(n, func(n ast.Node) bool {
		lit, ok := n.(*ast.FuncLit)
		if !ok {
			return f(n)
		}
		if f(lit) {
			Inspect(lit.Type, f)
			f(nil)
		}
		return false
	})
}
