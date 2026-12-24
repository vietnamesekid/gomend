// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package chanleak

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/cfg"
	"golang.org/x/tools/go/types/typeutil"

	"github.com/vietnamesekid/gomend/internal/flow"
)

// This file decides whether the goroutine that sends on a candidate may block
// forever. It follows the paths through the owner, from its entry, and keeps
// the balance of the channel: the number of sends that were started and not yet
// received. The channel is unbuffered, so each of those sends blocks until a
// receive, and only the owner receives. The goroutine leaks if the balance is
// positive when
//
//   - the owner returns, because nothing can receive any more; or
//   - the owner creates the channel again, as in a loop, because the variable
//     then holds the new channel, and nothing refers to the old one but the
//     goroutine.
//
// These are the events on a path:
//
//   - The go statement adds one to the balance. The owner evaluates the
//     arguments of the call before that. The sender may have paths that do not
//     send, but one that does is enough for a leak.
//   - A receive subtracts one. If the balance is zero, no value will come, and
//     the owner blocks there. The path ends, as the code after the receive does
//     not run. But if the sender has started on this path and closes the
//     channel, the receive gives the zero value, and the path goes on.
//   - A range loop over the channel receives before each iteration, so its body
//     is entered only if the balance is positive. The loop ends only if the
//     sender has started and closes the channel. The sender does that when it
//     has nothing more to send, so the balance is then zero.
//   - The call that creates the channel sets the balance to zero. The sender of
//     the new channel has not started.
//   - A call that never returns, such as panic or os.Exit, ends the path. So
//     does a statement that blocks forever. That is not a return of the owner.
//
// Some paths through the graph are impossible because a condition is constant,
// as in "for true", "if debug" or "if debug && n > 3". They are not followed.
// Otherwise, both results of a condition are taken to be possible, even if an
// earlier condition rules one out.
//
// Every receive in the operands of && and || is taken to happen, even if the
// operand is not evaluated, as in "false && <-ch". A leak can then be missed.
//
// The walk comes to each block at most once in each state. The balance is never
// more than one, since the go statement cannot run twice for the same channel,
// so the walk ends.

// A leak describes how the goroutine that sends on a channel can block forever.
type leak struct {
	send *ast.SendStmt // the send that blocks

	// ret is the position of the first return statement in the source that the
	// owner can reach without receiving, or of its closing brace. It is not
	// valid if there is none, and the channel is instead replaced by a new one.
	ret token.Pos
}

// findLeak returns the leak of a candidate. The result is nil if there is none,
// or if the candidate is one that the walk cannot judge yet:
//
//   - It has several senders, or its sender uses other channels too. Which
//     receive is needed then depends on what each sender does.
//   - The sender has several sends. It may execute some of them or all.
//   - The go statement can run repeatedly for the same channel, so the number of
//     sends is unknown.
func findLeak(info *types.Info, cand *candidate) *leak {
	if len(cand.senders) != 1 {
		return nil
	}
	s := cand.senders[0]
	if len(s.channels) != 1 {
		return nil
	}
	sends, closes := operations(info, s)
	if len(sends) != 1 {
		return nil
	}
	if cand.graph.OnCycle(findBlock(cand.graph, s.stmt), blockOf(cand.graph, cand.make)) {
		return nil
	}

	w := &walker{
		info:   info,
		cand:   cand,
		start:  s.stmt,
		closes: closes,
		seen:   make(map[state]bool),
	}
	w.walk(state{block: cand.graph.Blocks[0]})
	if !w.ret.IsValid() && !w.replaced {
		return nil
	}
	return &leak{send: sends[0], ret: w.ret}
}

// operations returns the send statements of s, and whether it closes a channel.
// Unreachable code does not count, and neither do functions nested in s: collect
// allows no send or close there.
func operations(info *types.Info, s *sender) (sends []*ast.SendStmt, closes bool) {
	for _, b := range s.graph.Blocks {
		if send, ok := b.Comm.(*ast.SendStmt); ok {
			sends = append(sends, send)
		}
		for _, n := range b.Nodes {
			flow.Inspect(n, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.SendStmt:
					sends = append(sends, n)
				case *ast.CallExpr:
					if typeutil.Callee(info, n) == types.Universe.Lookup("close") {
						closes = true
					}
				}
				return true
			})
		}
	}
	return sends, closes
}

// blockOf returns the block of g that evaluates the expression x, or nil if
// there is none. The expression must not be in a nested function.
func blockOf(g *flow.Graph, x ast.Expr) *flow.Block {
	for _, b := range g.Blocks {
		for _, n := range b.Nodes {
			if n.Pos() <= x.Pos() && x.End() <= n.End() {
				return b
			}
		}
	}
	return nil
}

// A state is a point on a path through the owner: the start of a block, and what
// has happened to the current channel before it.
type state struct {
	block   *flow.Block
	balance int  // sends that were started and not yet received
	started bool // whether the sender has started
}

// A walker follows the paths through the owner of one candidate.
type walker struct {
	info   *types.Info
	cand   *candidate
	start  *ast.GoStmt // starts the sender
	closes bool        // whether the sender closes the channel
	seen   map[state]bool

	// Results.
	ret      token.Pos // see leak
	replaced bool      // whether the channel can be replaced while a send waits
}

// walk follows all paths from s.
func (w *walker) walk(s state) {
	if w.seen[s] {
		return
	}
	w.seen[s] = true

	b, balance, started := s.block, s.balance, s.started
	blocked := false
	receive := func() {
		switch {
		case balance > 0:
			balance--
		case !started || !w.closes:
			blocked = true
		}
	}

	if w.isReceive(received(b.Comm)) {
		receive()
	}
	if blocked {
		return
	}
	for _, n := range b.Nodes {
		// The order within a statement matters only for the go statement. The
		// one that creates the channel cannot receive from it.
		flow.Inspect(n, func(n ast.Node) bool {
			if w.isReceive(n) {
				receive()
			}
			if n == w.cand.make {
				w.replaced = w.replaced || balance > 0
				balance, started = 0, false
			}
			return true
		})
		if blocked {
			return
		}
		if n == w.start {
			balance++
			started = true
		}
	}

	if ret := b.Return(); ret != nil && balance > 0 {
		if !w.ret.IsValid() || ret.Pos() < w.ret {
			w.ret = ret.Pos()
		}
	}

	if loop, ok := b.Stmt.(*ast.RangeStmt); ok && b.Kind == cfg.KindRangeLoop && w.isChannel(loop.X) {
		body, done := b.Succs[0], b.Succs[1]
		if balance > 0 {
			w.walk(state{body, balance - 1, started})
		}
		if started && w.closes {
			w.walk(state{done, 0, started})
		}
		return
	}
	for _, succ := range w.successors(b) {
		w.walk(state{succ, balance, started})
	}
}

// successors returns the blocks that can follow b. If b ends with a condition of
// an if or for statement whose value is known, there is only one.
//
// The condition of a case in a switch statement is not considered. In
// "switch x { case true: }", the graph has the constant true as the condition,
// but it stands for x == true.
func (w *walker) successors(b *flow.Block) []*flow.Block {
	if len(b.Succs) == 2 {
		switch b.Succs[0].Kind {
		case cfg.KindIfThen, cfg.KindForBody:
			value, known := w.evaluate(b.Nodes[len(b.Nodes)-1].(ast.Expr))
			switch {
			case known && value:
				return b.Succs[:1]
			case known:
				return b.Succs[1:]
			}
		}
	}
	return b.Succs
}

// evaluate returns the value of the condition x, and whether it is known. Apart
// from constants, it knows only the value of && and || with one operand that
// decides the result, as in "x && false", and the negation of a known value.
func (w *walker) evaluate(x ast.Expr) (value, known bool) {
	if v := w.info.Types[x].Value; v != nil {
		return constant.BoolVal(v), true
	}
	switch x := ast.Unparen(x).(type) {
	case *ast.UnaryExpr:
		if x.Op == token.NOT {
			value, known = w.evaluate(x.X)
			return !value, known
		}
	case *ast.BinaryExpr:
		if x.Op == token.LAND || x.Op == token.LOR {
			decisive := x.Op == token.LOR
			for _, operand := range []ast.Expr{x.X, x.Y} {
				if value, known := w.evaluate(operand); known && value == decisive {
					return value, true
				}
			}
		}
	}
	return false, false
}

// isReceive reports whether n is an expression that receives from the channel.
func (w *walker) isReceive(n ast.Node) bool {
	x, ok := n.(*ast.UnaryExpr)
	return ok && x.Op == token.ARROW && w.isChannel(x.X)
}

// isChannel reports whether x is the variable that holds the channel.
func (w *walker) isChannel(x ast.Expr) bool {
	id, ok := ast.Unparen(x).(*ast.Ident)
	return ok && w.info.Uses[id] == w.cand.ch
}

// received returns the receive expression of the communication of a select case.
// The result is nil if the case sends, or if comm is nil. Receives in the
// operands of the expression do not belong to the case: they happen earlier.
func received(comm ast.Stmt) ast.Expr {
	switch comm := comm.(type) {
	case *ast.ExprStmt:
		return ast.Unparen(comm.X)
	case *ast.AssignStmt:
		return ast.Unparen(comm.Rhs[0])
	}
	return nil
}
