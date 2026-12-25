// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package chanleak

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/cfg"

	"github.com/vietnamesekid/gomend/internal/flow"
)

// This file decides which channels a goroutine may block on forever. It chooses
// one sequence for each sender (see sequences.go), follows the paths through the
// owner from its entry, and keeps track of how far each sender is. This is done
// for every combination of sequences.
//
// Channels that have a sender in common must be judged together. This function
// is correct, because the sender uses only one of its two channels:
//
//	res, errc := make(chan int), make(chan error)
//	go func() {
//		v, err := work()
//		if err != nil {
//			errc <- err
//			return
//		}
//		res <- v
//	}()
//	select {
//	case v := <-res:
//		return v, nil
//	case err := <-errc:
//		return 0, err
//	}
//
// With the sequence "send res", only the first case can be chosen, and with "send
// errc" only the second. In both, nothing waits when the function returns. If
// there were a third case for a timeout, the function could return while the
// sender waits, and both channels would be reported.
//
// So the channels are divided into components: two channels are in the same one
// if a sender uses both, or if other channels connect them. Channels outside
// the component are not looked at. A receive from them may always go on.
//
// A sender that has started runs until its next send. It waits there, because
// the channels are unbuffered. These are the events on a path:
//
//   - A go statement starts a sender. The arguments of the call are evaluated
//     before that, by the owner.
//   - A receive from a channel that a sender waits for lets that sender go on.
//     If several senders wait for the channel, any of them can be the one, so
//     each possibility is a path of its own.
//   - A receive from a channel that a sender has closed gives the zero value.
//   - Any other receive blocks the owner. The path ends, as the code after the
//     receive does not run. A receive that comes before the go statement, for
//     example, never gets a value.
//   - A range loop receives before each iteration. Its body is entered only if a
//     sender waits for the channel, and the loop ends only if a sender has
//     closed it.
//   - A select statement does not choose its default case if another case can
//     receive from a closed channel, because that never blocks. The sender may
//     in fact not have come to the close yet. A leak can then be missed.
//   - When the owner returns, nothing can receive any more. Every sender that
//     waits then blocks forever on the channel that it waits for.
//   - A call to make replaces the channel by a new one, as in a loop. A sender
//     that waits for the old channel blocks forever, because only the goroutine
//     still refers to it. The next section explains what happens to the others.
//   - A call that never returns, such as panic or os.Exit, ends the path. So
//     does a statement that blocks forever. That is not a return of the owner.
//   - If a sender is going to send on a closed channel, or to close one again,
//     it panics. That ends the program, and all goroutines with it, so the path
//     ends too.
//
// Loops. If a go statement can run again for the same channel, or a receive can be
// repeated, loops.go decides what that means. Otherwise, a sender whose channel
// is replaced is done and can start again, with one exception: it may wait for
// another of its channels. In this loop, it waits for errc when res is replaced:
//
//	for {
//		res, errc := make(chan int), make(chan error)
//		go func() {
//			res <- 1
//			errc <- nil
//		}()
//		<-res
//	}
//
// Such a sender goes on waiting, until errc is replaced as well or the owner
// returns. But what it did before no longer counts: if it closed res, that was
// the old channel, not the new one.
//
// Conditions. Some paths through the graph are impossible because a condition is
// constant, as in "for true", "if debug" or "if debug && n > 3", or because it
// contradicts an earlier condition of the path. They are not followed.
// See facts.go.
//
// A component is first judged as if only constants had a known value. Most
// components have no leak then, and need no more work. Otherwise, it is judged
// again with facts, which can only take away leaks.
//
// In "a && <-ch" and "a || <-ch", the receive is taken to happen, unless a has a
// constant value that decides the result. If a leak exists only when it does not
// happen, it is missed.

// A component with more combinations of sequences, or with more states in total,
// is not analyzed.
const (
	maxCombinations = 64
	maxStates       = 10000
)

// A leak describes how a goroutine that sends on a channel can block forever.
type leak struct {
	send *ast.SendStmt // the send that blocks

	// ret is the position of the return statement that the owner can reach
	// while the send waits, or of the closing brace of the owner. It is not
	// valid if the channel is instead replaced by a new one.
	ret token.Pos
}

// before reports whether l is easier to understand than other, or comes first in
// the source. A return is easier to understand than a new channel.
func (l *leak) before(other *leak) bool {
	switch {
	case other == nil:
		return true
	case l.ret.IsValid() != other.ret.IsValid():
		return l.ret.IsValid()
	case l.ret != other.ret:
		return l.ret < other.ret
	}
	return l.send.Pos() < other.send.Pos()
}

// findLeaks returns the leaks of the candidates of a package, by channel. If a
// channel can leak in several ways, the result has the first one.
func findLeaks(info *types.Info, cands []*candidate) map[*types.Var]*leak {
	leaks := make(map[*types.Var]*leak)
	for _, c := range components(cands) {
		all := findLeaksOf(info, c, false)
		if len(all) == 0 {
			continue
		}
		for ch, l := range findLeaksOf(info, c, true) {
			if all[ch] != nil {
				leaks[ch] = l
			}
		}
	}
	return leaks
}

// findLeaksOf returns the leaks of a component, or nil if it cannot be judged.
func findLeaksOf(info *types.Info, component []*candidate, compare bool) map[*types.Var]*leak {
	if w := newOwnerWalker(info, component, compare); w != nil {
		return w.run()
	}
	return nil
}

// components divides the candidates into groups that have no sender in common.
func components(cands []*candidate) [][]*candidate {
	var groups [][]*candidate
	for _, cand := range cands {
		shared := func(s *sender) bool { return slices.Contains(cand.senders, s) }
		connected := func(other *candidate) bool { return slices.ContainsFunc(other.senders, shared) }

		joined := []*candidate{cand}
		groups = slices.DeleteFunc(groups, func(group []*candidate) bool {
			if slices.ContainsFunc(group, connected) {
				joined = append(joined, group...)
				return true
			}
			return false
		})
		groups = append(groups, joined)
	}
	return groups
}

// An event is something that the owner does with the channels of a component.
type event struct {
	kind   eventKind
	assign ast.Node   // another statement, or the one that assigns what is received; may be nil
	ch     *types.Var // channel that is received from, made or polled
	sender int        // index of the sender that starts
}

type eventKind int

const (
	receiveEvent eventKind = iota
	makeEvent
	startEvent
	defaultEvent // the default case is chosen instead of a receive from ch
	otherEvent   // another statement, which may assign to variables
)

// A progress tells how far a sender is.
type progress struct {
	started bool
	next    int  // index of the step in its sequence that it waits for; the length if it has finished
	old     bool // whether one of its channels was replaced while it waited for another
}

// An ownerWalker follows the paths through the owner of one component.
type ownerWalker struct {
	info      *types.Info
	graph     *flow.Graph
	makes     map[*types.Var]*flow.Block // the channels, and the blocks that make them
	closes    map[*types.Var]bool        // channels that a sender may close
	senders   []*sender
	sequences [][]sequence // of each sender
	tracker   *tracker     // nil if conditions are not compared
	events    map[*flow.Block][]event
	receiving map[*flow.Block][]*types.Var // channels that each block receives from

	// These say what loops mean; see loops.go.
	loops     map[*flow.Block]*loop       // that receive repeatedly, by start
	repeated  map[int]bool                // senders that stand for many copies
	copied    map[*types.Var]bool         // channels of repeated senders
	uncertain map[*flow.Block]*flow.Block // branches after a condition about a count

	// What follows changes during the walk.
	chosen []sequence // sequence of each sender
	seen   map[ownerState]bool
	states int  // number of states seen, for all choices
	gaveUp bool // whether the component cannot be judged
	leaks  map[*types.Var]*leak
}

// An ownerState is a point on a path through the owner: a place in the graph,
// and what has happened before it.
type ownerState struct {
	block   *flow.Block
	event   int    // index of the next event in the block
	senders string // progress of each sender
	facts   string
}

// newOwnerWalker prepares the analysis of a component. The result is nil if the
// component cannot be judged:
//
//   - A sender is started repeatedly for the same channel, but not in a way that
//     loops.go understands.
//   - It exceeds one of the limits.
//   - A sender tests a variable that is assigned while it runs.
//
// If compare is set, paths with conditions that contradict each other are not
// followed.
func newOwnerWalker(info *types.Info, component []*candidate, compare bool) *ownerWalker {
	w := &ownerWalker{
		info:      info,
		graph:     component[0].graph,
		makes:     make(map[*types.Var]*flow.Block),
		closes:    make(map[*types.Var]bool),
		events:    make(map[*flow.Block][]event),
		receiving: make(map[*flow.Block][]*types.Var),
		loops:     make(map[*flow.Block]*loop),
		repeated:  make(map[int]bool),
		copied:    make(map[*types.Var]bool),
		uncertain: make(map[*flow.Block]*flow.Block),
		leaks:     make(map[*types.Var]*leak),
	}
	for _, cand := range component {
		w.makes[cand.ch] = blockOf(w.graph, cand.make)
		for _, s := range cand.senders {
			if !slices.Contains(w.senders, s) {
				w.senders = append(w.senders, s)
			}
		}
	}

	if compare {
		t, ok := newTracker(info, component[0].owner, w.graph, w.senders)
		if !ok {
			return nil
		}
		w.tracker = t
	}

	combinations := 1
	for i, s := range w.senders {
		w.findRepeated(i, s)
		list := sequences(info, s, w.tracker)
		combinations *= len(list)
		if len(list) == 0 || combinations > maxCombinations {
			return nil
		}
		for _, seq := range list {
			for _, st := range seq.steps {
				if st.send == nil {
					w.closes[st.ch] = true
				}
			}
		}
		w.sequences = append(w.sequences, list)
	}
	w.findEvents(component)
	w.findLoops()
	if !w.understood() {
		return nil
	}
	w.findCounts(component[0].owner)
	return w
}

// findEvents sets w.events and w.receiving.
func (w *ownerWalker) findEvents(component []*candidate) {
	calls := make(map[ast.Node]*types.Var)
	for _, cand := range component {
		calls[cand.make] = cand.ch
	}
	starts := make(map[ast.Node]int)
	for i, s := range w.senders {
		starts[s.stmt] = i
	}
	polled := w.polled(component[0].owner)

	for _, b := range w.graph.Blocks {
		var list []event
		add := func(n ast.Node) {
			if ch, ok := calls[n]; ok {
				list = append(list, event{kind: makeEvent, ch: ch})
			} else if i, ok := starts[n]; ok {
				list = append(list, event{kind: startEvent, sender: i})
			} else if ch := w.receives(n); ch != nil {
				list = append(list, event{kind: receiveEvent, ch: ch})
				w.receiving[b] = append(w.receiving[b], ch)
			} else {
				if last := len(list) - 1; w.receives(received(n)) != nil {
					list[last].assign = n
				} else {
					list = append(list, event{kind: otherEvent, assign: n})
				}
			}
		}
		if b.Kind == cfg.KindSelectAfterCase {
			for _, ch := range polled[b.Stmt] {
				list = append(list, event{kind: defaultEvent, ch: ch})
			}
		}
		if b.Comm != nil {
			add(received(b.Comm))
			add(b.Comm)
		}
		for _, n := range b.Nodes {
			evaluated(w.info, n, add)
		}
		w.events[b] = list
		if ch := w.rangesOver(b); ch != nil {
			w.receiving[b] = append(w.receiving[b], ch)
		}
	}
}

// polled returns the channels of the component that each select statement
// receives from. The key is the last case other than the default case. In the
// graph, the default case is in the block of kind KindSelectAfterCase for that
// key. If there is no default case, the graph does not have that block.
func (w *ownerWalker) polled(owner ast.Node) map[ast.Stmt][]*types.Var {
	polled := make(map[ast.Stmt][]*types.Var)
	ast.Inspect(owner, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectStmt)
		if !ok {
			return true
		}
		var last ast.Stmt
		var channels []*types.Var
		for _, stmt := range sel.Body.List {
			if comm := stmt.(*ast.CommClause).Comm; comm != nil {
				last = stmt
				if ch := w.receives(received(comm)); ch != nil {
					channels = append(channels, ch)
				}
			}
		}
		polled[last] = channels
		return true
	})
	return polled
}

// channel returns the variable x if it holds a channel of the component, and nil
// otherwise.
func (w *ownerWalker) channel(x ast.Expr) *types.Var {
	if ch := variable(w.info, x); w.makes[ch] != nil {
		return ch
	}
	return nil
}

// receives returns the channel of the component that the expression n receives
// from, or nil if n is something else.
func (w *ownerWalker) receives(n ast.Node) *types.Var {
	if x, ok := n.(*ast.UnaryExpr); ok && x.Op == token.ARROW {
		return w.channel(x.X)
	}
	return nil
}

// rangesOver returns the channel of the component that a range loop receives
// from if b is where its iterations start, and nil otherwise.
func (w *ownerWalker) rangesOver(b *flow.Block) *types.Var {
	if loop, ok := b.Stmt.(*ast.RangeStmt); ok && b.Kind == cfg.KindRangeLoop {
		return w.channel(loop.X)
	}
	return nil
}

// run follows the paths for each choice of one sequence for each sender. It
// returns the leaks, or nil if the component cannot be judged.
func (w *ownerWalker) run() map[*types.Var]*leak {
	var choose func(rest [][]sequence)
	choose = func(rest [][]sequence) {
		if len(rest) > 0 {
			for _, seq := range rest[0] {
				w.chosen = append(w.chosen, seq)
				choose(rest[1:])
				w.chosen = w.chosen[:len(w.chosen)-1]
			}
			return
		}
		w.seen = make(map[ownerState]bool)
		w.walk(w.graph.Blocks[0], 0, make([]progress, len(w.senders)), nil)
	}
	choose(w.sequences)
	if w.gaveUp {
		return nil
	}
	return w.leaks
}

// walk follows all paths from the event with index i in block b. If i is the
// number of events, that is the end of the block.
func (w *ownerWalker) walk(b *flow.Block, i int, senders []progress, f facts) {
	if i == 0 {
		f = w.tracker.enter(b, f)
	}
	for i < len(w.events[b]) && w.events[b][i].kind == otherEvent {
		f = w.tracker.after(w.events[b][i].assign, f)
		i++
	}
	s := ownerState{b, i, fmt.Sprint(senders), f.key()}
	if w.seen[s] || w.gaveUp {
		return
	}
	w.seen[s] = true
	if w.states++; w.states > maxStates {
		w.gaveUp = true
		return
	}

	if i == len(w.events[b]) {
		w.leave(b, senders, f)
		return
	}
	switch e := w.events[b][i]; e.kind {
	case receiveEvent:
		next := w.receive(e.ch, senders, f)
		if w.closed(e.ch, senders) {
			next = append(next, outcome{senders, nil, f})
		}
		if len(next) > 0 && w.graph.OnCycle(b, w.makes[e.ch]) && w.unclear(b, e.ch) {
			w.gaveUp = true
		}
		for _, o := range next {
			w.walk(b, i+1, o.senders, w.tracker.receives(e.assign, o.step, o.facts))
		}
	case makeEvent:
		w.walk(b, i+1, w.replace(e.ch, senders), f)
	case startEvent:
		joined, ok := f.join(w.chosen[e.sender].facts)
		if w.repeated[e.sender] && (!ok || senders[e.sender].started) {
			w.walk(b, i+1, senders, f) // another copy
			return
		}
		if !ok {
			return // the sender does something else here
		}
		senders = slices.Clone(senders)
		senders[e.sender] = progress{started: true}
		if w.proceed(e.sender, senders) {
			w.walk(b, i+1, senders, joined)
		}
	case defaultEvent:
		if !w.closed(e.ch, senders) {
			w.walk(b, i+1, senders, f)
		}
	}
}

// leave follows the paths that continue after the end of b.
func (w *ownerWalker) leave(b *flow.Block, senders []progress, f facts) {
	if ret := b.Return(); ret != nil {
		for i := range senders {
			if st := w.waits(i, senders); st != nil {
				w.report(st, ret.Pos())
			}
		}
	}
	if ch := w.rangesOver(b); ch != nil {
		next := w.receive(ch, senders, f)
		if len(next) > 0 && w.graph.OnCycle(b, w.makes[ch]) && w.unclear(b, ch) {
			w.gaveUp = true
		}
		for _, o := range next {
			w.walk(b.Succs[0], 0, o.senders, o.facts)
		}
		if w.closeReached(ch, senders) {
			w.follow(b, b.Succs[1], senders, f)
		}
		return
	}
	for _, next := range w.tracker.branches(w.info, b, f) {
		w.follow(b, next.block, senders, next.facts)
	}
}

// closed reports whether a sender has closed ch, as far as the owner can tell.
func (w *ownerWalker) closed(ch *types.Var, senders []progress) bool {
	return !w.copied[ch] && w.closeReached(ch, senders)
}

// waits returns the send that sender i waits for, or nil if it does not wait.
func (w *ownerWalker) waits(i int, senders []progress) *step {
	if p := senders[i]; p.started && p.next < len(w.chosen[i].steps) {
		return w.chosen[i].steps[p.next]
	}
	return nil
}

// closeReached reports whether a sender has come to a close of ch.
func (w *ownerWalker) closeReached(ch *types.Var, senders []progress) bool {
	for i, p := range senders {
		if !p.old {
			for _, st := range w.chosen[i].steps[:p.next] {
				if st.ch == ch && st.send == nil {
					return true
				}
			}
		}
	}
	return false
}

// An outcome is a way in which a receive can go on.
type outcome struct {
	senders []progress
	step    *step // the send, or nil if the channel is closed
	facts   facts // that hold before the value is assigned
}

// receive receives a value from ch. It returns an outcome for each sender that
// can be the one that sends it.
func (w *ownerWalker) receive(ch *types.Var, senders []progress, f facts) []outcome {
	var list []outcome
	for i := range senders {
		if w.repeated[i] {
			list = append(list, w.copies(i, ch, senders, f)...)
			continue
		}
		if st := w.waits(i, senders); st != nil && st.ch == ch {
			next := slices.Clone(senders)
			next[i].next++
			if w.proceed(i, next) {
				list = append(list, outcome{next, st, f})
			}
		}
	}
	return list
}

// proceed lets sender i run until it waits or finishes. It updates senders. The
// result is false if a sender is going to panic.
func (w *ownerWalker) proceed(i int, senders []progress) bool {
	for ; senders[i].next < len(w.chosen[i].steps); senders[i].next++ {
		st := w.chosen[i].steps[senders[i].next]
		if st.send != nil {
			break
		}
		if w.closed(st.ch, senders) {
			return false
		}
	}
	for i := range senders {
		if st := w.waits(i, senders); st != nil && w.closed(st.ch, senders) {
			return false
		}
	}
	return true
}

// replace makes a new channel for ch. It returns the progress of the senders.
func (w *ownerWalker) replace(ch *types.Var, senders []progress) []progress {
	senders = slices.Clone(senders)
	for i, s := range w.senders {
		if !senders[i].started || !slices.Contains(s.channels, ch) {
			continue
		}
		st := w.waits(i, senders)
		if st != nil && st.ch != ch {
			senders[i].old = true
			continue
		}
		if st != nil {
			w.report(st, token.NoPos)
		}
		senders[i] = progress{}
	}
	return senders
}

// report records that a sender can wait forever for st. If the owner returns,
// ret is the position where it does.
func (w *ownerWalker) report(st *step, ret token.Pos) {
	if l := (&leak{send: st.send, ret: ret}); l.before(w.leaks[st.ch]) {
		w.leaks[st.ch] = l
	}
}

// evaluated calls f for n and the nodes in it, in the order in which their
// evaluation ends. Operands come before the operation, and the arguments of a go
// statement before the statement itself. Function literals are not entered, and
// neither is a right operand of && or || that is never evaluated.
func evaluated(info *types.Info, n ast.Node, f func(ast.Node)) {
	var parents []ast.Node
	flow.Inspect(n, func(n ast.Node) bool {
		if n == nil {
			last := len(parents) - 1
			f(parents[last])
			parents = parents[:last]
			return true
		}
		if x, ok := n.(*ast.BinaryExpr); ok && (x.Op == token.LAND || x.Op == token.LOR) {
			if value, known := evaluate(info, x.X); known && value == (x.Op == token.LOR) {
				evaluated(info, x.X, f)
				return false
			}
		}
		parents = append(parents, n)
		return true
	})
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

// variable returns the variable that x refers to, or nil if x is not simply a
// variable.
func variable(info *types.Info, x ast.Expr) *types.Var {
	id, ok := ast.Unparen(x).(*ast.Ident)
	if !ok {
		return nil
	}
	v, _ := info.Uses[id].(*types.Var)
	return v
}

// successors returns the blocks that can follow b. If b ends with a condition of
// an if or for statement whose value is known, there is only one.
//
// The condition of a case in a switch statement is not considered. In
// "switch x { case true: }", the graph has the constant true as the condition,
// but it stands for x == true.
func successors(info *types.Info, b *flow.Block) []*flow.Block {
	if len(b.Succs) == 2 {
		switch b.Succs[0].Kind {
		case cfg.KindIfThen, cfg.KindForBody:
			value, known := evaluate(info, b.Nodes[len(b.Nodes)-1].(ast.Expr))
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
func evaluate(info *types.Info, x ast.Expr) (value, known bool) {
	if v := info.Types[x].Value; v != nil {
		return constant.BoolVal(v), true
	}
	switch x := ast.Unparen(x).(type) {
	case *ast.UnaryExpr:
		if x.Op == token.NOT {
			value, known = evaluate(info, x.X)
			return !value, known
		}
	case *ast.BinaryExpr:
		if x.Op == token.LAND || x.Op == token.LOR {
			decisive := x.Op == token.LOR
			for _, operand := range []ast.Expr{x.X, x.Y} {
				if value, known := evaluate(info, operand); known && value == decisive {
					return value, true
				}
			}
		}
	}
	return false, false
}

// received returns the expression whose result the statement n uses or assigns
// directly, and nil if n is something else. In the communication of a select
// case that does not send, this is the receive. Receives in its operands do not
// belong to the case: they happen earlier.
func received(n ast.Node) ast.Expr {
	switch n := n.(type) {
	case *ast.ExprStmt:
		return ast.Unparen(n.X)
	case *ast.AssignStmt:
		if len(n.Rhs) == 1 {
			return ast.Unparen(n.Rhs[0])
		}
	case *ast.ValueSpec:
		if len(n.Values) == 1 {
			return ast.Unparen(n.Values[0])
		}
	}
	return nil
}
