// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package escape has channels that are used in different ways. A channel with a
// use that the analyzer does not understand must not be a candidate. Next to it
// is a function that differs in one detail, whose channel is a candidate.
package escape

type channel chan int

func (channel) method() {}

type box struct{ ch chan int }

var global chan int

func work() int            { return 1 }
func cond() bool           { return true }
func use(...any)           {}
func pass(ch chan int) int { return 0 }
func value(v int) int      { return v }

// The allowed uses.

func receivedByExpression() int {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	return <-ch
}

func receivedInSelect(done chan bool) int {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	select {
	case v, ok := <-ch:
		use(ok)
		return v
	case <-done:
		return 0
	}
}

func receivedByRange() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() {
		ch <- 1
		close(ch)
	}()
	for v := range ch {
		use(v)
	}
}

func neverReceived() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
}

func closedByDefer() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() {
		defer close(ch)
		ch <- 1
	}()
	<-ch
}

func lengthInOwner() int {
	ch := make(chan int) // want "^ch: sender of ch; length used$"
	go func() { ch <- 1 }()
	return len(ch)
}

func capacityInSender() {
	ch := make(chan int) // want "^ch: sender of ch; length used$"
	go func() { ch <- cap(ch) }()
	<-ch
}

func lengthInOtherFunctions() {
	ch := make(chan int) // want "^ch: sender of ch; length used$"
	go func() { ch <- 1 }()
	go func() { use(len(ch)) }()
	defer func() { use(cap(ch)) }()
	<-ch
}

func parentheses() {
	ch := make(chan int) // want "^ch: sender of ch; length used$"
	go (func() {
		defer (close)((ch))
		(ch) <- 1
	})()
	use((<-(ch)), len((ch)))
	for range ch {
	}
}

// Arguments of go and defer statements belong to the function that contains
// the statement.

func receivedInGoArgument() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	go use(<-ch)
}

func receivedInGoroutine() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	go func() { use(<-ch) }()
}

func receivedInDeferArgument() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	defer use(<-ch)
}

func receivedInDeferredFunction() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	defer func() { use(<-ch) }()
}

func receivedInArgumentOfSender() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	go func(v int) { use(v) }(<-ch)
}

// The channel leaves the function.

func returned() chan int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	return ch
}

func returnedElement() int {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	return <-ch
}

func passedToFunction() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	use(ch)
}

func elementPassedToFunction() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	use(<-ch)
}

func passedBySender() {
	ch := make(chan int)
	go func() { ch <- pass(ch) }()
	<-ch
}

func passedNothingBySender() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- pass(nil) }()
	<-ch
}

func passedToSender() {
	ch := make(chan int)
	go func(c chan int) { ch <- 1 }(ch)
	<-ch
}

func otherPassedToSender(other chan int) {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func(c chan int) { ch <- 1 }(other)
	<-ch
}

func sentOnChannel(other chan chan int) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	other <- ch
}

func elementSentOnChannel(other chan int) {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	other <- <-ch
}

func sentOnItself() {
	ch := make(chan any)
	go func() { ch <- ch }()
	<-ch
}

func lengthSentOnItself() {
	ch := make(chan any) // want "^ch: sender of ch; length used$"
	go func() { ch <- len(ch) }()
	<-ch
}

func convertedToDirectional() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	<-(<-chan int)(ch)
}

func convertedInSender() {
	ch := make(chan int)
	go func() {
		ch <- 1
		(chan<- int)(ch) <- 2
	}()
	<-ch
}

func elementConverted() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	use(int64(<-ch))
}

// The channel gets a second name, or is stored.

func storedInVariable() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	other := ch
	<-other
}

func elementStoredInVariable() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	other := <-ch
	use(other)
}

func assignedToBlank() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	_ = ch
}

func elementAssignedToBlank() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	_ = <-ch
}

func storedInField(b *box) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	b.ch = ch
}

func fieldWithSameName(b *box) {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	b.ch = nil
}

func storedInCompositeLiteral() box {
	ch := make(chan int)
	go func() { ch <- 1 }()
	return box{ch: ch}
}

func keyWithSameName() box {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	return box{ch: nil}
}

func storedAsMapKey() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	use(map[chan int]int{ch: 1})
}

func elementStoredAsMapKey() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	use(map[int]int{<-ch: 1})
}

func appended(list []any) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	use(append(list, ch))
}

func elementAppended(list []any) {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	use(append(list, <-ch))
}

func addressTaken() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	use(&ch)
}

func elementNegated() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	use(-<-ch)
}

// The variable gets another channel.

func reassigned() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	<-ch
	ch = make(chan int)
}

func shadowedInsteadOfReassigned() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	<-ch
	{
		ch := make(chan int)
		use(ch)
	}
}

func reassignedWithNewVariable() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	ch, v := make(chan int), <-ch
	use(v)
}

func reassignedByRange(list []chan int) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	for _, ch = range list {
	}
}

func shadowedByRange(list []chan int) {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	for _, ch := range list {
		use(ch)
	}
}

func reassignedBySelect(other chan chan int) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	select {
	case ch = <-other:
	}
}

func shadowedBySelect(other chan chan int) {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	select {
	case ch := <-other:
		use(ch)
	}
}

// Uses in other expressions.

func compared() bool {
	ch := make(chan int)
	go func() { ch <- 1 }()
	return ch == nil
}

func elementCompared() bool {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	return <-ch == 0
}

func typeSwitch() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	switch any(ch).(type) {
	}
}

func typeSwitchOnElement() {
	ch := make(chan any) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	switch (<-ch).(type) {
	}
}

func methodCalled() {
	ch := make(channel)
	go func() { ch <- 1 }()
	ch.method()
}

func methodValue() {
	ch := make(channel)
	go func() { ch <- 1 }()
	use(ch.method)
}

func methodOfOtherVariable(other channel) {
	ch := make(channel) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	other.method()
}

func labelWithSameName() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
ch:
	for {
		<-ch
		break ch
	}
}

func printed() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	println(ch)
}

func elementPrinted() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	println(<-ch)
}

// The receive is in the wrong function.

func receivedInFunctionLiteral() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	return func() int { return <-ch }()
}

func receivedAsArgumentOfFunctionLiteral() int {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	return func(v int) int { return v }(<-ch)
}

func rangeInGoroutine() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	go func() {
		for range ch {
		}
	}()
}

func receivedBySender() {
	ch := make(chan int)
	go func() {
		ch <- 1
		<-ch
	}()
	<-ch
}

func receivedByOwnerOnly(other chan int) {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() {
		ch <- 1
		<-other
	}()
	<-ch
}

// The close is in the wrong function.

func closedBySender() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() {
		ch <- 1
		close(ch)
	}()
	<-ch
}

func closedByOwner() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	<-ch
	close(ch)
}

func closedByDeferInOwner() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	defer close(ch)
	<-ch
}

func closedByOtherGoroutine() {
	ch := make(chan int) // want "^ch: sender of ch; sender of ch$"
	go func() { ch <- 1 }()
	go func() { close(ch) }()
	<-ch
}

func closedByOtherSender() {
	ch := make(chan int) // want "^ch: sender of ch; sender of ch$"
	go func() { ch <- 1 }()
	go func() {
		ch <- 2
		close(ch)
	}()
	<-ch
}

func closedInFunctionOfSender() {
	ch := make(chan int)
	go func() {
		defer func() { close(ch) }()
		ch <- 1
	}()
	<-ch
}

func closedByGoStatement() {
	ch := make(chan int)
	go func() {
		ch <- 1
		go close(ch)
	}()
	<-ch
}

// A function that has the name of a built-in function.

func shadowedClose() {
	close := func(chan int) {}
	ch := make(chan int)
	go func() {
		ch <- 1
		close(ch)
	}()
	<-ch
}

func shadowedLen() int {
	len := func(chan int) int { return 0 }
	ch := make(chan int)
	go func() { ch <- 1 }()
	return len(ch)
}

// The send is in the wrong function.

func sentByOwner() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	<-ch
	ch <- 2
}

func sentInFunctionLiteral() {
	ch := make(chan int)
	func() { ch <- 1 }()
	<-ch
}

func sentInDeferredFunction() {
	ch := make(chan int)
	defer func() { ch <- 1 }()
	<-ch
}

func sentInFunctionOfSender() {
	ch := make(chan int)
	go func() {
		func() { ch <- 1 }()
	}()
	<-ch
}

func sentInBlockOfSender() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() {
		{
			ch <- 1
		}
	}()
	<-ch
}

func sentInGoroutineOfSender() {
	ch := make(chan int)
	go func() {
		go func() { ch <- 1 }()
	}()
	<-ch
}

// The channel of the inner function belongs to that function, which starts the
// goroutine.
func ownerIsFunctionLiteral() {
	func() {
		ch := make(chan int) // want "^ch: sender of ch$"
		go func() { ch <- 1 }()
		<-ch
	}()
}

func senderStartedByFunctionLiteral() {
	ch := make(chan int)
	func() {
		go func() { ch <- 1 }()
	}()
	<-ch
}

var ownerInPackageVariable = func() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	<-ch
}
