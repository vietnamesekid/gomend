// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package chanleak defines an Analyzer that reports goroutines that may block
// forever sending on a channel.
//
// The analyzer is under development and does not report any diagnostics yet.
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
package chanleak
