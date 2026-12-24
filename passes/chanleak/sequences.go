// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package chanleak

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/types/typeutil"

	"github.com/vietnamesekid/gomend/internal/flow"
)

// This file finds out what a sender can do with its channels. The result is a
// list of sequences. A sequence has the sends and closes of one possible run of
// the sender, in order. This sender has two, "send errc" and "send res":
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
// The sequences show that one receive is enough here, from the right channel.
// If each channel were described by itself, as one that may be sent on, a
// function that receives from only one of them would look wrong.
//
// The order matters because a send on an unbuffered channel waits for its
// receive. A sender that does "a <- 1; b <- 1" never gets to b if nothing
// receives from a.
//
// The sequences are found by following the paths through the sender. These are
// the rules:
//
//   - A close is a statement of its own or a deferred call. That is all there
//     can be: collect gives up a sender with "go close(ch)", which closes the
//     channel at an unknown time, or with a close in a nested function.
//   - A deferred close happens when the function returns, the last one first.
//   - A path may also stop without a return: in a call such as os.Exit or panic,
//     in a statement that blocks forever, or in an endless loop. It has a
//     sequence only if no other path does the same and then more. So in
//     "for cond() {}; ch <- 1", the loop is taken to end. A sender that stops
//     early makes fewer sends wait, so this can only miss a leak.
//   - If such a path stops in runtime.Goexit, the deferred calls do run, but the
//     graph does not show the difference. Without the close, the owner is taken
//     to wait where it in fact goes on. This too can only miss a leak.
//   - A send on a closed channel panics, and so does a second close. Nothing
//     follows that step. This also makes the number of steps finite if a close
//     is in a loop; collect allows no send there.
//   - A condition that is constant has one result, as in the owner.
//
// Paths that do the same with the channels have the same sequence, even if they
// use different send statements.

// A sender with more sequences, or more sends in one sequence, is not analyzed.
const (
	maxSequences = 16
	maxSends     = 8
)

// A step is a send or a close in a sequence. Sequences that start in the same
// way share the steps that they have in common. The steps of a sender thus form
// a tree, whose root stands for the start of the sender. A step also stands for
// the sequence that leads to it.
type step struct {
	ch   *types.Var    // nil for the root
	send *ast.SendStmt // first in the source that can be this step; nil for a close
	prev *step         // nil for the root
	next []*step
	ends bool // whether a sender can return after this step
}

// then returns the step that follows s with a send on ch, or with a close of ch
// if send is nil.
func (s *step) then(ch *types.Var, send *ast.SendStmt) *step {
	for _, n := range s.next {
		if n.ch == ch && (n.send == nil) == (send == nil) {
			if send != nil && send.Pos() < n.send.Pos() {
				n.send = send
			}
			return n
		}
	}
	n := &step{ch: ch, send: send, prev: s}
	s.next = append(s.next, n)
	return n
}

// closes returns how often the sequence up to s closes ch.
func (s *step) closes(ch *types.Var) int {
	n := 0
	for ; s.prev != nil; s = s.prev {
		if s.ch == ch && s.send == nil {
			n++
		}
	}
	return n
}

// panics reports whether s uses a channel that the sequence has closed before.
func (s *step) panics() bool {
	return s.prev != nil && s.prev.closes(s.ch) > 0
}

// sequence returns the steps up to s, without the root.
func (s *step) sequence() []*step {
	if s.prev == nil {
		return nil
	}
	return append(s.prev.sequence(), s)
}

// all returns the complete sequences that start with s: those after which the
// sender can return, and those that nothing follows.
func (s *step) all() [][]*step {
	var list [][]*step
	if s.ends || len(s.next) == 0 {
		list = append(list, s.sequence())
	}
	for _, n := range s.next {
		list = append(list, n.all()...)
	}
	return list
}

// sequences returns the distinct sequences of s. The result is nil if s exceeds
// one of the limits, and otherwise has at least one sequence, which may be
// empty.
func sequences(info *types.Info, s *sender) [][]*step {
	w := &senderWalker{
		info:     info,
		start:    new(step),
		deferred: new(step),
		seen:     make(map[senderState]bool),
	}
	w.walk(senderState{s.graph.Blocks[0], w.start, w.deferred})
	if w.exceeded {
		return nil
	}
	list := w.start.all()
	if len(list) > maxSequences {
		return nil
	}
	for _, seq := range list {
		sends := 0
		for _, st := range seq {
			if st.send != nil {
				sends++
			}
		}
		if sends > maxSends {
			return nil
		}
	}
	return list
}

// A senderState is a point on a path through a sender: the start of a block, and
// what has happened before it.
type senderState struct {
	block    *flow.Block
	last     *step // last step
	deferred *step // last deferred close; its sequence has all of them
}

// A senderWalker follows the paths through a sender.
type senderWalker struct {
	info            *types.Info
	start, deferred *step // roots of the steps and of the deferred closes
	seen            map[senderState]bool
	exceeded        bool // whether there are too many sequences to go on
}

// walk follows all paths from s.
func (w *senderWalker) walk(s senderState) {
	if w.seen[s] || w.exceeded {
		return
	}
	w.seen[s] = true

	nodes := s.block.Nodes
	if s.block.Comm != nil {
		nodes = append([]ast.Node{s.block.Comm}, nodes...)
	}
	last, deferred := s.last, s.deferred
	for _, n := range nodes {
		switch n := n.(type) {
		case *ast.SendStmt:
			last = last.then(variable(w.info, n.Chan), n)
		case *ast.ExprStmt:
			if ch := w.closed(n.X); ch != nil {
				last = last.then(ch, nil)
			}
		case *ast.DeferStmt:
			// Two closes are enough to show that the second one panics.
			if ch := w.closed(n.Call); ch != nil && deferred.closes(ch) < 2 {
				deferred = deferred.then(ch, nil)
			}
		}
		if last.panics() {
			return
		}
	}

	// Later steps never reduce the number of sequences, so it is safe to stop
	// here. The deferred closes are limited in the same way, because a sender
	// that never returns does not turn them into sequences.
	if len(w.start.all()) > maxSequences || len(w.deferred.all()) > maxSequences {
		w.exceeded = true
		return
	}

	if s.block.Return() != nil {
		for ; deferred.prev != nil; deferred = deferred.prev {
			last = last.then(deferred.ch, nil)
		}
		last.ends = true
	}
	for _, succ := range successors(w.info, s.block) {
		w.walk(senderState{succ, last, deferred})
	}
}

// closed returns the channel that x closes, or nil if x is not a call to close.
func (w *senderWalker) closed(x ast.Expr) *types.Var {
	call, ok := ast.Unparen(x).(*ast.CallExpr)
	if !ok || typeutil.Callee(w.info, call) != types.Universe.Lookup("close") {
		return nil
	}
	return variable(w.info, call.Args[0])
}
