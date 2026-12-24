// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package multisend has goroutines that send several values on one channel, or
// several goroutines that do. The names of the functions have the same meaning
// as in package basic.
package multisend

import "time"

const enabled, disabled = true, false

func work() (int, error) { return 0, nil }
func cond() bool         { return true }
func number() int        { return 0 }
func use(...any)         {}

// Several senders.

func badTwoSenders() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
}

func badTwoSendersOneReceive() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
	<-ch
}

func okTwoSendersTwoReceives() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
	<-ch
	<-ch
}

func okTwoReceivesInOneStatement() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
	use(<-ch, <-ch)
}

func badOneReceiveInOneStatement(other chan int) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
	use(<-ch, <-other)
}

// The second receive waits for the second sender, which is not started yet.
func okReceiveTwiceBeforeSecondStart() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	<-ch
	<-ch
	go func() { ch <- 2 }()
}

func badReceiveOnceBeforeSecondStart() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	<-ch
	go func() { ch <- 2 }()
}

func okSecondStartReceivesInArgument() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	go func(v int) { ch <- v }(<-ch)
	<-ch
}

func badSecondStartReceivesInArgument() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	go func(v int) { ch <- v }(<-ch)
}

func okSenderInEachBranch() {
	ch := make(chan int)
	if cond() {
		go func() { ch <- 1 }()
	} else {
		go func() { ch <- 2 }()
	}
	<-ch
}

func badSecondSenderInBranch() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if cond() {
		go func() { ch <- 2 }()
	}
	<-ch
}

// The first answer wins, and the other goroutine leaks.
func badFirstOfTwo() int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
	select {
	case v := <-ch:
		return v
	case v := <-ch:
		return -v
	}
}

func okBothInEveryCase() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
	select {
	case v := <-ch:
		return v + <-ch
	case v := <-ch:
		return v - <-ch
	}
}

// Several sends in one sender.

func badTwoSends() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		ch <- 1
		ch <- 2
	}()
}

func badTwoSendsOneReceive() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		ch <- 1
		ch <- 2
	}()
	<-ch
}

func okTwoSendsTwoReceives() {
	ch := make(chan int)
	go func() {
		ch <- 1
		ch <- 2
	}()
	<-ch
	<-ch
}

// The third receive blocks forever, so the function does not return.
func okTwoSendsThreeReceives() {
	ch := make(chan int)
	go func() {
		ch <- 1
		ch <- 2
	}()
	<-ch
	<-ch
	<-ch
}

func badTwoSendsInSelect() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		select {
		case ch <- 1:
		}
		select {
		case ch <- 2:
		}
	}()
	<-ch
}

func okTwoSendsInSelect() {
	ch := make(chan int)
	go func() {
		select {
		case ch <- 1:
		}
		select {
		case ch <- 2:
		}
	}()
	<-ch
	<-ch
}

func badSendInBodyOfSend() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		select {
		case ch <- 1:
			ch <- 2
		}
	}()
	<-ch
}

func okSendInBodyOfReceive(other chan int) {
	ch := make(chan int)
	go func() {
		select {
		case <-other:
			ch <- 2
		}
	}()
	<-ch
}

func okSendInEachBranch() {
	ch := make(chan int)
	go func() {
		if cond() {
			ch <- 1
		} else {
			ch <- 2
		}
	}()
	<-ch
}

func badSendInEachBranch() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		if cond() {
			ch <- 1
		} else {
			ch <- 2
		}
	}()
}

func badSendInBranchAndAfter() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		if cond() {
			ch <- 1
		}
		ch <- 2
	}()
	<-ch
}

func okSendInBranchThatReturns() {
	ch := make(chan int)
	go func() {
		if cond() {
			ch <- 1
			return
		}
		ch <- 2
	}()
	<-ch
}

func okSendInLoopThatReturns() {
	ch := make(chan int)
	go func() {
		for cond() {
			ch <- 1
			return
		}
	}()
	<-ch
}

func badSendInLoopThatReturns() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		for cond() {
			ch <- 1
			return
		}
	}()
}

func badSendInLoopThatEndsAndAfter() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		for {
			ch <- 1
			break
		}
		ch <- 2
	}()
	<-ch
}

func okSentValueIsReceiveOrCall(other chan int) {
	ch := make(chan int)
	go func() {
		ch <- <-other
		ch <- number()
	}()
	<-ch
	<-ch
}

func badSentValueIsReceiveOrCall(other chan int) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		ch <- <-other
		ch <- number()
	}()
	<-ch
}

// Conditions of the sender with a constant value.

func okSecondSendIfFalse() {
	ch := make(chan int)
	go func() {
		ch <- 1
		if disabled && cond() {
			ch <- 2
		}
	}()
	<-ch
}

func badSecondSendIfTrue() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		ch <- 1
		if enabled && cond() {
			ch <- 2
		}
	}()
	<-ch
}

// Senders that do not reach their end.

func badSendThenEndlessLoop() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		ch <- 1
		for {
			use()
		}
	}()
}

func okSendThenEndlessLoop() {
	ch := make(chan int)
	go func() {
		ch <- 1
		for {
			use()
		}
	}()
	<-ch
}

func badSendThenBlocked() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		ch <- 1
		ch <- 2
		select {}
	}()
	<-ch
}

func okSendThenBlocked() {
	ch := make(chan int)
	go func() {
		ch <- 1
		select {}
	}()
	<-ch
}

// The panic ends the program, so what follows does not matter.
func okPanicInBranch() {
	ch := make(chan int)
	go func() {
		if cond() {
			panic("failed")
		}
		ch <- 1
	}()
	<-ch
}

func badPanicInBranch() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		if cond() {
			panic("failed")
		}
		ch <- 1
	}()
}

func badPanicAfterSends() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		ch <- 1
		ch <- 2
		panic("failed")
	}()
	<-ch
}

func okPanicBetweenSends() {
	ch := make(chan int)
	go func() {
		ch <- 1
		panic("failed")
		ch <- 2
	}()
	<-ch
}

// Range loops, and channels that are closed.

func okRange() {
	ch := make(chan int)
	go func() {
		defer close(ch)
		ch <- 1
		ch <- 2
	}()
	for v := range ch {
		use(v)
	}
}

func badRangeWithReturn() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		defer close(ch)
		ch <- 1
		ch <- 2
	}()
	for v := range ch {
		if v == 1 {
			return
		}
	}
}

func okRangeWithReturnAfterReceive() {
	ch := make(chan int)
	go func() {
		defer close(ch)
		ch <- 1
		ch <- 2
	}()
	for v := range ch {
		if v == 1 {
			<-ch
			return
		}
	}
}

// Nothing closes the channel, so the program must know in another way when to
// leave the loop, and may be right. The analyzer does not try to find out.

func okRangeWithoutClose() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
	n := 0
	for range ch {
		if n++; n == 2 {
			break
		}
	}
}

func missedRangeWithoutClose() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
	for range ch {
		if cond() {
			break
		}
	}
}

// The loop body runs only once, so only one value is received.
func badRangeWithoutCloseThatEnds() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
	for range ch {
		break
	}
}

func okReceiveTwiceWithClose() {
	ch := make(chan int)
	go func() {
		defer close(ch)
		ch <- 1
	}()
	<-ch
	<-ch
}

func badReceiveOnceWithClose() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		defer close(ch)
		ch <- 1
		ch <- 2
	}()
	<-ch
}

// A send on a closed channel, or a second close, panics and ends the program.

func okSendAfterClose() {
	ch := make(chan int)
	go func() {
		ch <- 1
		close(ch)
		ch <- 2
	}()
	<-ch
}

func badSendBeforeClose() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		ch <- 1
		ch <- 2
		close(ch)
	}()
	<-ch
}

func badSendThenCloseTwice() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		ch <- 1
		close(ch)
		close(ch)
	}()
}

func okRangeClosedByGoStatement() {
	ch := make(chan int)
	go func() {
		ch <- 1
		go close(ch)
	}()
	for range ch {
	}
}

func silentClosedByGoStatement() {
	ch := make(chan int)
	go func() {
		ch <- 1
		go close(ch)
	}()
}

func badClosedBySender() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		ch <- 1
		close(ch)
	}()
}

func okCloseInLoop() {
	ch := make(chan int)
	go func() {
		ch <- 1
		for cond() {
			close(ch)
		}
	}()
	<-ch
}

func badCloseInLoop() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		ch <- 1
		for cond() {
			close(ch)
		}
	}()
}

func okCloseThatOtherSenderDoesNotExpect() {
	ch := make(chan int)
	go func() {
		ch <- 1
		close(ch)
	}()
	<-ch
	go func() { ch <- 2 }()
}

func badOtherSenderWithoutClose() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		ch <- 1
	}()
	<-ch
	go func() { ch <- 2 }()
}

// Receives in a loop. The number of them is not known, so the analyzer gives up.

func okReceiveInCountedLoop() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
	for range 2 {
		<-ch
	}
}

func missedReturnInCountedLoop() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
	for range 2 {
		if v := <-ch; v == 1 {
			return
		}
	}
}

func badReturnWithoutLoop() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
	if v := <-ch; v == 1 {
		return
	}
	<-ch
}

// This is a leak however often the loop receives, but the analyzer has given up.
func missedReturnBeforeLoop() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
	if cond() {
		return
	}
	for range 2 {
		<-ch
	}
}

func badReturnBeforeReceives() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
	if cond() {
		return
	}
	<-ch
	<-ch
}

// Nothing is sent while the loop runs, so the number of receives is known.
func badReceiveInLoopBeforeStart(other chan int) {
	ch := make(chan int) // want "sending to ch: function can return"
	for cond() {
		select {
		case <-ch:
		case <-other:
		}
	}
	go func() { ch <- 1 }()
}

func okReceiveInLoopBeforeStart(other chan int) {
	ch := make(chan int)
	for cond() {
		select {
		case <-ch:
		case <-other:
		}
	}
	go func() { ch <- 1 }()
	<-ch
}

func okReceiveUntilCount() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
	n := 0
	for {
		select {
		case <-ch:
			if n++; n == 2 {
				return
			}
		case <-time.After(time.Second):
			use()
		}
	}
}

func badReceiveOnceInLoop() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
	for {
		select {
		case <-ch:
			return
		case <-time.After(time.Second):
			use()
		}
	}
}

// The same variable used again. Each sender is received from before the next one
// starts.
func okReusedAfterReceive() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	<-ch
	go func() { ch <- 2 }()
	<-ch
}

func badReusedAfterTimeout() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	select {
	case <-ch:
	case <-time.After(time.Second):
	}
	go func() { ch <- 2 }()
	<-ch
}

// A new channel in each iteration.

func okLoop() {
	for {
		ch := make(chan int)
		go func() { ch <- 1 }()
		go func() { ch <- 2 }()
		<-ch
		<-ch
	}
}

func badLoop() {
	for {
		ch := make(chan int) // want "sending to ch: the channel can be replaced"
		go func() { ch <- 1 }()
		go func() { ch <- 2 }()
		<-ch
	}
}

// The sender of the last iteration has finished, so it does not send again
// before it is started again.
func okLoopReceiveBeforeStart() {
	for {
		ch := make(chan int)
		if cond() {
			<-ch
			<-ch
			return
		}
		go func() {
			ch <- 1
			ch <- 2
		}()
		<-ch
		<-ch
	}
}

func badLoopReceiveAfterStart() {
	for {
		ch := make(chan int) // want "sending to ch: function can return"
		go func() {
			ch <- 1
			ch <- 2
		}()
		if cond() {
			<-ch
			return
		}
		<-ch
		<-ch
	}
}
