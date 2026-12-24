// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package silent has channels that are only used in ways that the analyzer
// understands, but that must not be candidates for another reason. Next to each
// is a function that differs in one detail, whose channel is a candidate.
package silent

import (
	"context"
	"os"
	"sync"
	"time"
)

func work() (int, error) { return 0, nil }
func cond() bool         { return true }
func use(...any)         {}

// The definition of the variable.

func defined() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
}

func declared() {
	var ch = make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
}

func definedTogether() {
	res, errc := make(chan int), make(chan error) // want "^res: sender of res$" "^errc: sender of errc$"
	go func() { res <- 1 }()
	go func() { errc <- nil }()
}

func declaredTogether() {
	var (
		n         = 1
		res, errc = make(chan int), make(chan error) // want "^res: sender of res$" "^errc: sender of errc$"
	)
	go func() { res <- n }()
	go func() { errc <- nil }()
}

func definedInIf() {
	if ch := make(chan int); cond() { // want "^ch: sender of ch$"
		go func() { ch <- 1 }()
	}
}

func definedInLoop() {
	for range 3 {
		ch := make(chan int) // want "^ch: sender of ch$"
		go func() { ch <- 1 }()
	}
}

func definedInOrder() {
	outer, v := make(chan int), func() int { // want "^outer: sender of outer$"
		inner := make(chan int) // want "^inner: sender of inner$"
		go func() { inner <- 1 }()
		return <-inner
	}()
	go func() { outer <- v }()
}

func declaredThenAssigned() {
	var ch chan int
	ch = make(chan int)
	go func() { ch <- 1 }()
}

func parameterAssigned(ch chan int) {
	ch = make(chan int)
	go func() { ch <- 1 }()
}

func parameter(ch chan int) {
	go func() { ch <- 1 }()
}

// The new variable is n. The channel is assigned to the existing variable.
func parameterRedefined(ch chan int) {
	ch, n := make(chan int), 1
	go func() { ch <- n }()
}

// A declaration may give the variable another type than the make call has.
func declaredWithType() {
	var ch chan int = make(chan int)
	go func() { ch <- 1 }()
}

func declaredWithDirectionalType() {
	var ch chan<- int = make(chan int)
	go func() { ch <- 1 }()
}

var packageVariable = make(chan int)

func sendsOnPackageVariable() {
	go func() { packageVariable <- 1 }()
}

func definedInParentheses() {
	ch := (make(chan int)) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
}

func madeByFunction() {
	newChan := func() chan int { return make(chan int) }
	ch := newChan()
	go func() { ch <- 1 }()
}

func makeShadowed(make func(int) chan int) {
	ch := make(0)
	go func() { ch <- 1 }()
}

// The size.

func sizeZero() {
	ch := make(chan int, 0) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
}

func sizeOne() {
	ch := make(chan int, 1)
	go func() { ch <- 1 }()
}

func sizeVariable(n int) {
	ch := make(chan int, n)
	go func() { ch <- 1 }()
}

func sizeConstant() {
	const size = 0
	ch := make(chan int, size)
	go func() { ch <- 1 }()
}

func sizeOtherLiteral() {
	ch := make(chan int, 0x0)
	go func() { ch <- 1 }()
}

func sizeInParentheses() {
	ch := make(chan int, (0))
	go func() { ch <- 1 }()
}

// The type.

type channel chan int

type alias = chan int

type generic[T any] chan T

func namedType() {
	ch := make(channel) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
}

func aliasType() {
	ch := make(alias) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
}

func elementTypeParameter[T any](v T) {
	ch := make(chan T) // want "^ch: sender of ch$"
	go func() { ch <- v }()
}

func genericType[T any](v T) {
	ch := make(generic[T]) // want "^ch: sender of ch$"
	go func() { ch <- v }()
}

func typeParameter[C ~chan int]() {
	ch := make(C)
	go func() { ch <- 1 }()
}

// Nothing can receive from this channel.
func sendOnlyType() {
	ch := make(chan<- int)
	go func() { ch <- 1 }()
}

// The owner. See package command for the main function of a program.

func main() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
}

// The sender.

func noSender() {
	ch := make(chan int)
	go func() { use(len(ch)) }()
	<-ch
}

func twoSenders() {
	ch := make(chan int) // want "^ch: sender of ch; sender of ch$"
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
}

func startedByWaitGroup() {
	var wg sync.WaitGroup
	ch := make(chan int)
	wg.Go(func() { ch <- 1 })
}

func startedByGoStatement() {
	var wg sync.WaitGroup
	ch := make(chan int) // want "^ch: sender of ch$"
	wg.Add(1)
	go func() {
		defer wg.Done()
		ch <- 1
	}()
}

func startedByName() {
	ch := make(chan int)
	send := func() { ch <- 1 }
	go send()
}

func startedAsArgument() {
	ch := make(chan int)
	go use(func() { ch <- 1 })
}

func startedAfterConversion() {
	ch := make(chan int)
	go (func())(func() { ch <- 1 })()
}

// A send in a select statement.

func selectWithSendOnly() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() {
		select {
		case ch <- 1:
		}
	}()
}

func selectWithOtherCase(done chan bool) {
	ch := make(chan int)
	go func() {
		select {
		case ch <- 1:
		case <-done:
		}
	}()
}

func selectWithDefault() {
	ch := make(chan int)
	go func() {
		select {
		case ch <- 1:
		default:
		}
	}()
}

func selectWithSendInBody(done chan bool) {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() {
		select {
		case <-time.After(time.Second):
			ch <- 1
		case <-done:
			ch <- 2
		}
	}()
}

// A send that may be repeated.

func sendInLoop() {
	ch := make(chan int)
	go func() {
		for cond() {
			ch <- 1
		}
	}()
}

func sendInLoopThenReturn() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() {
		for cond() {
			ch <- 1
			return
		}
	}()
}

func sendInRangeOverFunc(seq func(func() bool)) {
	ch := make(chan int)
	go func() {
		for range seq {
			ch <- 1
		}
	}()
}

func receiveInRangeOverFunc(seq func(func() bool)) {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	for range seq {
		<-ch
	}
}

func sendAfterLoop() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() {
		for cond() {
		}
		ch <- 1
	}()
}

func sendAsPostStatement() {
	ch := make(chan int)
	go func() {
		for ; cond(); ch <- 1 {
		}
	}()
}

func sendAsInitStatement() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() {
		for ch <- 1; cond(); {
		}
	}()
}

func sendRepeatedByGoto() {
	ch := make(chan int)
	go func() {
	again:
		ch <- 1
		if cond() {
			goto again
		}
	}()
}

func sendSkippedByGoto() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() {
		if cond() {
			goto end
		}
		ch <- 1
	end:
	}()
}

func selectInLoop() {
	ch := make(chan int)
	go func() {
		for cond() {
			select {
			case ch <- 1:
			}
		}
	}()
}

func oneOfTwoSendsInLoop() {
	ch := make(chan int)
	go func() {
		ch <- 1
		for cond() {
			ch <- 2
		}
	}()
}

func senderStartedInLoop() {
	ch := make(chan int) // want "^ch: sender of ch$"
	for cond() {
		go func() { ch <- 1 }()
	}
}

// Code that never runs.

func sendUnreachable() {
	ch := make(chan int)
	go func() {
		return
		ch <- 1
	}()
}

func sendBeforeReturn() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() {
		ch <- 1
		return
	}()
}

func senderUnreachable() {
	ch := make(chan int)
	os.Exit(1)
	go func() { ch <- 1 }()
}

func senderBeforeExit() {
	ch := make(chan int) // want "^ch: sender of ch$"
	go func() { ch <- 1 }()
	os.Exit(1)
}

func oneOfTwoSendersUnreachable() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	return
	go func() { ch <- 2 }()
}

// Other channels of the sender.

type server struct{ errc chan error }

func groupOfCandidates() {
	res := make(chan int)    // want "^res: sender of errc, res$"
	errc := make(chan error) // want "^errc: sender of errc, res$"
	go func() {
		v, err := work()
		if err != nil {
			errc <- err
			return
		}
		res <- v
		close(errc)
	}()
}

func groupWithBufferedChannel() {
	res := make(chan int)
	errc := make(chan error, 1)
	go func() {
		v, err := work()
		if err != nil {
			errc <- err
			return
		}
		res <- v
	}()
}

func groupWithField(s *server) {
	res := make(chan int)
	go func() {
		s.errc <- nil
		res <- 1
	}()
}

func groupWithClosedField(s *server) {
	res := make(chan int)
	go func() {
		defer close(s.errc)
		res <- 1
	}()
}

func fieldOnlyReceived(s *server) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		<-s.errc
		res <- 1
	}()
}

func groupWithPackageVariable() {
	res := make(chan int)
	go func() {
		packageVariable <- 1
		res <- 1
	}()
}

func groupWithParameterOfSender(other chan int) {
	res := make(chan int)
	go func(c chan int) {
		c <- 1
		res <- 1
	}(other)
}

func groupWithCallResult(get func() chan int) {
	res := make(chan int)
	go func() {
		get() <- 1
		res <- 1
	}()
}

func groupWithConversion(other chan int) {
	res := make(chan int)
	go func() {
		(chan<- int)(other) <- 1
		res <- 1
	}()
}

// The sender only closes done, so it is not a sender of done.
func groupWithClosedChannel() {
	done := make(chan bool)
	res := make(chan int)
	go func() {
		defer close(done)
		res <- 1
	}()
	<-done
}

func groupWithSelect(done, other chan int) {
	res := make(chan int)
	go func() {
		select {
		case other <- 1:
		case <-done:
		}
		res <- 1
	}()
}

func groupWithRepeatedSend() {
	res, items := make(chan int), make(chan int)
	go func() {
		for cond() {
			items <- 1
		}
		res <- 1
	}()
}

func groupWithEscapingChannel() {
	res, errc := make(chan int), make(chan error)
	go func() {
		res <- 1
		errc <- nil
	}()
	use(errc)
}

// It is not known how often, or whether, the sender calls the inner function.

func groupWithSendInFunction(other chan int) {
	res := make(chan int)
	go func() {
		use(func() { other <- 1 })
		res <- 1
	}()
}

func groupWithCloseInFunction(other chan int) {
	res := make(chan int)
	go func() {
		defer func() { close(other) }()
		res <- 1
	}()
}

func groupWithReceiveInFunction(other chan int) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		use(func() { <-other })
		res <- 1
	}()
}

// The inner channel is a candidate, but the sender of res is given up because it
// stores a channel in a variable.
func groupWithOwnGoroutine() {
	res := make(chan int)
	go func() {
		inner := make(chan int) // want "^inner: sender of inner$"
		go func() { inner <- 1 }()
		res <- <-inner
	}()
}

// The sender lets other code use a channel, which may then send on it unseen.
// A channel that can only be received from does no harm.

func fail(chan error, error) {}

func newChan() (chan int, error) { return nil, nil }

func otherPassed(other chan int) {
	res := make(chan int)
	go func() {
		use(other)
		res <- 1
	}()
}

func otherSendOnlyPassed(other chan<- int) {
	res := make(chan int)
	go func() {
		use(other)
		res <- 1
	}()
}

func otherReceiveOnlyPassed(other <-chan int) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		use(other)
		res <- 1
	}()
}

func otherElementPassed(other chan int) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		use(<-other)
		res <- 1
	}()
}

func otherLengthPassed(other chan int) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		use(len(other), cap(other))
		res <- 1
	}()
}

func otherReceivedByRange(other chan int) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		for range other {
		}
		res <- 1
	}()
}

func otherNamedTypePassed(other channel) {
	res := make(chan int)
	go func() {
		use(other)
		res <- 1
	}()
}

func otherStored(other chan int) {
	res := make(chan int)
	go func() {
		c := other
		use(<-c)
		res <- 1
	}()
}

func otherReceiveOnlyStored(other <-chan int) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		c := other
		use(<-c)
		res <- 1
	}()
}

func otherElementStored(other chan int) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		c := <-other
		use(c)
		res <- 1
	}()
}

func otherStoredInStruct(other chan error) {
	res := make(chan int)
	go func() {
		use(server{errc: other})
		res <- 1
	}()
}

func nilStoredInStruct(other chan error) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		use(server{errc: nil}, <-other)
		res <- 1
	}()
}

func otherCompared(other chan int) {
	res := make(chan int)
	go func() {
		use(other == nil)
		res <- 1
	}()
}

func otherReceiveOnlyCompared(other <-chan int) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		use(other == nil)
		res <- 1
	}()
}

func otherAssigned(other chan int) {
	res := make(chan int)
	go func() {
		other = nil
		res <- 1
	}()
}

func otherReceiveOnlyAssigned(other <-chan int) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		other = nil
		res <- 1
	}()
}

func otherAddressTaken(other chan int) {
	res := make(chan int)
	go func() {
		use(&other)
		res <- 1
	}()
}

func otherSentOnCandidate(other chan int) {
	res := make(chan any)
	go func() { res <- other }()
}

func otherReceiveOnlySentOnCandidate(other <-chan int) {
	res := make(chan any) // want "^res: sender of res$"
	go func() { res <- other }()
}

func otherPassedInFunction(other chan int) {
	res := make(chan int)
	go func() {
		use(func() { use(other) })
		res <- 1
	}()
}

func otherReceiveOnlyPassedInFunction(other <-chan int) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		use(func() { use(other) })
		res <- 1
	}()
}

func otherReturnedByFunction(other chan int) {
	res := make(chan int)
	go func() {
		use(func() any { return other })
		res <- 1
	}()
}

func otherElementReturnedByFunction(other chan int) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		use(func() any { return <-other })
		res <- 1
	}()
}

func fieldPassed(s *server) {
	res := make(chan int)
	go func() {
		fail(s.errc, nil)
		res <- 1
	}()
}

func fieldElementPassed(s *server) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		fail(nil, <-s.errc)
		res <- 1
	}()
}

func elementOfSlicePassed(list []chan int) {
	res := make(chan int)
	go func() {
		use(list[0])
		res <- 1
	}()
}

func elementOfReceiveOnlySlicePassed(list []<-chan int) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		use(list[0])
		res <- 1
	}()
}

func callResultPassed(get func() chan int) {
	res := make(chan int)
	go func() {
		use(get())
		res <- 1
	}()
}

func callResultReceived(get func() chan int) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		use(<-get())
		res <- 1
	}()
}

func callResultReceiveOnlyPassed(get func() <-chan int) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		use(get())
		res <- 1
	}()
}

func severalCallResultsStored() {
	res := make(chan int)
	go func() {
		_, err := newChan()
		use(err)
		res <- 1
	}()
}

func receivedChannelStored(other chan chan int) {
	res := make(chan int)
	go func() {
		c, ok := <-other
		use(ok, <-c)
		res <- 1
	}()
}

func receivedReceiveOnlyChannelStored(other chan (<-chan int)) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		c, ok := <-other
		use(ok, <-c)
		res <- 1
	}()
}

func madeInSender() {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		use(<-make(chan int))
		res <- 1
	}()
}

func madeAndStoredInSender() {
	res := make(chan int)
	go func() {
		c := make(chan int)
		use(<-c)
		res <- 1
	}()
}

func contextReceived(ctx context.Context) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		<-ctx.Done()
		res <- 1
	}()
}

func contextStored(ctx context.Context) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		done := ctx.Done()
		<-done
		use(time.After(1))
		res <- 1
	}()
}

// The owner evaluates the argument, but the parameter belongs to the sender.
func parameterOfSenderPassed(other chan int) {
	res := make(chan int)
	go func(c chan int) {
		use(c)
		res <- 1
	}(other)
}

func parameterOfSenderReceived(other chan int) {
	res := make(chan int) // want "^res: sender of res$"
	go func(c chan int) {
		<-c
		res <- 1
	}(other)
}

func typeParameterPassed[C ~chan int | ~chan<- int](other C) {
	res := make(chan int)
	go func() {
		use(other)
		res <- 1
	}()
}

func otherTypeParameterPassed[T ~int | ~string](v T) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		use(v)
		res <- 1
	}()
}

// The analyzer cannot see that fail sends on the field.
func hiddenInMethod(s *server) {
	res := make(chan int) // want "^res: sender of res$"
	go func() {
		if _, err := work(); err != nil {
			s.fail(err)
			return
		}
		res <- 1
	}()
}

func (s *server) fail(err error) { s.errc <- err }

// Giving up one channel can make it necessary to give up others.

func chainOfCandidates() {
	a, b, c := make(chan int), make(chan int), make(chan int) // want "^a: sender of a, b$" "^b: sender of a, b; sender of b, c$" "^c: sender of b, c$"
	go func() {
		a <- 1
		b <- 1
	}()
	go func() {
		b <- 1
		c <- 1
	}()
}

func chainFromLast() {
	a, b, c := make(chan int), make(chan int), make(chan int)
	go func() {
		a <- 1
		b <- 1
	}()
	go func() {
		b <- 1
		c <- 1
	}()
	use(c)
}

func chainFromFirst() {
	a, b, c := make(chan int), make(chan int), make(chan int)
	go func() {
		a <- 1
		b <- 1
	}()
	go func() {
		b <- 1
		c <- 1
	}()
	use(a)
}

func chainLeavesOthers() {
	a, b, c := make(chan int), make(chan int), make(chan int) // want "^c: sender of c$"
	go func() {
		a <- 1
		b <- 1
	}()
	go func() { b <- 1 }()
	go func() { c <- 1 }()
	use(a)
}
