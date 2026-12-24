// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package chanleak

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"

	"golang.org/x/tools/go/cfg"

	"github.com/vietnamesekid/gomend/internal/flow"
)

// This file decides what loops of the owner mean for the walk in paths.go. These
// two functions differ by one line. The first is correct. The second leaks if
// any value but the last is an error:
//
//	for _, x := range list {
//		go func() { errc <- check(x) }()
//	}
//	for range list {
//		err := <-errc
//		if err != nil {
//			log.Print(err) // second function: return err
//		}
//	}
//
// The analyzer cannot count iterations, so it looks at how the owner leaves the
// second loop. These are the assumptions:
//
//   - The normal exit of a loop is the one that its own condition takes: the end
//     of "for cond" or of a range loop. The loop has then received everything
//     that is sent on its channels, even if it had no iteration. This misses a
//     leak if an iteration can end without a receive, as after a timeout.
//   - Any other way out is early, such as return, break or goto. Senders that
//     wait go on waiting. This is wrong if the program knows that nothing is
//     left, as in "if complete() { return }".
//   - Usually, it knows that from a count, as in "if n++; n == len(list)". If
//     such a condition decides whether the owner receives again, the branch on
//     which it does not is not followed. See findCounts.
//   - "for {" and a range loop over a channel that nothing closes have no normal
//     exit. If they receive a value repeatedly, the component is given up.
//
// A sender is repeated if its go statement can run again for the same channels.
// It then stands for many goroutines, the copies. The chosen sequence is that of
// the first copy:
//
//   - The others can do anything that the sender can do. If they test a
//     condition that can change, such as a call or a field, they can find another
//     result than the first one. The owner is taken to agree with the copy from
//     which it has received last, except about the variables of an iteration.
//   - After a receive, the first copy still waits, because another one may have
//     sent the value. Only the normal exit of a loop ends that.
//   - A sender that closes the channel is assumed to wait for all copies before,
//     as in "wg.Wait(); close(ch)". So the channel is not closed before the
//     normal exit of a loop.

// A loop is a for or range statement.
type loop struct {
	start    *flow.Block  // where each iteration starts; the normal exit is Succs[1]
	exits    bool         // whether there is a normal exit
	channels []*types.Var // from which it receives
}

// has reports whether b is a part of l.
func (l *loop) has(b *flow.Block) bool {
	done := b.Stmt == l.start.Stmt && (b.Kind == cfg.KindForDone || b.Kind == cfg.KindRangeDone)
	return !done && inside(b.Stmt, l.start.Stmt)
}

// findLoops sets w.loops to the loops that receive repeatedly.
func (w *ownerWalker) findLoops() {
	for _, start := range w.graph.Blocks {
		l := &loop{start: start}
		switch start.Kind {
		case cfg.KindForLoop:
			l.exits = len(successors(w.info, start)) == 2
		case cfg.KindRangeLoop:
			ch := w.rangesOver(start)
			l.exits = ch == nil || w.closes[ch]
		case cfg.KindForBody:
			if start.Stmt.(*ast.ForStmt).Cond != nil {
				continue // the loop starts with its condition
			}
		default:
			continue
		}
		again := func(b *flow.Block) bool { return reaches(b, l.has, start) }
		for b, channels := range w.receiving {
			for _, ch := range channels {
				if l.has(b) && !l.has(w.makes[ch]) {
					l.channels = append(l.channels, ch)
					if slices.ContainsFunc(b.Succs, again) {
						w.loops[start] = l
					}
				}
			}
		}
	}
}

// unclear reports whether b receives from ch, but not in a loop that has a normal
// exit and receives repeatedly.
func (w *ownerWalker) unclear(b *flow.Block, ch *types.Var) bool {
	unclear := true
	for _, l := range w.loops {
		if l.has(b) && slices.Contains(l.channels, ch) {
			if !l.exits {
				return true
			}
			unclear = false
		}
	}
	return unclear
}

// reaches reports whether a path from b comes to one of the goals, only through
// blocks that are allowed. These can include b itself.
func reaches(b *flow.Block, allowed func(*flow.Block) bool, goals ...*flow.Block) bool {
	seen := make(map[*flow.Block]bool)
	var visit func(b *flow.Block) bool
	visit = func(b *flow.Block) bool {
		if seen[b] || !allowed(b) {
			return false
		}
		seen[b] = true
		return slices.Contains(goals, b) || slices.ContainsFunc(b.Succs, visit)
	}
	return visit(b)
}

// findRepeated finds out whether s, which has the index i, is repeated.
func (w *ownerWalker) findRepeated(i int, s *sender) {
	for _, ch := range s.channels {
		if w.graph.OnCycle(findBlock(w.graph, s.stmt), w.makes[ch]) {
			w.repeated[i] = true
			w.copied[ch] = true
		}
	}
	if w.repeated[i] && w.tracker != nil {
		w.tracker.count(s.graph) // each condition is evaluated again
	}
}

// understood reports whether the repeated senders can be judged. One cannot if
//
//   - it can send twice, or close a channel;
//   - some of its channels, but not all, are new each time;
//   - the owner receives from one of its channels where no loop with a normal
//     exit receives repeatedly, as in "the first result wins";
//   - the owner starts it and receives in the same loop, as in "start one,
//     receive one".
func (w *ownerWalker) understood() bool {
	for i := range w.repeated {
		for _, seq := range w.sequences[i] {
			if len(seq.steps) > 1 || len(seq.steps) == 1 && seq.steps[0].send == nil {
				return false
			}
		}
		start := findBlock(w.graph, w.senders[i].stmt)
		for _, ch := range w.senders[i].channels {
			if !w.copied[ch] {
				return false
			}
			old := func(b *flow.Block) bool { return b != w.makes[ch] }
			for b, channels := range w.receiving {
				if slices.Contains(channels, ch) &&
					(w.unclear(b, ch) || reaches(start, old, b) && reaches(b, old, start)) {
					return false
				}
			}
		}
	}
	return true
}

// copies returns the outcomes of a receive from ch if a copy of the repeated
// sender i sends the value.
func (w *ownerWalker) copies(i int, ch *types.Var, senders []progress, f facts) []outcome {
	var list []outcome
	differs := func(v *types.Var) bool { return v.Pos() > ch.Pos() } // may be new for each copy
	for _, seq := range w.sequences[i] {
		if !senders[i].started || len(seq.steps) == 0 || seq.steps[0].ch != ch {
			continue
		}
		st := seq.steps[0]
		g := slices.DeleteFunc(slices.Clone(f), func(a fact) bool { return a.subject == st.value })
		possible := true
		for _, a := range seq.facts {
			if value, known := g.value(a); known {
				possible = possible && value == a.value
			} else if !slices.ContainsFunc(a.vars, differs) {
				g = g.with(a)
			}
		}
		if possible {
			list = append(list, outcome{senders, st, g})
		}
	}
	return list
}

// follow continues after the end of b with its successor next. The normal exit of
// a loop lets the senders go on that wait for a channel of the loop.
func (w *ownerWalker) follow(b, next *flow.Block, senders []progress, f facts) {
	if next == w.uncertain[b] {
		return
	}
	if l := w.loops[b]; l != nil && l.exits && next == b.Succs[1] {
		senders = slices.Clone(senders)
		for i := range senders {
			for st := w.waits(i, senders); st != nil && slices.Contains(l.channels, st.ch); st = w.waits(i, senders) {
				senders[i].next++
				if !w.proceed(i, senders) {
					return
				}
			}
		}
	}
	w.walk(next, 0, senders, f)
}

// findCounts sets w.uncertain. The key is a block that ends with a condition
// about a count, and the value is the branch that is not followed.
//
// A condition is about a count if it mentions len, cap or an integer that ++, --
// or an operator such as += changes, that is the key of a range loop, or that is
// in the header of a loop. A variable that gets a value computed from itself or
// from one of these is a count, too. Booleans are treated in the same way, as
// they can hold the result of a comparison.
func (w *ownerWalker) findCounts(owner ast.Node) {
	counts := map[types.Object]bool{
		types.Universe.Lookup("len"): true,
		types.Universe.Lookup("cap"): true,
	}
	isCount := func(obj types.Object) bool { return counts[obj] }

	// add adds the variables in the expressions that can hold a count, or the
	// result of a comparison with one.
	add := func(list ...ast.Expr) {
		for _, obj := range objects(w.info, list...) {
			basic, ok := obj.Type().Underlying().(*types.Basic)
			if ok && basic.Info()&(types.IsInteger|types.IsBoolean) != 0 {
				counts[obj] = true
			}
		}
	}
	ast.Inspect(owner, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.IncDecStmt:
			add(n.X)
		case *ast.AssignStmt:
			if n.Tok != token.ASSIGN && n.Tok != token.DEFINE {
				add(n.Lhs...)
				break
			}
			targets := objects(w.info, n.Lhs...)
			for _, obj := range objects(w.info, n.Rhs...) {
				if isCount(obj) || slices.Contains(targets, obj) {
					add(n.Lhs...)
				}
			}
		case *ast.ForStmt:
			add(n.Cond)
		case *ast.RangeStmt:
			if _, ok := w.info.TypeOf(n.X).Underlying().(*types.Chan); !ok {
				add(n.X, n.Key)
			}
		}
		return true
	})

	// Find the branches after which the owner receives no more from the same
	// channels in a loop, but would do so on the other branch.
	starts := slices.Collect(maps.Keys(w.loops))
	makes := slices.Collect(maps.Values(w.makes))
	old := func(b *flow.Block) bool { return !slices.Contains(makes, b) }
	for _, b := range w.graph.Blocks {
		if len(b.Succs) != 2 || b.Succs[0].Kind != cfg.KindIfThen && b.Succs[0].Kind != cfg.KindSwitchCaseBody {
			continue
		}
		// The condition is the last expression. The tag of a switch statement
		// comes before the first case.
		var list []ast.Expr
		for _, n := range b.Nodes {
			if x, ok := n.(ast.Expr); ok {
				list = append(list, x)
			}
		}
		if !slices.ContainsFunc(objects(w.info, list...), isCount) {
			continue
		}
		for i, succ := range b.Succs {
			if !reaches(succ, old, starts...) && reaches(b.Succs[1-i], old, starts...) {
				w.uncertain[b] = succ
			}
		}
	}
}

// objects returns the objects that the expressions mention. An expression can be
// nil.
func objects(info *types.Info, list ...ast.Expr) []types.Object {
	var found []types.Object
	for _, x := range list {
		if x == nil {
			continue
		}
		ast.Inspect(x, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if obj := info.ObjectOf(id); obj != nil {
					found = append(found, obj)
				}
			}
			return true
		})
	}
	return found
}
