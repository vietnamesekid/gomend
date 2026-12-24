// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package invalid has directives that have no effect.
package invalid

func missingName() {
	/* want "^badignore: gomend:ignore directive has no effect: the analyzer name and the reason are missing$" */ //gomend:ignore
	_ = make(chan int)
}

func missingReason() {
	/* want "^badignore: gomend:ignore directive for chanleak has no effect: the reason is missing$" */ //gomend:ignore chanleak
	_ = make(chan int)
}

func afterCode() {
	_ = make(chan int) /* want "directive for atomicmix has no effect" */ //gomend:ignore atomicmix
}
