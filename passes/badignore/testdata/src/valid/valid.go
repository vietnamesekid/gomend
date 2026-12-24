// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package valid has no directives that badignore reports.
package valid

func validDirectives() {
	//gomend:ignore chanleak a reason
	_ = make(chan int)

	_ = make(chan int) //gomend:ignore chanleak a reason
}

func unknownAnalyzer() {
	//gomend:ignore nosuchname a reason
	_ = make(chan int)
}

func otherDirectives() {
	//other:ignore
	_ = make(chan int)

	//other:ignore chanleak
	_ = make(chan int)

	//gomend:other chanleak
	_ = make(chan int)
}

func ordinaryComments() {
	// gomend:ignore
	_ = make(chan int)

	// gomend:ignore chanleak
	_ = make(chan int)
}
