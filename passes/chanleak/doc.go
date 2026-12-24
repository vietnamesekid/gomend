// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package chanleak defines an Analyzer that reports goroutines that may block
// forever sending on a channel.
//
// The analyzer is under development. It does not yet understand goroutines that
// send in a loop.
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
// A loop may start goroutines that send on the same channel. If another loop
// receives the values and returns early, the goroutines whose values have not
// been received leak:
//
//	func bad(list []string) error {
//		errc := make(chan error)
//		for _, x := range list {
//			go func() { errc <- check(x) }()
//		}
//		for range list {
//			if err := <-errc; err != nil {
//				return err
//			}
//		}
//		return nil
//	}
//
// If the loop remembers the error and goes on, the function is correct. The
// analyzer does not know how often a loop runs. It takes a loop that ends through
// its own condition to have received everything, and a return, break or goto in
// the loop to come too early. An exit that depends on a count, as in
// "if n++; n == len(list) { return }", is not reported.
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
//   - A goroutine that sends in a loop.
//   - A function that receives repeatedly in a loop without a condition of its
//     own, as in "for {", or in a range loop over a channel that no goroutine
//     closes. When such a loop ends is not known.
//   - A goroutine that a loop starts repeatedly for the same channel, if it can
//     send twice or closes a channel, if only some of its channels are new in
//     each iteration, or if the loop that starts it also receives.
//   - A function that starts goroutines in a loop and receives from their channel
//     outside a loop, or only once, as when the first result is enough.
//   - A goroutine that also sends on or closes a channel that is not analyzed
//     itself, such as a buffered one.
//   - A goroutine that is not started by a go statement with a function literal,
//     as in wg.Go(func() { ... }).
//   - A goroutine that tests a captured variable that it assigns itself, or that
//     the function assigns after the go statement. It is not clear which value
//     the goroutine sees.
//   - Large functions: a goroutine with more than 16 different sequences of
//     sends and closes, or more than 8 sends in one of them, and channels for
//     which more than 64 combinations of these sequences, or more than 10,000
//     states of the function, would have to be checked. Many conditions that
//     depend on each other add to the states.
//
// Some problems are missed:
//
//   - Two equal conditions are taken to agree, even if they contain a call, a
//     field or something else that can change in between. For example, a function
//     that tests ctx.Err() != nil before it starts the goroutine, and returns if
//     ctx.Err() != nil after that, is not reported. A condition in a loop can
//     have another result each time.
//   - A loop that ends through its own condition may have received too little,
//     for example because it goes on after a timeout.
//   - A return that depends on a count is not reported, even if the count is
//     wrong, or is meant to be lower, as when a majority is enough. That includes
//     conditions such as "len(list) == 0" after goroutines were started in a loop.
//   - If a loop starts goroutines that send on a channel, and another goroutine
//     closes it, the close is taken to come after all sends.
//   - A goroutine that is started in each iteration of a loop, with a new channel,
//     is taken to do the same with the channel each time. If an earlier condition
//     rules that out, a leak in a later iteration is not seen.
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
// If two conditions agree, or exclude each other, the analyzer does not follow
// the paths on which they do not. So this function is not reported:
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
// The same holds for conditions in the goroutine, for a variable that the
// goroutine sends and tests, and for a flag that is set to a constant, as in
// "started := false" and "started = true". But the analyzer does not see that
// conditions depend on each other in these cases, and may report correct code:
//
//   - A variable gets a copy, or a value that is computed from others, as in
//     "failed := err != nil". The same holds for a known value, as in
//     "ok := false", if another function can change the variable.
//   - The goroutine tests a parameter that has the value of a variable.
//   - The goroutine sends something else than nil or a variable of its own that
//     it tests: another constant, a captured variable, or a struct with a field
//     that both sides test.
//   - The received value is not assigned to a variable, as in
//     "if <-errc != nil", or it is the variable of a range loop, or the zero
//     value of a closed channel.
//   - The value was received from a channel that has no goroutine in common with
//     the reported one, directly or through other channels. The analyzer looks
//     at such channels separately, and takes the value to be unknown.
//   - The conditions are the cases of type switches.
//   - The conditions need arithmetic, as in "n > 3" and "n > 2".
//   - The conditions have the same parts, but are written in another way, as in
//     "a && b" and "b && a". From "a && b" the analyzer learns about a and b
//     only if it is true, and from "a || b" only if it is false.
//
// It also does not see
//
//   - that a function never gets past a receive from such a separate channel,
//     because nothing more is sent on it;
//   - that a loop has at least one iteration, as in "for range 2";
//   - that a condition with a call, a field or a variable that another function
//     can change has the same result each time, if a loop evaluates it again, or
//     if it is in a goroutine that a loop starts repeatedly;
//   - that a goroutine sees a later value of a captured variable, if the loop that
//     starts it assigns the variable again, which is a data race;
//   - that everything has been received when a function leaves a loop, if it knows
//     that in another way than from a count. Examples are
//     "if complete() { return }", a value that is known to be the last one, and a
//     channel that is closed when all goroutines are done.
package chanleak
