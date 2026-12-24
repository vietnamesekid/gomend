// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package twochannels has goroutines that send on several channels. The names of
// the functions have the same meaning as in package basic.
package twochannels

import "context"

const disabled = false

func work() (int, error) { return 0, nil }
func cond() bool         { return true }
func maybe() bool        { return true }
func use(...any)         {}

// A result or an error. The sender sends one of the two, so one receive is
// enough.

func okOneSelect() (int, error) {
	res := make(chan int)
	errc := make(chan error)
	go func() {
		v, err := work()
		if err != nil {
			errc <- err
			return
		}
		res <- v
	}()
	select {
	case v := <-res:
		return v, nil
	case err := <-errc:
		return 0, err
	}
}

func badOneSelectSendsBoth() (int, error) {
	res := make(chan int) // want "sending to res: function can return"
	errc := make(chan error)
	go func() {
		v, err := work()
		if err != nil {
			errc <- err
		}
		res <- v
	}()
	select {
	case v := <-res:
		return v, nil
	case err := <-errc:
		return 0, err
	}
}

func badOneSelectTimeout(ctx context.Context) (int, error) {
	res := make(chan int)    // want "sending to res: function can return"
	errc := make(chan error) // want "sending to errc: function can return"
	go func() {
		v, err := work()
		if err != nil {
			errc <- err
			return
		}
		res <- v
	}()
	select {
	case v := <-res:
		return v, nil
	case err := <-errc:
		return 0, err
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

func okOneSelectAfterTimeout(ctx context.Context) (int, error) {
	res := make(chan int)
	errc := make(chan error)
	go func() {
		v, err := work()
		if err != nil {
			errc <- err
			return
		}
		res <- v
	}()
	select {
	case v := <-res:
		return v, nil
	case err := <-errc:
		return 0, err
	case <-ctx.Done():
		select {
		case <-res:
		case <-errc:
		}
		return 0, ctx.Err()
	}
}

// If an error is sent, the last receive blocks, and the function does not return.
func okReceiveResultAfterTimeout(ctx context.Context) {
	res := make(chan int)
	errc := make(chan error)
	go func() {
		v, err := work()
		if err != nil {
			errc <- err
			return
		}
		res <- v
	}()
	select {
	case <-res:
	case <-errc:
	case <-ctx.Done():
		<-res
	}
}

func badPollResultAfterTimeout(ctx context.Context) {
	res := make(chan int)    // want "sending to res: function can return"
	errc := make(chan error) // want "sending to errc: function can return"
	go func() {
		v, err := work()
		if err != nil {
			errc <- err
			return
		}
		res <- v
	}()
	select {
	case <-res:
	case <-errc:
	case <-ctx.Done():
		select {
		case <-res:
		default:
		}
	}
}

func okOneSelectClose() {
	res := make(chan int)
	errc := make(chan error)
	go func() {
		if v, err := work(); err != nil {
			errc <- err
			close(errc)
		} else {
			res <- v
			close(res)
		}
	}()
	select {
	case <-res:
	case <-errc:
	}
}

func okOneSelectDeferClose() {
	res := make(chan int)
	errc := make(chan error)
	go func() {
		defer close(res)
		defer close(errc)
		v, err := work()
		if err != nil {
			errc <- err
			return
		}
		res <- v
	}()
	select {
	case <-res:
	case <-errc:
	}
}

func badOneSelectDeferClose() {
	res := make(chan int)    // want "sending to res: function can return"
	errc := make(chan error) // want "sending to errc: function can return"
	go func() {
		defer close(res)
		defer close(errc)
		v, err := work()
		if err != nil {
			errc <- err
			return
		}
		res <- v
	}()
	select {
	case <-res:
	case <-errc:
	default:
	}
}

func okOneSelectInLoop(tick chan int) error {
	res := make(chan int)
	errc := make(chan error)
	go func() {
		v, err := work()
		if err != nil {
			errc <- err
			return
		}
		res <- v
	}()
	for {
		select {
		case <-res:
			return nil
		case err := <-errc:
			return err
		case <-tick:
			use()
		}
	}
}

func badOneSelectInLoop(tick chan int) error {
	res := make(chan int)    // want "sending to res: function can return"
	errc := make(chan error) // want "sending to errc: function can return"
	go func() {
		v, err := work()
		if err != nil {
			errc <- err
			return
		}
		res <- v
	}()
	for {
		select {
		case <-res:
			return nil
		case err := <-errc:
			return err
		case <-tick:
			if cond() {
				return nil
			}
		}
	}
}

func okOneSelectInLoopUntilDone(tick chan int) {
	res := make(chan int)
	errc := make(chan error)
	go func() {
		v, err := work()
		if err != nil {
			errc <- err
			return
		}
		res <- v
	}()
	for done := false; !done; {
		select {
		case <-res:
			done = true
		case <-errc:
			done = true
		case <-tick:
		}
	}
}

func okThreeChannelsOneSelect(ctx context.Context) {
	res := make(chan int)
	errc := make(chan error)
	canceled := make(chan bool)
	go func() {
		v, err := work()
		switch {
		case ctx.Err() != nil:
			canceled <- true
		case err != nil:
			errc <- err
		default:
			res <- v
		}
	}()
	select {
	case <-res:
	case <-errc:
	case <-canceled:
	}
}

// If canceled is the one that is sent on, the function does not return.
func okThreeChannelsOneNotReceived(ctx context.Context) {
	res := make(chan int)
	errc := make(chan error)
	canceled := make(chan bool)
	go func() {
		v, err := work()
		switch {
		case ctx.Err() != nil:
			canceled <- true
		case err != nil:
			errc <- err
		default:
			res <- v
		}
	}()
	select {
	case <-res:
	case <-errc:
	}
}

func badThreeChannelsOneSelectTimeout(ctx context.Context) {
	res := make(chan int)       // want "sending to res: function can return"
	errc := make(chan error)    // want "sending to errc: function can return"
	canceled := make(chan bool) // want "sending to canceled: function can return"
	go func() {
		v, err := work()
		switch {
		case ctx.Err() != nil:
			canceled <- true
		case err != nil:
			errc <- err
		default:
			res <- v
		}
	}()
	select {
	case <-res:
	case <-errc:
	case <-canceled:
	case <-ctx.Done():
	}
}

// Conditions that always agree.

func okConditionsExclude() {
	res := make(chan int)
	errc := make(chan error)
	go func() {
		v, err := work()
		if err != nil {
			errc <- err
		}
		if err == nil {
			res <- v
		}
	}()
	select {
	case <-res:
	case <-errc:
	}
}

func badConditionsDoNotExclude() {
	res := make(chan int) // want "sending to res: function can return"
	errc := make(chan error)
	go func() {
		v, err := work()
		if err != nil {
			errc <- err
		}
		if v == 0 {
			res <- v
		}
	}()
	select {
	case <-res:
	case <-errc:
	}
}

func okValueTellsWhatFollows() (int, error) {
	res := make(chan int)
	errc := make(chan error)
	go func() {
		v, err := work()
		errc <- err
		if err == nil {
			res <- v
		}
	}()
	if err := <-errc; err != nil {
		return 0, err
	}
	return <-res, nil
}

func badValueDoesNotTellWhatFollows() (int, error) {
	res := make(chan int) // want "sending to res: function can return"
	errc := make(chan error)
	go func() {
		v, err := work()
		errc <- err
		if v == 0 {
			res <- v
		}
	}()
	if err := <-errc; err != nil {
		return 0, err
	}
	return <-res, nil
}

// Both channels, one after the other. The sender cannot send on second before
// first is received.

func okBothInOrder() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		second <- 2
	}()
	<-first
	<-second
}

func badOnlyFirst() {
	first, second := make(chan int), make(chan int) // want "sending to second: function can return"
	go func() {
		first <- 1
		second <- 2
	}()
	<-first
}

func badNeither() {
	first, second := make(chan int), make(chan int) // want "sending to first: function can return"
	go func() {
		first <- 1
		second <- 2
	}()
}

// The function waits for the wrong channel, and does not return.
func okOnlySecond() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		second <- 2
	}()
	<-second
}

// The order in which one statement receives.

func badInOrderInOneStatement() {
	first, second := make(chan int), make(chan int) // want "sending to first: function can return"
	go func() {
		first <- 1
		second <- 2
		first <- 3
	}()
	use(<-first, <-second)
}

func okOutOfOrderInOneStatement() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		second <- 2
		first <- 3
	}()
	use(<-second, <-first)
}

func badOperandFirst(list []chan int) {
	first, second := make(chan int), make(chan int) // want "sending to first: function can return"
	go func() {
		first <- 1
		second <- 2
		first <- 3
	}()
	list[<-first] <- <-list[<-second]
}

func okOperandFirst(list []chan int) {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		second <- 2
		first <- 3
	}()
	list[<-second] <- <-list[<-first]
}

// The operands of the cases come before the choice, the received value after.
func badOperandOfCase(list []chan int) {
	first, second := make(chan int), make(chan int) // want "sending to first: function can return"
	go func() {
		first <- 1
		second <- 2
		first <- 3
	}()
	select {
	case <-second:
	case <-list[<-first]:
		<-second
	}
}

func okOperandOfCase(list []chan int) {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		second <- 2
		first <- 3
	}()
	select {
	case <-first:
	case <-list[<-second]:
	}
}

// The argument is evaluated before the goroutine starts, so nothing is sent.
func okArgumentOfSender() {
	first, second := make(chan int), make(chan int)
	go func(v int) {
		first <- v
		second <- v
	}(<-first)
}

func badArgumentOfSender(other chan int) {
	first, second := make(chan int), make(chan int) // want "sending to first: function can return"
	go func(v int) {
		first <- v
		second <- v
	}(<-other)
}

// A send in a select statement happens before the body of its case.

func badSendsInSelect() {
	first, second := make(chan int), make(chan int) // want "sending to second: function can return"
	go func() {
		select {
		case first <- 1:
			second <- 2
		}
	}()
	<-first
}

func okSendsInSelect() {
	first, second := make(chan int), make(chan int)
	go func() {
		select {
		case first <- 1:
			second <- 2
		}
	}()
	<-second
}

// The left operand decides, so the receive does not happen.
func okOperandThatNeverRuns() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		close(first)
		second <- 2
	}()
	use(disabled && <-first == 1)
	for range first {
		<-second
		return
	}
}

func badOperandThatRuns() {
	first, second := make(chan int), make(chan int) // want "sending to second: function can return"
	go func() {
		first <- 1
		close(first)
		second <- 2
	}()
	use(!disabled && <-first == 1)
	for range first {
		<-second
		return
	}
}

// A receive that several senders wait for. Any of them can go on.

func badEitherSender() {
	first, second := make(chan int), make(chan int) // want "sending to first: function can return" "sending to second: function can return"
	go func() {
		first <- 1
		second <- 2
	}()
	go func() { first <- 3 }()
	<-first
}

func badBothSenders() {
	first, second := make(chan int), make(chan int) // want "sending to second: function can return"
	go func() {
		first <- 1
		second <- 2
	}()
	go func() { first <- 3 }()
	<-first
	<-first
}

func okBothSenders() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		second <- 2
	}()
	go func() { first <- 3 }()
	<-first
	<-first
	<-second
}

// The function goes on only if the first receive was from the first sender.
func badEitherSenderInOneStatement() {
	first, second, third := make(chan int), make(chan int), make(chan int) // want "sending to first: function can return"
	go func() {
		first <- 1
		second <- 2
	}()
	go func() {
		first <- 3
		third <- 4
	}()
	use(<-first, <-second)
}

func okEitherSenderInOneStatement() {
	first, second, third := make(chan int), make(chan int), make(chan int)
	go func() {
		first <- 1
		second <- 2
	}()
	go func() {
		first <- 3
		third <- 4
	}()
	use(<-first, <-second, <-first, <-third)
}

// Closed channels.

func badReceiveFromClosed() {
	first, second := make(chan int), make(chan int) // want "sending to second: function can return"
	go func() {
		first <- 1
		close(first)
		second <- 2
	}()
	<-first
	<-first
}

// Without a close, the second receive blocks forever.
func okReceiveFromNotClosed() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		second <- 2
	}()
	<-first
	<-first
}

func okReceiveFromClosedAndSecond() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		close(first)
		second <- 2
	}()
	<-first
	<-first
	<-second
}

func okCloseUnreachable() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		second <- 2
		return
		close(first)
	}()
	<-first
	<-first
}

// The deferred close happens after the send on second.
func okCloseDeferred() {
	first, second := make(chan int), make(chan int)
	go func() {
		defer close(first)
		first <- 1
		second <- 2
	}()
	<-first
	<-first
}

func badCloseDeferredReceivedInOrder() {
	first, second := make(chan int), make(chan int) // want "sending to first: function can return"
	go func() {
		defer close(second)
		first <- 1
		second <- 2
		first <- 3
	}()
	<-first
	<-second
}

func badCloseBeforeOtherSend() {
	first, second := make(chan int), make(chan int) // want "sending to second: function can return"
	go func() {
		if cond() {
			first <- 1
		}
		close(first)
		second <- 2
	}()
	<-first
}

func badRangeThenReturn() {
	first, second := make(chan int), make(chan int) // want "sending to second: function can return"
	go func() {
		first <- 1
		close(first)
		second <- 2
	}()
	for range first {
	}
}

func okRangeThenReceive() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		close(first)
		second <- 2
	}()
	for range first {
	}
	<-second
}

// The loop goes on until second is received, which never happens.
func okRangeBeforeClose() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		second <- 2
		close(first)
	}()
	for range first {
	}
}

func okRangeOverBoth() {
	items, errc := make(chan int), make(chan error)
	go func() {
		defer close(errc)
		items <- 1
		items <- 2
		close(items)
		if _, err := work(); err != nil {
			errc <- err
		}
	}()
	for range items {
	}
	<-errc
}

func badRangeOverBoth() {
	items, errc := make(chan int), make(chan error) // want "sending to errc: function can return"
	go func() {
		defer close(errc)
		items <- 1
		items <- 2
		close(items)
		if _, err := work(); err != nil {
			errc <- err
		}
	}()
	for range items {
	}
}

// A closed channel is always ready, so the default case is never chosen.
func okDefaultWithClosed() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		close(first)
		second <- 2
	}()
	<-first
	<-first
	select {
	case <-first:
		<-second
	default:
	}
}

func badDefaultWithOther(other chan int) {
	first, second := make(chan int), make(chan int) // want "sending to second: function can return"
	go func() {
		first <- 1
		close(first)
		second <- 2
	}()
	<-first
	<-first
	select {
	case <-other:
		<-second
	default:
	}
}

func okDefaultWithClosedAndOther(other chan int) {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		close(first)
		second <- 2
	}()
	<-first
	<-first
	select {
	case <-first:
		<-second
	case <-other:
		<-second
	default:
	}
}

func badOtherWithClosedAndDefault(other chan int) {
	first, second := make(chan int), make(chan int) // want "sending to second: function can return"
	go func() {
		first <- 1
		close(first)
		second <- 2
	}()
	<-first
	<-first
	select {
	case <-first:
		<-second
	case <-other:
	default:
		<-second
	}
}

// It is not known when the new goroutine closes first, so the analyzer gives up
// both channels of the sender. The next function is correct for the same reason
// as okDefaultWithClosed.

func okDefaultWithClosedByGoStatement() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		go close(first)
		second <- 2
	}()
	<-first
	<-first
	select {
	case <-first:
		<-second
	default:
	}
}

func silentClosedByGoStatement() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		go close(first)
		second <- 2
	}()
	<-first
}

func badClosedBySender() {
	first, second := make(chan int), make(chan int) // want "sending to second: function can return"
	go func() {
		first <- 1
		close(first)
		second <- 2
	}()
	<-first
}

// The channel may not be closed yet when the function gets to the select
// statement. The analyzer assumes that it is.
func missedDefaultBeforeClose() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		close(first)
		second <- 2
	}()
	<-first
	select {
	case <-first:
		<-second
	default:
	}
}

func badDefaultWithoutClose() {
	first, second := make(chan int), make(chan int) // want "sending to second: function can return"
	go func() {
		first <- 1
		second <- 2
	}()
	<-first
	select {
	case <-first:
		<-second
	default:
	}
}

// Only the second sender closes first, and it has not started when the function
// receives a second time.
func okReceiveBeforeCloserStarts() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		second <- 2
	}()
	<-first
	<-first
	go func() {
		if cond() {
			first <- 3
		}
		close(first)
	}()
}

func badReceiveAfterCloserStarts() {
	first, second := make(chan int), make(chan int) // want "sending to second: function can return"
	go func() {
		first <- 1
		second <- 2
	}()
	<-first
	go func() {
		if cond() {
			first <- 3
		}
		close(first)
	}()
	<-first
}

func okRangeBeforeCloserStarts() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		second <- 2
	}()
	for range first {
	}
	go func() {
		if cond() {
			first <- 3
		}
		close(first)
	}()
}

// The second sender panics, which ends the program.
func okOtherSenderCloses() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		close(second)
		first <- 2
		second <- 3
	}()
	<-first
	go func() { second <- 4 }()
}

func badOtherSenderDoesNotClose() {
	first, second := make(chan int), make(chan int) // want "sending to first: function can return" "sending to second: function can return"
	go func() {
		first <- 1
		first <- 2
		second <- 3
	}()
	<-first
	go func() { second <- 4 }()
}

// The first sender closes first twice, and panics.
func okDeferCloseTwice() {
	first, second := make(chan int), make(chan int)
	go func() {
		defer close(first)
		defer close(first)
		if cond() {
			second <- 1
		}
		first <- 2
	}()
	<-first
	go func() { second <- 3 }()
}

func badDeferCloseOnce() {
	first, second := make(chan int), make(chan int) // want "sending to second: function can return"
	go func() {
		defer close(first)
		if cond() {
			second <- 1
		}
		first <- 2
	}()
	<-first
	go func() { second <- 3 }()
}

// Both senders close first, and the second close panics.
func okBothSendersClose() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		close(first)
		second <- 2
	}()
	<-first
	go func() {
		if cond() {
			first <- 3
		}
		close(first)
	}()
}

// New channels in each iteration.

func okLoop() {
	for {
		first, second := make(chan int), make(chan int)
		go func() {
			first <- 1
			second <- 2
		}()
		<-first
		<-second
	}
}

// The new channel for first does not stop the wait for second.
func badLoopOnlyFirst() {
	for {
		first, second := make(chan int), make(chan int) // want "sending to second: the channel can be replaced"
		go func() {
			first <- 1
			second <- 2
		}()
		<-first
	}
}

func badLoopNeither() {
	for {
		first, second := make(chan int), make(chan int) // want "sending to first: the channel can be replaced"
		go func() {
			first <- 1
			second <- 2
		}()
	}
}

func badLoopSecondMadeFirst() {
	for {
		second := make(chan int) // want "sending to second: the channel can be replaced"
		first := make(chan int)
		go func() {
			first <- 1
			second <- 2
		}()
		<-first
	}
}

// The function can return between the two calls to make.
func badLoopReturnBetween() {
	for {
		first := make(chan int)
		if cond() {
			return
		}
		second := make(chan int) // want "sending to second: function can return"
		go func() {
			first <- 1
			second <- 2
		}()
		<-first
	}
}

func okLoopReturnBetween() {
	for {
		first := make(chan int)
		if cond() {
			return
		}
		second := make(chan int)
		go func() {
			first <- 1
			second <- 2
		}()
		<-first
		<-second
	}
}

// The new channel is not closed, so the receive before the return blocks.
func badLoopReceiveFromNewChannel() {
	for {
		first := make(chan int)
		if cond() {
			<-first
			return
		}
		second := make(chan int) // want "sending to second: the channel can be replaced"
		go func() {
			first <- 1
			close(first)
			second <- 2
		}()
		<-first
	}
}

// The sender may be started again for the same second channel.
func silentStartInLoop() {
	second := make(chan int)
	for range 3 {
		first := make(chan int)
		go func() {
			first <- 1
			second <- 2
		}()
		<-first
	}
}

func badStartInLoop() {
	for range 3 {
		second := make(chan int) // want "sending to second: function can return"
		first := make(chan int)
		go func() {
			first <- 1
			second <- 2
		}()
		<-first
	}
}

// Receives in a loop, of which the number is not known.

func okBothInLoop() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		second <- 2
	}()
	for range 2 {
		select {
		case <-first:
		case <-second:
		}
	}
}

func badBothInSelect() {
	first, second := make(chan int), make(chan int) // want "sending to second: function can return"
	go func() {
		first <- 1
		second <- 2
	}()
	select {
	case <-first:
	case <-second:
	}
}

// Channels that are connected through several senders, and others that are not.

func badConnected() {
	a, b, c := make(chan int), make(chan int), make(chan int) // want "sending to c: function can return"
	go func() {
		a <- 1
		b <- 1
	}()
	<-a
	go func() {
		b <- 2
		c <- 2
	}()
	<-b
	<-b
}

func okConnected() {
	a, b, c := make(chan int), make(chan int), make(chan int)
	go func() {
		a <- 1
		b <- 1
	}()
	<-a
	go func() {
		b <- 2
		c <- 2
	}()
	<-b
	<-b
	<-c
}

// The channels a and c come first, and b connects them.
func okConnectedByLast() {
	a, c, b := make(chan int), make(chan int), make(chan int)
	go func() {
		if cond() {
			a <- 1
		} else {
			b <- 1
		}
	}()
	select {
	case <-a:
		return
	case <-b:
	}
	go func() {
		if maybe() {
			c <- 1
		} else {
			b <- 1
		}
	}()
	select {
	case <-b:
	case <-c:
	}
}

func badNotConnected() {
	first, second := make(chan int), make(chan int) // want "sending to second: function can return"
	other := make(chan int)
	go func() {
		first <- 1
		second <- 2
	}()
	go func() { other <- 1 }()
	<-first
	<-other
}

func okNotConnected() {
	first, second := make(chan int), make(chan int)
	other := make(chan int)
	go func() {
		first <- 1
		second <- 2
	}()
	go func() { other <- 1 }()
	<-first
	<-other
	<-second
}
