// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package ignored has a directive without a reason that is itself ignored.
package ignored

func ignored() {
	//gomend:ignore badignore a reason
	//gomend:ignore chanleak
	_ = make(chan int)
}
