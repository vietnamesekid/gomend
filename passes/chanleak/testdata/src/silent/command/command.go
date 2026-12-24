// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package command has goroutines that are started by the main function of a
// program, and by functions that only resemble it.
package main

type server struct{}

// The program ends when main returns, and its goroutines with it.
func main() {
	ch := make(chan int)
	go func() { ch <- 1 }()

	func() {
		ch := make(chan int) // want "^ch: sender of ch$"
		go func() { ch <- 1 }()
	}()
	server{}.main()
	notMain()
}

func (server) main() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
}

func notMain() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
}
