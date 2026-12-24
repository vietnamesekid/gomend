// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package atomicmix defines an Analyzer that reports variables that are
// accessed both through sync/atomic and directly.
//
// The analyzer is under development and does not report any diagnostics yet.
//
// # Analyzer atomicmix
//
// atomicmix: report variables accessed both atomically and directly
//
// A variable that one goroutine changes with a function of the sync/atomic
// package must not be read or written directly by another goroutine at the same
// time. Doing so is a data race: a direct read may see a stale value, and a
// direct write may be lost.
//
// For example, count may run while another goroutine is in start:
//
//	type server struct {
//		active int64
//	}
//
//	func (s *server) start() {
//		atomic.AddInt64(&s.active, 1)
//	}
//
//	func (s *server) count() int64 {
//		return s.active
//	}
//
// The direct read must be atomic too:
//
//	func (s *server) count() int64 {
//		return atomic.LoadInt64(&s.active)
//	}
//
// Declaring the field as an atomic.Int64 prevents the mistake, because the
// value is then accessible only through atomic methods. The standard go fix
// command can make that change, but only when every access is already atomic.
//
// Making a single access atomic is not always enough. Code that reads a
// variable and then writes a value that depends on it may need a
// compare-and-swap operation or a lock.
package atomicmix
