// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package loops has functions that receive in a loop, and goroutines that a loop
// starts for the same channel. The names of the functions have the same meaning
// as in package basic.
package loops

import (
	"context"
	"log"
	"os"
	"sync"
	"time"
)

type item struct{ skip, ok bool }

type group struct {
	n   int
	bad bool
}

func check(x int) error         { return nil }
func work() (int, error)        { return 0, nil }
func cond() bool                { return true }
func test(int) bool             { return true }
func use(...any)                {}
func add(n int) int             { return n }
func each(yield func(int) bool) {}

// The normal exit of a loop is the one that its condition takes. After it,
// everything has been received.

func okReceiveAll(list []int) {
	errc := make(chan error)
	for _, x := range list {
		go func() { errc <- check(x) }()
	}
	for range list {
		err := <-errc
		if err != nil {
			log.Print(err)
		}
	}
}

func badReturnFirstError(list []int) error {
	errc := make(chan error) // want "sending to errc: function can return"
	for _, x := range list {
		go func() { errc <- check(x) }()
	}
	for range list {
		err := <-errc
		if err != nil {
			return err
		}
	}
	return nil
}

func badBreakFirstError(list []int) {
	errc := make(chan error) // want "sending to errc: function can return"
	for _, x := range list {
		go func() { errc <- check(x) }()
	}
	for range list {
		if err := <-errc; err != nil {
			break
		}
	}
	use()
}

func okCondition(n int) {
	ch := make(chan int)
	for i := 0; i < n; i++ {
		go func() { ch <- i }()
	}
	for i := 0; i < n; i++ {
		use(<-ch)
	}
}

func badGotoOut(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	for i := 0; i < n; i++ {
		go func() { ch <- i }()
	}
	for i := 0; i < n; i++ {
		if <-ch < 0 {
			goto failed
		}
	}
	return
failed:
	use()
}

func okContinue(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	for range n {
		if <-ch < 0 {
			continue
		}
		use()
	}
}

func okExitTheProgram(list []int) {
	errc := make(chan error)
	for _, x := range list {
		go func() { errc <- check(x) }()
	}
	for range list {
		if err := <-errc; err != nil {
			os.Exit(1)
		}
	}
}

func badNothingReceived(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	for range n {
		go func() { ch <- 1 }()
	}
}

func badReturnBetween(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	for range n {
		go func() { ch <- 1 }()
	}
	if cond() {
		return
	}
	for range n {
		<-ch
	}
}

func okReturnBeforeStart(n int) {
	ch := make(chan int)
	if cond() {
		return
	}
	for range n {
		go func() { ch <- 1 }()
	}
	for range n {
		<-ch
	}
}

func badReturnWhileStarting(list []int) error {
	ch := make(chan int) // want "sending to ch: function can return"
	for _, x := range list {
		if err := check(x); err != nil {
			return err
		}
		go func() { ch <- x }()
	}
	for range list {
		<-ch
	}
	return nil
}

func okSkipWhileStarting(list []int) error {
	ch := make(chan int)
	n := 0
	for _, x := range list {
		if err := check(x); err != nil {
			continue
		}
		n++
		go func() { ch <- x }()
	}
	for range n {
		<-ch
	}
	return nil
}

func badTimeout(ctx context.Context, n int) error {
	ch := make(chan int) // want "sending to ch: function can return"
	for range n {
		go func() { ch <- 1 }()
	}
	for range n {
		select {
		case <-ch:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// The loop may end after a timeout without having received everything.
func missedTimeoutContinues(ctx context.Context, n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	for range n {
		select {
		case <-ch:
		case <-ctx.Done():
		}
	}
}

// A new channel in each iteration of an outer loop.

func okRounds(list []int) {
	for {
		ch := make(chan int)
		for _, x := range list {
			go func() { ch <- x }()
		}
		for range list {
			<-ch
		}
	}
}

func badRounds(list []int) {
	for {
		ch := make(chan int) // want "sending to ch: the channel can be replaced"
		for _, x := range list {
			go func() { ch <- x }()
		}
		for range list {
			if <-ch < 0 {
				break
			}
		}
	}
}

func badRoundsContinueOuter(list []int) {
rounds:
	for {
		ch := make(chan int) // want "sending to ch: the channel can be replaced"
		for _, x := range list {
			go func() { ch <- x }()
		}
		for range list {
			if <-ch < 0 {
				continue rounds
			}
		}
	}
}

// Another goroutine closes the channel after all sends.

func okCloser(list []int) {
	ch := make(chan int)
	var wg sync.WaitGroup
	for _, x := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ch <- x
		}()
	}
	go func() {
		wg.Wait()
		close(ch)
	}()
	for v := range ch {
		use(v)
	}
}

func badCloserReturn(list []int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	var wg sync.WaitGroup
	for _, x := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ch <- x
		}()
	}
	go func() {
		wg.Wait()
		close(ch)
	}()
	for v := range ch {
		if test(v) {
			return v
		}
	}
	return 0
}

func okCloserDrain(list []int) int {
	ch := make(chan int)
	var wg sync.WaitGroup
	for _, x := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ch <- x
		}()
	}
	go func() {
		wg.Wait()
		close(ch)
	}()
	found := 0
	for v := range ch {
		if test(v) {
			found = v
			break
		}
	}
	for range ch {
	}
	return found
}

func badCloserStartsFirst(list []int) {
	ch := make(chan int) // want "sending to ch: function can return"
	stop := make(chan bool)
	go func() {
		<-stop
		close(ch)
	}()
	for _, x := range list {
		go func() { ch <- x }()
	}
	if cond() {
		return
	}
	for range ch {
	}
}

func badCloserTimeout(ctx context.Context, n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ch <- 1
		}()
	}
	go func() {
		wg.Wait()
		close(ch)
	}()
	for range n {
		select {
		case <-ch:
		case <-ctx.Done():
			return
		}
	}
}

// The channel does not count as closed in the loop, so the default case can be
// chosen.
func badCloserDefault(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	for range n {
		go func() { ch <- 1 }()
	}
	go func() { close(ch) }()
	for range n {
		select {
		case <-ch:
		default:
			return
		}
	}
}

// Nothing closes the channel, so the loop has no normal exit.
func missedRangeWithoutClose(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	for v := range ch {
		if test(v) {
			break
		}
	}
}

func okRangeBeforeCloserStarts(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	for range ch {
	}
	go func() { close(ch) }()
}

// Several channels.

func okResultOrError(list []int) {
	res, errc := make(chan int), make(chan error)
	for range list {
		go func() {
			v, err := work()
			if err != nil {
				errc <- err
				return
			}
			res <- v
		}()
	}
	for range list {
		select {
		case v := <-res:
			use(v)
		case err := <-errc:
			log.Print(err)
		}
	}
}

func badResultOrError(list []int) error {
	res := make(chan int)    // want "sending to res: function can return"
	errc := make(chan error) // want "sending to errc: function can return"
	for range list {
		go func() {
			v, err := work()
			if err != nil {
				errc <- err
				return
			}
			res <- v
		}()
	}
	for range list {
		select {
		case v := <-res:
			use(v)
		case err := <-errc:
			return err
		}
	}
	return nil
}

// In each iteration, the goroutine sends on both channels. This is not analyzed.
func silentTwoSends(list []int) error {
	res, errc := make(chan int), make(chan error)
	for range list {
		go func() {
			v, err := work()
			res <- v
			errc <- err
		}()
	}
	for range list {
		use(<-res)
		if err := <-errc; err != nil {
			return err
		}
	}
	return nil
}

func silentCloseBySender(list []int) {
	ch := make(chan int)
	for range list {
		go func() {
			if cond() {
				close(ch)
				return
			}
			ch <- 1
		}()
	}
}

func silentOneChannelIsNew(list []int) {
	errc := make(chan error)
	for range list {
		res := make(chan int)
		go func() {
			v, err := work()
			if err != nil {
				errc <- err
				return
			}
			res <- v
		}()
	}
}

// One channel is received from in a loop, the other one after it.

func okLoopThenOther() {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		first <- 2
		second <- 3
	}()
	for range 2 {
		<-first
	}
	<-second
}

func badLoopThenNotOther() {
	first := make(chan int)
	second := make(chan int) // want "sending to second: function can return"
	go func() {
		first <- 1
		first <- 2
		second <- 3
	}()
	for range 2 {
		<-first
	}
}

// Receives of the inner loop count for the outer one too.
func okNested(n int) {
	first, second := make(chan int), make(chan int)
	go func() { first <- 1 }()
	go func() { second <- 1 }()
	for range n {
		for range n {
			<-first
		}
		<-second
	}
}

func badNested(n int) {
	first := make(chan int)
	second := make(chan int) // want "sending to second: function can return"
	go func() { first <- 1 }()
	go func() { second <- 1 }()
	for range n {
		for range n {
			if <-first == 0 {
				return
			}
		}
	}
	<-second
}

func okNestedReturn(n int) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	for range n {
		for range n {
			<-ch
		}
		if cond() {
			return
		}
	}
}

// The outer loop has no normal exit. It may know when everything is received.
func silentNestedEndless(n int) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	for {
		for range n {
			if <-ch == 0 {
				break
			}
		}
		if cond() {
			return
		}
	}
}

// Loops whose number of iterations the program checks in another way.

func okCounterInEndlessLoop(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	got := 0
	for {
		<-ch
		if got++; got == n {
			return
		}
	}
}

func missedEndlessLoop(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	for {
		if <-ch < 0 {
			return
		}
	}
}

func missedConstantCondition(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	for true {
		if <-ch < 0 {
			return
		}
	}
}

func missedGotoLoop(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
again:
	if <-ch > 0 {
		goto again
	}
}

// Conditions about a count may mean that everything is received. The branch that
// leads out is not followed.

func okCount(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	got := 0
	for cond() {
		<-ch
		got++
		if got == n {
			break
		}
	}
}

func badOtherCondition(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	for range n {
		go func() { ch <- 1 }()
	}
	got := 0
	for cond() {
		v := <-ch
		got++
		if v == 0 {
			break
		}
	}
	use(got)
}

func missedQuorum(n int) {
	ch := make(chan bool)
	for range n {
		go func() { ch <- true }()
	}
	votes := 0
	for range n {
		if <-ch {
			votes++
		}
		if votes > n/2 {
			return
		}
	}
}

func badCountDoesNotLeave(n int) {
	ch := make(chan bool) // want "sending to ch: function can return"
	for range n {
		go func() { ch <- true }()
	}
	votes := 0
	for range n {
		votes++
		if votes > 3 {
			log.Print(votes)
		}
		if !<-ch {
			return
		}
	}
}

func okCountDown(list []int) {
	ch := make(chan int)
	for range list {
		go func() { ch <- 1 }()
	}
	left := len(list)
	for cond() {
		<-ch
		if left--; left == 0 {
			return
		}
	}
}

func okCountContinue(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	got := 0
	for cond() {
		<-ch
		if got += 1; got < n {
			continue
		}
		return
	}
}

func okCountAssigned(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	got := 0
	for cond() {
		<-ch
		got = got + 1
		if got == n {
			return
		}
	}
}

func okCountAssignedConstant() {
	ch := make(chan int)
	for range 3 {
		go func() { ch <- 1 }()
	}
	got := 0
	for cond() {
		<-ch
		got = got + 1
		if got == 3 {
			return
		}
	}
}

func badValueAssigned() {
	ch := make(chan int) // want "sending to ch: function can return"
	for range 3 {
		go func() { ch <- 1 }()
	}
	got := 0
	for cond() {
		got = <-ch
		if got == 3 {
			return
		}
	}
}

func okCountField(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	var g group
	for cond() {
		<-ch
		g.n++
		if g.n == n {
			return
		}
	}
}

func badOtherField(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	for range n {
		go func() { ch <- 1 }()
	}
	var g group
	for cond() {
		g.bad = <-ch < 0
		g.n++
		if g.bad {
			return
		}
	}
}

func okLength(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	var all []int
	for cond() {
		all = append(all, <-ch)
		if len(all) == n {
			return
		}
	}
}

func okLastIndex(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	for i := range n {
		<-ch
		if i == n-1 {
			return
		}
	}
}

func okCountInCondition(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	got := 0
	for cond() {
		<-ch
		got++
		done := got == n
		if done {
			return
		}
	}
}

func okCountInSwitch(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	got := 0
	for cond() {
		<-ch
		got++
		switch got {
		case n:
			return
		}
	}
}

func badValueInSwitch(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	for range n {
		go func() { ch <- 1 }()
	}
	for cond() {
		switch <-ch {
		case 0:
			return
		}
	}
}

func okCountInCall(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	got := 0
	for cond() {
		<-ch
		got++
		if test(got) {
			return
		}
	}
}

// Nothing was started if the count is zero.
func okNothingStarted(list []item) {
	ch := make(chan int)
	n := 0
	for _, x := range list {
		if x.skip {
			continue
		}
		n++
		go func() { ch <- 1 }()
	}
	if n == 0 {
		return
	}
	for range n {
		<-ch
	}
}

func okNothingStartedLength(list []item) {
	ch := make(chan int)
	for range list {
		go func() { ch <- 1 }()
	}
	if len(list) == 0 {
		return
	}
	for range list {
		<-ch
	}
}

func okNothingStartedParameter(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	if n == 0 {
		return
	}
	for range n {
		<-ch
	}
}

func okReceiveOnlyIfStarted(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	if n > 0 {
		for range n {
			<-ch
		}
	}
}

func badErrorAfterStart(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	for range n {
		go func() { ch <- 1 }()
	}
	if err := check(n); err != nil {
		return
	}
	for range n {
		<-ch
	}
}

// If the goroutine is started only once, conditions outside the loop have their
// usual meaning.
func badLengthOneSender(list []int) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if len(list) == 0 {
		return
	}
	<-ch
}

// A goroutine is started in each iteration, and received from in the same one.

func okStartAndReceive(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
		<-ch
	}
}

func silentStartAndReceive(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
		if cond() {
			return
		}
		<-ch
	}
}

func okStartNextAfterReceive(list []int) {
	ch := make(chan int)
	next := func(x int) {}
	for i := 0; i < 3; i++ {
		go func() { ch <- i }()
	}
	for i := 3; i < len(list); i++ {
		<-ch
		go func() { ch <- i }()
	}
	for range 3 {
		<-ch
	}
	next(0)
}

// The first result is enough. The other goroutines leak, but a receive outside a
// loop is not understood if a goroutine is started repeatedly.
func missedFirstWins(n int) int {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	return <-ch
}

func missedFirstWinsInSelect(n int) int {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	for {
		select {
		case v := <-ch:
			return v
		case <-time.After(time.Second):
			use()
		}
	}
}

func badFirstSuccessWins(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	for range n {
		go func() { ch <- 1 }()
	}
	for range n {
		if v := <-ch; v > 0 {
			return v
		}
	}
	return 0
}

// Goroutines that are started once.

func badReturnInLoopOneSender() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		ch <- 1
		ch <- 2
	}()
	for range 2 {
		if <-ch < 0 {
			return
		}
	}
}

func okReturnInLoopAfterLast() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	for range 2 {
		if <-ch < 0 {
			return
		}
	}
}

func okCountOneSender() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	go func() { ch <- 2 }()
	got := 0
	for cond() {
		<-ch
		if got++; got == 2 {
			return
		}
	}
}

func badNotReceivedYet(other chan int) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	for cond() {
		select {
		case <-ch:
		case <-other:
			return
		}
	}
}

func okReceiveInCondition() {
	ch := make(chan int)
	go func() {
		ch <- 1
		ch <- 0
	}()
	for <-ch != 0 {
	}
}

// What one copy of a goroutine does says nothing about the others.

func okSameConditionInAll(n int, ok bool) {
	ch := make(chan int)
	for range n {
		go func() {
			if ok {
				ch <- 1
			}
		}()
	}
	if ok {
		for range n {
			<-ch
		}
	}
}

func badOtherConditionInAll(n int, ok, other bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	for range n {
		go func() {
			if ok {
				ch <- 1
			}
		}()
	}
	if other {
		for range n {
			<-ch
		}
	}
}

func okConditionStarts(n int, ok bool) {
	ch := make(chan int)
	if ok {
		for range n {
			go func() { ch <- 1 }()
		}
	}
	if !ok {
		return
	}
	for range n {
		<-ch
	}
}

func badConditionStarts(n int, ok bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if ok {
		for range n {
			go func() { ch <- 1 }()
		}
	}
	if ok {
		return
	}
	for range n {
		<-ch
	}
}

// Each copy tests its own element.
func badConditionOfElement(list []item) {
	res := make(chan int)  // want "sending to res: function can return"
	skip := make(chan int) // want "sending to skip: function can return"
	for _, x := range list {
		go func() {
			if x.ok {
				res <- 1
			} else {
				skip <- 1
			}
		}()
	}
	for range list {
		select {
		case <-res:
		case <-skip:
			return
		}
	}
}

func okConditionOfAll(list []item, ok bool) {
	res, skip := make(chan int), make(chan int)
	for range list {
		go func() {
			if ok {
				res <- 1
			} else {
				skip <- 1
			}
		}()
	}
	for range list {
		select {
		case <-res:
			if !ok {
				return
			}
		case <-skip:
			if ok {
				return
			}
		}
	}
}

// A receive after the loop, which can get a value only if the loop has not
// received everything. This is not analyzed.
func silentReceiveAfterRange(list []int) error {
	errc := make(chan error)
	for _, x := range list {
		go func() { errc <- check(x) }()
	}
	for range len(list) - 1 {
		if err := <-errc; err != nil {
			return err
		}
	}
	return <-errc
}

func silentReceiveAfterFor(list []int) error {
	errc := make(chan error)
	for _, x := range list {
		go func() { errc <- check(x) }()
	}
	for i := 1; i < len(list); i++ {
		if err := <-errc; err != nil {
			return err
		}
	}
	return <-errc
}

func silentReceiveAfterLoop(list []int) error {
	errc := make(chan error)
	for _, x := range list {
		go func() { errc <- check(x) }()
	}
	for range len(list) - 1 {
		if err := <-errc; err != nil {
			return err
		}
	}
	if cond() {
		return <-errc
	}
	return nil
}

// The inner loop never comes to a second iteration.
func badInnerLoopOnce(list []int) error {
	errc := make(chan error) // want "sending to errc: function can return"
	for _, x := range list {
		go func() { errc <- check(x) }()
	}
	for range list {
		for {
			if err := <-errc; err != nil {
				return err
			}
			break
		}
	}
	return nil
}

func silentTwoSendsReturnBetween(list []int) {
	res, errc := make(chan int), make(chan error)
	for range list {
		go func() {
			v, err := work()
			res <- v
			errc <- err
		}()
	}
	for range list {
		if v := <-res; test(v) {
			return
		}
		<-errc
	}
}

// The channel ch is new in each iteration, and is not received from in a loop.
// The others are not new. This is not analyzed.
func silentInnerChannel(n int) {
	a, b := make(chan int), make(chan int)
	go func() {
		if cond() {
			a <- 1
		} else {
			b <- 1
		}
	}()
	for range n {
		<-a
		ch := make(chan int)
		for range n {
			go func() {
				if cond() {
					b <- 1
				} else {
					ch <- 1
				}
			}()
		}
		if cond() {
			return
		}
		<-ch
	}
	for range n {
		<-b
	}
}

func badStartAgain(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	for range n {
		go func() { ch <- 1 }()
	}
	for range n {
		<-ch
	}
	for range n {
		go func() { ch <- 1 }()
	}
}

func okRepeatedStartsLater(n int) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	for cond() {
		if test(<-ch) {
			return
		}
	}
	for range n {
		go func() { ch <- 1 }()
	}
	for range n {
		<-ch
	}
}

func badRepeatedStartsFirst(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	for range n {
		go func() { ch <- 1 }()
	}
	for cond() {
		if test(<-ch) {
			return
		}
	}
	for range n {
		<-ch
	}
}

// After the loop, the first goroutine closes b, so the second one panics.
func okPanicAfterLoop() {
	a, b := make(chan int), make(chan int)
	go func() { b <- 1 }()
	go func() {
		a <- 1
		close(b)
	}()
	for cond() {
		<-a
	}
}

func badWaitsAfterLoop() {
	a := make(chan int)
	b := make(chan int) // want "sending to b: function can return"
	go func() {
		a <- 1
		b <- 1
	}()
	for cond() {
		<-a
	}
}

func okCapacity(n int) {
	ch := make(chan int)
	for range n {
		go func() { ch <- 1 }()
	}
	left := make([]int, n)
	for cond() {
		<-ch
		left = left[1:]
		if cap(left) == 0 {
			return
		}
	}
}

func okCountInRounds(rounds, n int) {
	for range rounds {
		ch := make(chan int)
		for range n {
			go func() { ch <- 1 }()
		}
		got := 0
		for cond() {
			<-ch
			got++
			if got == n {
				break
			}
		}
	}
}

// The values of another channel are not counts.
func badValueOfOther(other chan int, n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	for range n {
		go func() { ch <- 1 }()
	}
	for v := range other {
		if v == 0 {
			return
		}
	}
	for range n {
		<-ch
	}
}

func okCountAdd() {
	ch := make(chan int)
	for range 3 {
		go func() { ch <- 1 }()
	}
	got := 0
	for cond() {
		<-ch
		got += 1
		if got == 3 {
			return
		}
	}
}

func okNothingStartedHeader(n int) {
	ch := make(chan int)
	for i := 0; i < n; i++ {
		go func() { ch <- i }()
	}
	if n == 0 {
		return
	}
	for i := 0; i < n; i++ {
		<-ch
	}
}

func badOtherParameter(n, m int) {
	ch := make(chan int) // want "sending to ch: function can return"
	for i := 0; i < n; i++ {
		go func() { ch <- i }()
	}
	if m == 0 {
		return
	}
	for i := 0; i < n; i++ {
		<-ch
	}
}

func okLastIndexConstant() {
	ch := make(chan int)
	for range 3 {
		go func() { ch <- 1 }()
	}
	for i := range 3 {
		<-ch
		if i == 2 {
			return
		}
	}
}

// The condition about a count does not decide whether the owner receives again.
func badCountThenError(list []int) error {
	errc := make(chan error) // want "sending to errc: function can return"
	for _, x := range list {
		go func() { errc <- check(x) }()
	}
	for i := range list {
		err := <-errc
		if i == 0 {
			use(i)
		} else if err != nil {
			return err
		}
	}
	return nil
}

// An error is not a count, even if it is computed from one.
func badErrorFromCount(list []int) error {
	ch := make(chan int) // want "sending to ch: function can return"
	for range list {
		go func() { ch <- 1 }()
	}
	for i := range list {
		<-ch
		err := check(i)
		if err != nil {
			return err
		}
	}
	return nil
}

// Nothing is sent before the endless loop, so it does not matter that such a loop
// is not understood.
func badAfterEndlessLoop() {
	ch := make(chan int) // want "sending to ch: function can return"
	if cond() {
		for {
			<-ch
		}
	}
	go func() { ch <- 1 }()
}

func silentEndlessLastValue() {
	ch := make(chan bool)
	go func() {
		ch <- false
		ch <- true
	}()
	for {
		if last := <-ch; last {
			return
		}
	}
}

// In some iterations, the goroutine sends nothing.
func badElementSkipped(list []item) {
	ch := make(chan int) // want "sending to ch: function can return"
	skipped := false
	for _, x := range list {
		if !x.ok {
			skipped = true
		}
		go func() {
			if x.ok {
				ch <- 1
			}
		}()
	}
	if skipped {
		return
	}
	for range list {
		<-ch
	}
}

// The first element for which something is sent comes after one that is skipped.
func badFirstElementSkipped(list []item) {
	ch := make(chan int) // want "sending to ch: function can return"
	skipped := false
	for _, x := range list {
		if x.ok {
			if !skipped {
				return
			}
		} else {
			skipped = true
		}
		go func() {
			if x.ok {
				ch <- 1
			}
		}()
	}
}

func badElementSkippedAfterStart(list []item) {
	ch := make(chan int) // want "sending to ch: function can return"
	skipped := false
	for _, x := range list {
		go func() {
			if x.ok {
				ch <- 1
			}
		}()
		if !x.ok {
			skipped = true
		}
	}
	if skipped {
		return
	}
	for range list {
		<-ch
	}
}

func badAfterCloser(list []int) {
	res := make(chan int)
	errc := make(chan error) // want "sending to errc: function can return"
	var wg sync.WaitGroup
	for range list {
		wg.Add(1)
		go func() {
			v, err := work()
			if err != nil {
				wg.Done()
				errc <- err
				return
			}
			res <- v
			wg.Done()
		}()
	}
	go func() {
		wg.Wait()
		close(res)
	}()
	for v := range res {
		use(v)
	}
}

// A field that all copies test. It is taken to have the same value wherever the
// owner and the senders test it.
func okSharedField(list []int, p *item) {
	res, skip := make(chan int), make(chan int)
	for range list {
		go func() {
			if p.ok {
				res <- 1
			} else {
				skip <- 1
			}
		}()
	}
	for range list {
		select {
		case <-res:
			if !p.ok {
				return
			}
		case <-skip:
			if p.ok {
				return
			}
		}
	}
}

func okSharedFieldBefore(list []int, p *item) {
	if !p.ok {
		return
	}
	res, skip := make(chan int), make(chan int)
	for range list {
		go func() {
			if p.ok {
				res <- 1
			} else {
				skip <- 1
			}
		}()
	}
	for range list {
		select {
		case <-res:
		case <-skip:
			return
		}
	}
}

// If p.ok is true, nothing is sent on skip. But the copies are not taken to find
// the same value, so skip is reported, too.
func badSharedField(list []int, p *item) {
	res := make(chan int)  // want "sending to res: function can return"
	skip := make(chan int) // want "sending to skip: function can return"
	for range list {
		go func() {
			if p.ok {
				res <- 1
			} else {
				skip <- 1
			}
		}()
	}
	for range list {
		select {
		case <-res:
			if p.ok {
				return
			}
		case <-skip:
		}
	}
}

// Each copy tests its own element, and another call can have another result.
func badFieldOfElement(list []*item) {
	res := make(chan int)  // want "sending to res: function can return"
	skip := make(chan int) // want "sending to skip: function can return"
	for _, x := range list {
		go func() {
			if x.ok {
				res <- 1
			} else {
				skip <- 1
			}
		}()
	}
	for range list {
		select {
		case <-res:
		case <-skip:
			return
		}
	}
}

func badNumberOfElement(list []int) {
	res := make(chan int)  // want "sending to res: function can return"
	skip := make(chan int) // want "sending to skip: function can return"
	for _, x := range list {
		go func() {
			if x > 0 {
				res <- x
			} else {
				skip <- x
			}
		}()
	}
	for range list {
		select {
		case <-res:
			select {
			case <-res:
			case <-skip:
				return
			}
		case <-skip:
		}
	}
}

func badCallInEach(list []int) {
	res := make(chan int)  // want "sending to res: function can return"
	skip := make(chan int) // want "sending to skip: function can return"
	for range list {
		go func() {
			if cond() {
				res <- 1
			} else {
				skip <- 1
			}
		}()
	}
	for range list {
		select {
		case <-res:
		case <-skip:
			return
		}
	}
}

func okTwoConditionsForAll(list []int, ok, other bool) {
	a, b := make(chan int), make(chan int)
	for range list {
		go func() {
			if other {
				if ok {
					a <- 1
				} else {
					b <- 1
				}
			}
		}()
	}
	for range list {
		select {
		case <-a:
			select {
			case <-a:
			case <-b:
				return
			}
		case <-b:
			select {
			case <-b:
			case <-a:
				return
			}
		}
	}
}

// A value from a says that ok is true, but one from b says nothing.
func okLearnedFromCopy(list []int, ok bool) {
	a, b := make(chan int), make(chan int)
	for range list {
		go func() {
			if cond() {
				b <- 1
			} else if ok {
				a <- 1
			}
		}()
	}
	for range list {
		select {
		case <-a:
			if !ok {
				return
			}
		case <-b:
		}
	}
}

func badLearnedFromCopy(list []int, ok bool) {
	a := make(chan int) // want "sending to a: function can return"
	b := make(chan int) // want "sending to b: function can return"
	for range list {
		go func() {
			if cond() {
				b <- 1
			} else if ok {
				a <- 1
			}
		}()
	}
	for range list {
		select {
		case <-a:
			if ok {
				return
			}
		case <-b:
		}
	}
}

// Every value from res says that p.ok is true.
func okSharedFieldInRange(list []int, p *item) {
	res, skip := make(chan int), make(chan int)
	var wg sync.WaitGroup
	for range list {
		wg.Add(1)
		go func() {
			if p.ok {
				res <- 1
				wg.Done()
			} else {
				wg.Done()
				skip <- 1
			}
		}()
	}
	go func() {
		wg.Wait()
		close(res)
	}()
	for range res {
		if !p.ok {
			return
		}
	}
	for cond() {
		<-skip
	}
}

// Some copies send nil and others an error, so an error does not mean that all
// sent one.
func badNilOrError(list []int) error {
	errc := make(chan error) // want "sending to errc: function can return"
	for range list {
		go func() {
			if _, err := work(); err != nil {
				errc <- err
				return
			}
			errc <- nil
		}()
	}
	for range list {
		if err := <-errc; err != nil {
			return err
		}
	}
	return nil
}

// The value of err is not tested before it is sent to errs, so it can be nil.
func badMaybeNil(list []int) {
	errs := make(chan error)   // want "sending to errs: function can return"
	failed := make(chan error) // want "sending to failed: function can return"
	for range list {
		go func() {
			_, err := work()
			if cond() {
				errs <- err
				return
			}
			if err != nil {
				failed <- err
			}
		}()
	}
	for range list {
		select {
		case <-failed:
		case err := <-errs:
			if err == nil {
				return
			}
		}
	}
}

func okNeverNil(list []int) {
	res, errs := make(chan int), make(chan error)
	for range list {
		go func() {
			v, err := work()
			if err != nil {
				errs <- err
				return
			}
			res <- v
		}()
	}
	for range list {
		select {
		case <-res:
		case err := <-errs:
			if err == nil {
				return
			}
		}
	}
}

// All copies find the same value of ok, so one of the channels is never used.
func okOneConditionForAll(list []int, ok bool) {
	a, b := make(chan int), make(chan int)
	for range list {
		go func() {
			if ok {
				a <- 1
			} else {
				b <- 1
			}
		}()
	}
	for range list {
		select {
		case <-a:
			select {
			case <-a:
			case <-b:
				return
			}
		case <-b:
			select {
			case <-b:
			case <-a:
				return
			}
		}
	}
}

func okOnlyNil(list []int) error {
	errc := make(chan error)
	for range list {
		go func() { errc <- nil }()
	}
	for range list {
		if err := <-errc; err != nil {
			return err
		}
	}
	return nil
}

// Functions that are correct for a reason that the analyzer does not see. All of
// them are reported.

func complete(results []int) bool { return true }

// This is correct if complete returns true only after the last value.
func badThoughComplete(n int) []int {
	ch := make(chan int) // want "sending to ch: function can return"
	for range n {
		go func() { ch <- 1 }()
	}
	var results []int
	for range n {
		results = append(results, <-ch)
		if complete(results) {
			return results
		}
	}
	return nil
}

// This is correct: done is closed only when nothing sends any more.
func badThoughAllDone(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	done := make(chan bool)
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ch <- 1
		}()
	}
	go func() {
		wg.Wait()
		close(done)
	}()
	for cond() {
		select {
		case <-ch:
		case <-done:
			return
		}
	}
	for range n {
		<-ch
	}
}

// This is correct: true is the last value.
func badThoughLastValue() {
	ch := make(chan bool) // want "sending to ch: function can return"
	go func() {
		ch <- false
		ch <- true
	}()
	for range 2 {
		if last := <-ch; last {
			return
		}
	}
}

// This is correct: the first loop has an iteration, so ready is true.
func badThoughLoopAlwaysRuns() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	ready := false
	for range 2 {
		ready = true
	}
	if !ready {
		return
	}
	<-ch
}

// This is correct: all goroutines find the same value of p.ok.
func badThoughSameField(list []int, p *item) {
	a := make(chan int) // want "sending to a: function can return"
	b := make(chan int) // want "sending to b: function can return"
	for range list {
		go func() {
			if p.ok {
				a <- 1
			} else {
				b <- 1
			}
		}()
	}
	for range list {
		select {
		case <-a:
			select {
			case <-a:
			case <-b:
				return
			}
		case <-b:
			select {
			case <-b:
			case <-a:
				return
			}
		}
	}
}

// This is correct: if p.ok is true, the first iteration returns.
func badThoughFieldInLoop(n int, p *item) {
	ch := make(chan int) // want "sending to ch: function can return"
	for range n {
		if p.ok {
			return
		}
		go func() { ch <- 1 }()
	}
	for range n {
		<-ch
	}
}

// This has a data race. If both goroutines see the last value of ok, one of the
// channels is never used, and the function is correct.
func badThoughAssignedInLoop() {
	a := make(chan int) // want "sending to a: function can return"
	b := make(chan int) // want "sending to b: function can return"
	var ok bool
	for range 2 {
		ok = cond()
		go func() {
			if ok {
				a <- 1
			} else {
				b <- 1
			}
		}()
	}
	for range 2 {
		select {
		case <-a:
			select {
			case <-a:
			case <-b:
				return
			}
		case <-b:
			select {
			case <-b:
			case <-a:
				return
			}
		}
	}
}
