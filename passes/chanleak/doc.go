// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package chanleak defines an Analyzer that reports goroutines that may block
// forever sending on a channel.
//
// The analyzer is under development. It does not yet understand goroutines that
// are started in a loop and share a channel, or that send in a loop.
//
// # Analyzer chanleak
//
// chanleak: report goroutines that may block forever sending on a channel
//
// A send on an unbuffered channel blocks until another goroutine receives the
// value. If a function starts a goroutine that sends on such a channel and then
// returns without receiving, the goroutine never finishes, and the memory it
// refers to is never freed.
//
// For example, if ctx is canceled before work returns, nothing receives from
// ch and the goroutine leaks:
//
//	func bad(ctx context.Context) (int, error) {
//		ch := make(chan int)
//		go func() {
//			ch <- work()
//		}()
//		select {
//		case v := <-ch:
//			return v, nil
//		case <-ctx.Done():
//			return 0, ctx.Err()
//		}
//	}
//
// Giving the channel room for the value lets the send complete, whether or not
// the function is still waiting:
//
//	ch := make(chan int, 1)
//
// This lets the goroutine finish, but it does not cancel the work that the
// goroutine is doing.
//
// # What is reported
//
// The analyzer looks at each unbuffered channel that a function creates and
// keeps to itself. It reports the call to make if there is a path on which a
// goroutine still waits to send on the channel when the function
//
//   - returns; or
//   - creates the channel again, as in a loop that never ends.
//
// Several goroutines may send on the channel, and each may send several values.
// If a goroutine uses several channels, they are judged together. This function
// is correct, because the goroutine sends either a result or an error, and the
// function receives both:
//
//	func good() (int, error) {
//		res, errc := make(chan int), make(chan error)
//		go func() {
//			v, err := work()
//			if err != nil {
//				errc <- err
//				return
//			}
//			res <- v
//		}()
//		select {
//		case v := <-res:
//			return v, nil
//		case err := <-errc:
//			return 0, err
//		}
//	}
//
// Without the return statement in the goroutine, it would send on res after an
// error, when nothing receives any more, and res would be reported.
//
// It does not suggest a change, because it does not yet check whether a buffer
// is the right one.
//
// # What is not reported
//
// The analyzer is silent if it does not know every send and receive. That is so
// if the channel is returned, stored, passed to a function, or received from in
// a nested function, or if the send is in a select statement with another case.
// It is also silent about the main function of a program, because all goroutines
// end when that returns.
//
// These cases are not analyzed yet:
//
//   - A goroutine that is started repeatedly for the same channel, or that
//     sends in a loop.
//   - A function that receives from the channel in a loop, unless each iteration
//     has a new channel, or the function leaves the loop after the receive. How
//     many values the loop receives is not known. A range loop over the channel
//     is analyzed if a goroutine closes the channel.
//   - A goroutine that also sends on or closes a channel that is not analyzed
//     itself, such as a buffered one.
//   - A goroutine that is not started by a go statement with a function literal,
//     as in wg.Go(func() { ... }).
//   - Large functions: a goroutine with more than 16 different sequences of
//     sends and closes, or more than 8 sends in one of them, and channels for
//     which more than 64 combinations of these sequences, or more than 10,000
//     states of the function, would have to be checked.
//
// Some problems are missed:
//
//   - A path that ends with a call that never returns is not reported. That is
//     right for os.Exit, but runtime.Goexit, and so the Fatal method of a test,
//     ends only the calling goroutine.
//   - A function that recovers from a panic returns, but this is not seen.
//   - In "a && <-ch" and "a || <-ch", the receive is taken to happen, unless a
//     is a constant that decides the result.
//   - If one goroutine closes a channel on which another one waits to send, the
//     program is taken to panic, although the close may come later.
//   - In a select statement with a default case, a channel that a goroutine
//     closes is taken to be closed already, so the default case is not chosen.
//
// # Known false reports
//
// The analyzer does not see that two conditions always agree. It reports this
// function, although it is correct:
//
//	func correct(ok bool) int {
//		ch := make(chan int)
//		if ok {
//			go func() { ch <- 1 }()
//		}
//		if ok {
//			return <-ch
//		}
//		return 0
//	}
//
// The same holds for conditions in the goroutine, as in
//
//	if err != nil {
//		errc <- err
//	}
//	if err == nil {
//		res <- v
//	}
//
// and for a received value that tells what the goroutine does next. Here, res is
// reported because the function can return after the receive from errc:
//
//	go func() {
//		v, err := work()
//		errc <- err
//		if err == nil {
//			res <- v
//		}
//	}()
//	if err := <-errc; err != nil {
//		return 0, err
//	}
//	return <-res, nil
//
// The analyzer also does not see that a case of a switch statement is never
// chosen because it is constant, as in "case debug:", or that a function never
// gets past a receive from an unrelated channel on which nothing is sent.
package chanleak
