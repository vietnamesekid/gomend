// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package basic has goroutines that send one value on one channel. In a
// function whose name starts with bad, the goroutine may block forever, and the
// channel is reported. In a function whose name starts with ok, it cannot. In a
// function whose name starts with missed or silent, the analyzer reports nothing
// although it may, or does not try to find out. Next to each function is one
// that differs in one detail and has the other result.
package basic

import (
	"context"
	"errors"
	"log"
	"os"
	"runtime"
	"time"
)

type box struct{ ch chan int }

var errFailed = errors.New("failed")

func work() (int, error) { return 0, nil }
func cond() bool         { return true }
func maybe() bool        { return true }
func use(...any)         {}
func value(v int) int    { return v }

// Returns.

func badReturnOnError() (int, error) {
	ch := make(chan int) // want "^chanleak: goroutine may block forever sending to ch: function can return at line [0-9]+ before the value is received$"
	go func() { ch <- 1 }()
	if _, err := work(); err != nil {
		return 0, err
	}
	return <-ch, nil
}

func okReceiveOnError() (int, error) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if _, err := work(); err != nil {
		<-ch
		return 0, err
	}
	return <-ch, nil
}

func okReturnBeforeStart() (int, error) {
	ch := make(chan int)
	if _, err := work(); err != nil {
		return 0, err
	}
	go func() { ch <- 1 }()
	return <-ch, nil
}

func badNoReceive() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
}

func okReceive() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	<-ch
}

func okReceiveOnEveryPath() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if cond() {
		return <-ch
	}
	v := <-ch
	return v + 1
}

func badReceiveOnOnePath() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if cond() {
		<-ch
	}
}

func badStartInBranch() int {
	ch := make(chan int) // want "sending to ch: function can return"
	if cond() {
		go func() { ch <- 1 }()
	}
	return 0
}

func okStartAndReceiveInBranch() int {
	ch := make(chan int)
	if cond() {
		go func() { ch <- 1 }()
		return <-ch
	}
	return 0
}

// If the goroutine was not started, the receive blocks, and the function does
// not return.
func okStartInBranchReceiveAfter() int {
	ch := make(chan int)
	if cond() {
		go func() { ch <- 1 }()
	}
	return <-ch
}

func badSendOnOnePath() int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		v, err := work()
		if err != nil {
			return
		}
		ch <- v
	}()
	return 0
}

func okNoSend() int {
	ch := make(chan int)
	go func() {
		v, err := work()
		if err != nil {
			return
		}
		use(len(ch), v)
	}()
	return 0
}

func badDeclaration() {
	var ch = make(chan int, 0) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
}

func okBuffered() {
	var ch = make(chan int, 1)
	go func() { ch <- 1 }()
}

func badOwnerIsLiteral() {
	func() {
		ch := make(chan int) // want "sending to ch: function can return"
		go func() { ch <- 1 }()
		if cond() {
			return
		}
		<-ch
	}()
}

// The return statement belongs to another function than the channel.
func okReturnInLiteral() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	func() {
		if cond() {
			return
		}
	}()
	<-ch
}

var badOwnerInVariable = func() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
}

var okOwnerInVariable = func() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	<-ch
}

func badTwoOwners() {
	outer := make(chan int) // want "sending to outer: function can return"
	go func() { outer <- 1 }()
	func() {
		inner := make(chan int) // want "sending to inner: function can return"
		go func() { inner <- 1 }()
	}()
}

func badOneOfTwoOwners() {
	outer := make(chan int)
	go func() { outer <- 1 }()
	func() {
		inner := make(chan int) // want "sending to inner: function can return"
		go func() { inner <- 1 }()
	}()
	<-outer
}

func badOneOfTwoChannels() {
	first := make(chan int)
	second := make(chan int) // want "sending to second: function can return"
	go func() { first <- 1 }()
	go func() { second <- 1 }()
	<-first
}

func okTwoChannels() {
	first := make(chan int)
	second := make(chan int)
	go func() { first <- 1 }()
	go func() { second <- 1 }()
	<-first
	<-second
}

// Receives in expressions. They happen before the statement that contains them
// takes effect.

func okReceiveInReturn() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	return <-ch
}

func badReceiveFromOtherInReturn(other chan int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	return <-other
}

func okReceiveInExpression() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	return value(-(<-(ch))) + 1
}

func okReceiveInAssignment() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	v, ok := <-ch
	use(v, ok)
}

func okReceiveInIndexOfAssignment(list []int) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	list[<-ch] = 1
}

func okReceiveInDeclaration() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	var v = <-ch
	use(v)
}

func okReceiveInSend(other chan int) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	other <- <-ch
}

func okReceiveInCondition() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if <-ch == 1 {
		return 1
	}
	return 0
}

func badReceiveAfterCondition() int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if cond() {
		return 1
	}
	return <-ch
}

func okReceiveInInit() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if v := <-ch; v == 1 {
		return 1
	}
	return 0
}

// The right operand may not be evaluated. The analyzer assumes that it is.
func missedReceiveInRightOperand() bool {
	ch := make(chan int)
	go func() { ch <- 1 }()
	return cond() && <-ch == 1
}

func okReceiveInLeftOperand() bool {
	ch := make(chan int)
	go func() { ch <- 1 }()
	return <-ch == 1 && cond()
}

func okReceiveInGoArgument() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	go use(<-ch)
}

func okReceiveInArgumentOfLiteral() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	go func(v int) { use(v) }(<-ch)
}

// The argument is evaluated before the goroutine starts, so the function never
// gets past the go statement.
func okReceiveInArgumentOfSender() {
	ch := make(chan int)
	go func(v int) { ch <- v }(<-ch)
}

func badValueInArgumentOfSender() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func(v int) { ch <- v }(1)
}

func okReceiveInDeferArgument() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	defer use(<-ch)
}

func badReceiveFromOtherInDeferArgument(other chan int) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	defer use(<-other)
}

func badReceiveAfterDefer() int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	defer use()
	if cond() {
		return 0
	}
	return <-ch
}

// The second receive blocks forever, so the function does not return.
func okReceiveTwice() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	use(<-ch, <-ch)
}

// The function never gets past the first statement that receives.
func okReceiveBeforeStart() {
	ch := make(chan int)
	<-ch
	go func() { ch <- 1 }()
}

// Select statements.

func badTimeout() int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	select {
	case v := <-ch:
		return v
	case <-time.After(time.Second):
		return 0
	}
}

func badCancel(ctx context.Context) (int, error) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	select {
	case v := <-ch:
		return v, nil
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

func okReceiveAfterCancel(ctx context.Context) (int, error) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	select {
	case v := <-ch:
		return v, nil
	case <-ctx.Done():
		<-ch
		return 0, ctx.Err()
	}
}

func okReceiveInEveryCase() (v int) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	select {
	case v = <-ch:
	case v = (<-ch):
	case v, _ = <-(ch):
	case (<-ch):
	}
	return v
}

func okSelectWithOneCase() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	select {
	case <-ch:
	}
}

func badSelectWithDefault() int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	select {
	case v := <-ch:
		return v
	default:
		return 0
	}
}

func okReceiveInDefault() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	select {
	case v := <-ch:
		return v
	default:
		return <-ch
	}
}

func badSelectWithoutReceive(done chan bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	select {
	case <-done:
	case <-time.After(time.Second):
	}
}

func badNestedSelect(done chan bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	select {
	case <-ch:
	case <-done:
		select {
		case <-ch:
		case <-time.After(time.Second):
		}
	}
}

func okNestedSelect(done chan bool) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	select {
	case <-ch:
	case <-done:
		select {
		case <-ch:
		case <-time.After(time.Second):
			<-ch
		}
	}
}

// The operands of all cases are evaluated before a case is chosen.
func okReceiveInOperandOfCase(other []chan int, done chan bool) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	select {
	case <-other[<-ch]:
	case <-done:
	}
}

func badReceiveInBodyOfCase(other []chan int, done chan bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	select {
	case <-other[0]:
		<-ch
	case <-done:
	}
}

func okReceiveInSentValue(other chan int, done chan bool) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	select {
	case other <- <-ch:
	case <-done:
	}
}

// The left side is evaluated only if the case is chosen.
func badReceiveInLeftSideOfCase(list []int, other chan int, done chan bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	select {
	case list[<-ch] = <-other:
	case <-done:
	}
}

func okReceiveInEveryLeftSide(list []int, other chan int) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	select {
	case list[<-ch] = <-other:
	case list[<-ch], _ = <-other:
	}
}

// Nothing sends yet, so the first case is never chosen.
func okStartInCaseThatReceives(done chan bool) {
	ch := make(chan int)
	select {
	case <-ch:
		go func() { ch <- 1 }()
	case <-done:
	}
}

func okStartAfterCaseThatReceives(done chan bool) {
	ch := make(chan int)
	select {
	case <-ch:
	case <-done:
		return
	}
	go func() { ch <- 1 }()
}

func badStartInOtherCase(done chan bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	select {
	case <-ch:
	case <-done:
		go func() { ch <- 1 }()
	}
}

// Paths that do not return.

func okPanic() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if cond() {
		panic("failed")
	}
	return <-ch
}

func okExit() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if cond() {
		os.Exit(1)
	}
	return <-ch
}

func okFatal() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if cond() {
		log.Fatal("failed")
	}
	return <-ch
}

func badPrint() int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if cond() {
		log.Print("failed")
		return 0
	}
	return <-ch
}

// The program goes on, but the graph does not tell this call from os.Exit.
func missedGoexit() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if cond() {
		runtime.Goexit()
	}
	return <-ch
}

func okBlockedForever() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	select {}
}

func okEndlessLoop() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	for {
		use()
	}
}

// The analyzer does not know how often a loop receives. It assumes that the loop
// receives everything.
func missedReceiveInLoop() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	for cond() {
		<-ch
	}
}

func badReceiveFromOtherInLoop(other chan int) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	for cond() {
		<-other
	}
}

func okReceiveInLoopUntilDone() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	for done := false; !done; {
		select {
		case <-ch:
			done = true
		case <-time.After(time.Second):
			use()
		}
	}
}

func badLoopWithBreak() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	for {
		if cond() {
			break
		}
	}
}

func okLoopUntilReceive() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	for {
		select {
		case v := <-ch:
			return v
		default:
			time.Sleep(time.Second)
		}
	}
}

func badLoopUntilReceiveOrTimeout(timeout <-chan time.Time) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	for {
		select {
		case v := <-ch:
			return v
		case <-timeout:
			return 0
		default:
			time.Sleep(time.Second)
		}
	}
}

func okGoto() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if cond() {
		goto receive
	}
	use()
receive:
	return <-ch
}

func badGotoPastReceive() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if cond() {
		goto end
	}
	<-ch
end:
	use()
}

func okGotoForever() {
	ch := make(chan int)
	go func() { ch <- 1 }()
again:
	use()
	goto again
}

// Conditions with a constant value.

const enabled, disabled = true, false

func okForTrue() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	for true {
		use()
	}
}

func badForCondition() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	for cond() {
		use()
	}
}

func badForFalse() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	for false {
		<-ch
	}
}

func okIfFalse() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if false {
		return 0
	}
	return <-ch
}

func badIfTrue() int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if true {
		return 0
	}
	return <-ch
}

func okIfConstant() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if disabled || !(enabled) {
		return 0
	} else if enabled {
		<-ch
	}
	return 1
}

func badIfVariable() int {
	disabled := cond()
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if disabled {
		return 0
	}
	return <-ch
}

// Conditions of which only a part is constant. For each, one function returns
// without receiving if the condition is true, and one if it is false.

func okReturnIfFalseAnd(n int) int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if disabled && n > 3 {
		return 0
	}
	return <-ch
}

func badReceiveIfFalseAnd(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if disabled && n > 3 {
		return <-ch
	}
	return 0
}

func okReturnIfAndFalse(n int) int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if n > 3 && disabled {
		return 0
	}
	return <-ch
}

func badReceiveIfAndFalse(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if n > 3 && disabled {
		return <-ch
	}
	return 0
}

func badReturnIfTrueAnd(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if enabled && n > 3 {
		return 0
	}
	return <-ch
}

func badReceiveIfTrueAnd(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if enabled && n > 3 {
		return <-ch
	}
	return 0
}

func badReturnIfAndTrue(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if n > 3 && enabled {
		return 0
	}
	return <-ch
}

func badReceiveIfAndTrue(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if n > 3 && enabled {
		return <-ch
	}
	return 0
}

func badReturnIfTrueOr(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if enabled || n > 3 {
		return 0
	}
	return <-ch
}

func okReceiveIfTrueOr(n int) int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if enabled || n > 3 {
		return <-ch
	}
	return 0
}

func badReturnIfOrTrue(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if n > 3 || enabled {
		return 0
	}
	return <-ch
}

func okReceiveIfOrTrue(n int) int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if n > 3 || enabled {
		return <-ch
	}
	return 0
}

func badReturnIfFalseOr(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if disabled || n > 3 {
		return 0
	}
	return <-ch
}

func badReceiveIfFalseOr(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if disabled || n > 3 {
		return <-ch
	}
	return 0
}

func badReturnIfOrFalse(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if n > 3 || disabled {
		return 0
	}
	return <-ch
}

func badReceiveIfOrFalse(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if n > 3 || disabled {
		return <-ch
	}
	return 0
}

func badReturnIfNotFalseAnd(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if !(disabled && n > 3) {
		return 0
	}
	return <-ch
}

func okReceiveIfNotFalseAnd(n int) int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if !(disabled && n > 3) {
		return <-ch
	}
	return 0
}

func okReturnIfNotTrueOr(n int) int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if !(enabled || n > 3) {
		return 0
	}
	return <-ch
}

func badReceiveIfNotTrueOr(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if !(enabled || n > 3) {
		return <-ch
	}
	return 0
}

func badReturnIfNotTrueAnd(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if !(enabled && n > 3) {
		return 0
	}
	return <-ch
}

func badReceiveIfNotTrueAnd(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if !(enabled && n > 3) {
		return <-ch
	}
	return 0
}

func okReturnIfNestedFalse(n int) int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if n > 1 && (n > 2 && (disabled && n > 3)) {
		return 0
	}
	return <-ch
}

func badReceiveIfNestedFalse(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if n > 1 && (n > 2 && (disabled && n > 3)) {
		return <-ch
	}
	return 0
}

func badReturnIfNestedTrue(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if n > 1 || !(n > 2 && (n > 3 && disabled)) {
		return 0
	}
	return <-ch
}

func okReceiveIfNestedTrue(n int) int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if n > 1 || !(n > 2 && (n > 3 && disabled)) {
		return <-ch
	}
	return 0
}

func badReturnIfNestedUnknown(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if n > 1 || (n > 2 && (disabled && n > 3)) {
		return 0
	}
	return <-ch
}

func badReceiveIfNestedUnknown(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if n > 1 || (n > 2 && (disabled && n > 3)) {
		return <-ch
	}
	return 0
}

func okReturnIfComparison(n int) int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if (disabled && n > 3) == true {
		return 0
	}
	return <-ch
}

func badReturnIfComparison(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if (enabled && n > 3) == true {
		return 0
	}
	return <-ch
}

func okForTrueOr(n int) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	for enabled || n > 3 {
		use()
	}
}

func badForTrueAnd(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	for enabled && n > 3 {
		use()
	}
}

// The receive never happens, because the left operand decides the result.
func badReceiveInOperandThatNeverRuns() int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if disabled && <-ch == 1 {
		return 1
	}
	return 0
}

func badReceiveInOperandAfterTrue() int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if enabled || <-ch == 1 {
		return 1
	}
	return 0
}

func okReceiveInOperandThatAlwaysRuns() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if enabled && <-ch == 1 {
		return 1
	}
	return 0
}

func okReceiveBeforeOperandThatNeverRuns() int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if <-ch == 1 && disabled && cond() {
		return 1
	}
	return 0
}

func badOperandThatNeverRuns(n int) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if disabled && n == 1 {
		return 1
	}
	return 0
}

// The condition of the case is that cond() is true, not that true is.
func badSwitchWithConstantCase() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	switch cond() {
	case true:
		<-ch
	}
}

func badSwitchWithConstantCaseThatReturns() int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	switch cond() {
	case false:
		return 0
	}
	return <-ch
}

func badSwitchWithoutTag() int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	switch {
	case enabled:
		return 0
	}
	return <-ch
}

func okSwitchWithDefault() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	switch cond() {
	case true:
		<-ch
	default:
		<-ch
	}
}

func okTypeSwitch() int {
	ch := make(chan any)
	go func() { ch <- 1 }()
	switch v := (<-ch).(type) {
	case int:
		return v
	}
	return 0
}

func badTypeSwitch(x any) int {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	switch x.(type) {
	case int:
		return 0
	}
	return <-ch
}

// A new channel in each iteration.

func okLoopReceive() {
	for range 3 {
		ch := make(chan int)
		go func() { ch <- 1 }()
		<-ch
	}
}

func badLoopNoReceive() {
	for range 3 {
		ch := make(chan int) // want "sending to ch: function can return"
		go func() { ch <- 1 }()
	}
}

func badLoopTimeout() {
	for range 3 {
		ch := make(chan int) // want "sending to ch: function can return"
		go func() { ch <- 1 }()
		select {
		case <-ch:
		case <-time.After(time.Second):
		}
	}
}

func badLoopContinue() {
	for range 3 {
		ch := make(chan int) // want "sending to ch: function can return"
		go func() { ch <- 1 }()
		if cond() {
			continue
		}
		<-ch
	}
}

func okLoopContinueAfterReceive() {
	for range 3 {
		ch := make(chan int)
		go func() { ch <- 1 }()
		<-ch
		if cond() {
			continue
		}
		use()
	}
}

func badLoopBreak() {
	for {
		ch := make(chan int) // want "sending to ch: function can return"
		go func() { ch <- 1 }()
		if cond() {
			break
		}
		<-ch
	}
}

func okLoopBreakBeforeStart() {
	for {
		ch := make(chan int)
		if cond() {
			break
		}
		go func() { ch <- 1 }()
		<-ch
	}
}

func badEndlessLoopTimeout() {
	for {
		ch := make(chan int) // want "^chanleak: goroutine may block forever sending to ch: the channel can be replaced by a new one before the value is received$"
		go func() { ch <- 1 }()
		select {
		case <-ch:
		case <-time.After(time.Second):
		}
	}
}

func okEndlessLoopReceive() {
	for {
		ch := make(chan int)
		go func() { ch <- 1 }()
		<-ch
	}
}

func badEndlessLoopContinue() {
	for {
		ch := make(chan int) // want "sending to ch: the channel can be replaced"
		go func() { ch <- 1 }()
		if cond() {
			continue
		}
		<-ch
	}
}

// Both are possible. The return is easier to understand.
func badEndlessLoopReturn() {
	for {
		ch := make(chan int) // want "sending to ch: function can return"
		go func() { ch <- 1 }()
		if cond() {
			continue
		}
		if maybe() {
			return
		}
		<-ch
	}
}

func badReplacedByGoto() {
again:
	ch := make(chan int) // want "sending to ch: the channel can be replaced"
	go func() { ch <- 1 }()
	use()
	goto again
}

// The old channel has nothing to send when the return is reached.
func badReplacedBeforeReturn() {
	for {
		ch := make(chan int) // want "sending to ch: the channel can be replaced"
		if cond() {
			return
		}
		go func() { ch <- 1 }()
	}
}

// The loop body runs at most once.
func okStartInLoopThatEnds() {
	ch := make(chan int)
	for {
		go func() { ch <- 1 }()
		<-ch
		return
	}
}

func badStartInLoopThatEnds() {
	ch := make(chan int) // want "sending to ch: function can return"
	for {
		go func() { ch <- 1 }()
		return
	}
}

// Range loops over the channel, and a sender that closes it.

func okRange() {
	ch := make(chan int)
	go func() {
		ch <- 1
		close(ch)
	}()
	for v := range ch {
		use(v)
	}
}

func badRangeInBranch() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		ch <- 1
		close(ch)
	}()
	if cond() {
		for v := range ch {
			use(v)
		}
	}
}

func badRangeOverOther(other chan int) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		ch <- 1
		close(ch)
	}()
	for v := range other {
		use(v)
	}
}

// The loop body runs only after a receive.
func okRangeWithReturn() {
	ch := make(chan int)
	go func() {
		defer close(ch)
		ch <- 1
	}()
	for range ch {
		return
	}
}

// Without a close, the loop never ends, and its body runs once.
func okRangeWithoutClose() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	for range ch {
	}
}

func okRangeWithoutCloseBreak() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	for range ch {
		if cond() {
			break
		}
	}
}

// Nothing sends yet, so the loop neither ends nor runs its body.
func okRangeBeforeStart() {
	ch := make(chan int)
	for range ch {
		break
	}
	go func() { ch <- 1 }()
}

func badRangeOverOtherBeforeStart(other chan int) {
	ch := make(chan int) // want "sending to ch: function can return"
	for range other {
		break
	}
	go func() { ch <- 1 }()
}

// The sender closes the channel, but it has not started when the function
// receives. The function blocks there and never starts it.
func okReceiveBeforeStartWithClose() {
	ch := make(chan int)
	<-ch
	go func() {
		defer close(ch)
		ch <- 1
	}()
}

func badReceiveFromOtherBeforeStartWithClose(other chan int) {
	ch := make(chan int) // want "sending to ch: function can return"
	<-other
	go func() {
		defer close(ch)
		ch <- 1
	}()
}

func okRangeBeforeStartWithClose() {
	ch := make(chan int)
	for range ch {
	}
	go func() {
		defer close(ch)
		ch <- 1
	}()
}

func badRangeOverOtherBeforeStartWithClose(other chan int) {
	ch := make(chan int) // want "sending to ch: function can return"
	for range other {
	}
	go func() {
		defer close(ch)
		ch <- 1
	}()
}

func okCaseBeforeStartWithClose(done chan bool) {
	ch := make(chan int)
	select {
	case <-ch:
	case <-done:
		return
	}
	go func() {
		defer close(ch)
		ch <- 1
	}()
}

// Without the start, the first receive blocks. With it, none does.
func okStartWithCloseInBranch() {
	ch := make(chan int)
	if cond() {
		go func() {
			defer close(ch)
			ch <- 1
		}()
	}
	<-ch
	<-ch
}

func badStartWithCloseInBranch() {
	ch := make(chan int) // want "sending to ch: function can return"
	if cond() {
		go func() {
			defer close(ch)
			ch <- 1
		}()
	}
	if maybe() {
		<-ch
	}
}

// The sender of one iteration does not close the channel of the next.
func okLoopReceiveBeforeStartWithClose() {
	for range 3 {
		ch := make(chan int)
		<-ch
		go func() {
			defer close(ch)
			ch <- 1
		}()
	}
}

func badLoopReceiveFromOtherBeforeStartWithClose(other chan int) {
	for range 3 {
		ch := make(chan int) // want "sending to ch: function can return"
		<-other
		go func() {
			defer close(ch)
			ch <- 1
		}()
	}
}

func okLoopRangeBeforeStartWithClose() {
	for range 3 {
		ch := make(chan int)
		for range ch {
		}
		go func() {
			defer close(ch)
			ch <- 1
		}()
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

func okCloseWithoutSend() {
	ch := make(chan int)
	go func() {
		defer close(ch)
		v, err := work()
		if err != nil {
			return
		}
		ch <- v
	}()
	if v, ok := <-ch; ok {
		use(v)
	}
}

func badCloseWithoutSend(ctx context.Context) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		defer close(ch)
		v, err := work()
		if err != nil {
			return
		}
		ch <- v
	}()
	select {
	case v, ok := <-ch:
		use(v, ok)
	case <-ctx.Done():
	}
}

func okRangeCloseWithoutSend() {
	ch := make(chan int)
	go func() {
		defer close(ch)
		if cond() {
			ch <- 1
		}
	}()
	for v := range ch {
		use(v)
	}
}

// Channels that the analyzer gives up because it does not understand every use.

func silentReturned() chan int {
	ch := make(chan int)
	go func() { ch <- 1 }()
	return ch
}

func silentStored(b *box) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	b.ch = ch
}

func silentPassed() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	use(ch)
}

func silentReassigned() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	ch = nil
}

func okReceiveInDefer() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	defer func() { <-ch }()
}

func badLiteralInDefer() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	defer func() { use() }()
}

func okSendInSelect(done chan bool) {
	ch := make(chan int)
	go func() {
		select {
		case ch <- 1:
		case <-done:
		}
	}()
}

func badSendInSelectWithOneCase() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		select {
		case ch <- 1:
		}
	}()
}

// Channels that the analyzer gives up because of another channel of the sender.

// The sender of first also closes second.
func badOtherChannelClosed() {
	first := make(chan int)  // want "sending to first: function can return"
	second := make(chan int) // want "sending to second: function can return"
	go func() {
		first <- 1
		close(second)
	}()
	go func() { second <- 1 }()
}

func badOtherChannelNotClosed() {
	first := make(chan int)  // want "sending to first: function can return"
	second := make(chan int) // want "sending to second: function can return"
	go func() {
		first <- 1
	}()
	go func() { second <- 1 }()
}

// Goroutines that are started repeatedly.

func badStartInLoop() {
	ch := make(chan int) // want "sending to ch: function can return"
	for range 3 {
		go func() { ch <- 1 }()
	}
}

func okStartAndReceiveInLoop() {
	ch := make(chan int)
	for range 3 {
		go func() { ch <- 1 }()
		<-ch
	}
}

// Each iteration of the outer loop has a new channel, but the inner loop does
// not.
func badStartInInnerLoop() {
	for range 3 {
		ch := make(chan int) // want "sending to ch: function can return"
		for range 3 {
			go func() { ch <- 1 }()
		}
	}
}

func badStartAfterInnerLoop() {
	for range 3 {
		ch := make(chan int) // want "sending to ch: function can return"
		for range 3 {
			use()
		}
		go func() { ch <- 1 }()
	}
}

// Directives.

func ignored() {
	//gomend:ignore chanleak the goroutine is meant to block
	ch := make(chan int)
	go func() { ch <- 1 }()
}

func badIgnoredForOther() {
	//gomend:ignore atomicmix this is about something else
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
}
