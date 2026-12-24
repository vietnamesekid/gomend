// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package chanleak defines an Analyzer that reports goroutines that may block
// forever sending on a channel.
//
// The analyzer is under development. It finds the simplest form of the problem:
// one goroutine that sends one value.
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
// keeps to itself. It reports the call to make if there is a path on which the
// function starts the goroutine and then, without receiving,
//
//   - returns; or
//   - creates the channel again, as in a loop that never ends.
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
//   - Several goroutines that send on the channel, or one that is started
//     repeatedly.
//   - A goroutine that has several send statements, or that also sends on or
//     closes other channels.
//   - A goroutine that is not started by a go statement with a function literal,
//     as in wg.Go(func() { ... }).
//
// Some problems are missed:
//
//   - A path that ends with a call that never returns is not reported. That is
//     right for os.Exit, but runtime.Goexit, and so the Fatal method of a test,
//     ends only the calling goroutine.
//   - A function that recovers from a panic returns, but this is not seen.
//   - In "a && <-ch", the receive is taken to happen even if a is false, also if
//     a is constant.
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
// It also does not see that a case of a switch statement is never chosen because
// it is constant, as in "case debug:".
package chanleak
