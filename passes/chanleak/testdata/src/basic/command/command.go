// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command has a goroutine that ends with the program, and one that does not.
package main

func main() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	badNotMain()
}

func badNotMain() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
}
