// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package correlated has functions with several conditions. Some paths through
// them are not possible, because the conditions depend on each other. The names
// of the functions have the same meaning as in package basic.
package correlated

import (
	"context"
	"flag"
	"io"
	"os"
	"time"
)

type box struct{ ok, done bool }

type point struct{ x, y int }

type failure struct{}

func (*failure) Error() string { return "failed" }

type toggle bool

func (t *toggle) flip()    { *t = !*t }
func (t toggle) get() bool { return bool(t) }

type myBool bool

var verbose, quiet bool

const (
	disabled = false
	one      = 1
)

func work() (int, error)          { return 0, nil }
func both() (int, bool)           { return 0, true }
func cause() error                { return nil }
func cond() bool                  { return true }
func test(int) bool               { return true }
func number() int                 { return 0 }
func pick() *box                  { return nil }
func use(...any)                  {}
func convert[T ~bool](n int) bool { return n == 1 }

// Which conditions agree. The goroutine starts under the first condition, and the
// function receives under the second.

func okSameVariable(ok, other bool) {
	ch := make(chan int)
	if ok {
		go func() { ch <- 1 }()
	}
	if ok {
		<-ch
	}
}

func badOtherVariable(ok, other bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if ok {
		go func() { ch <- 1 }()
	}
	if other {
		<-ch
	}
}

func okParentheses(ok bool) {
	ch := make(chan int)
	if ok {
		go func() { ch <- 1 }()
	}
	if ok {
		<-ch
	}
}

func badNotInParentheses(ok bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if ok {
		go func() { ch <- 1 }()
	}
	if !(ok) {
		<-ch
	}
}

func okNotNot(ok bool) {
	ch := make(chan int)
	if ok {
		go func() { ch <- 1 }()
	}
	if !!ok {
		<-ch
	}
}

func badNotNot(ok bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if ok {
		go func() { ch <- 1 }()
	}
	if !!!ok {
		<-ch
	}
}

func okNil(err error) {
	ch := make(chan int)
	if err != nil {
		go func() { ch <- 1 }()
	}
	if nil != err {
		<-ch
	}
}

func badNil(err error) {
	ch := make(chan int) // want "sending to ch: function can return"
	if err != nil {
		go func() { ch <- 1 }()
	}
	if nil == err {
		<-ch
	}
}

func okNotEqual(a, b int) {
	ch := make(chan int)
	if a != b {
		go func() { ch <- 1 }()
	}
	if !(a == b) {
		<-ch
	}
}

func badNotEqual(a, b int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if a != b {
		go func() { ch <- 1 }()
	}
	if a == b {
		<-ch
	}
}

func okLess(a, b int) {
	ch := make(chan int)
	if a < b {
		go func() { ch <- 1 }()
	}
	if !(a >= b) {
		<-ch
	}
}

func badLess(a, b int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if a < b {
		go func() { ch <- 1 }()
	}
	if a >= b {
		<-ch
	}
}

func okGreater(a, b int) {
	ch := make(chan int)
	if a < b {
		go func() { ch <- 1 }()
	}
	if b > a {
		<-ch
	}
}

func badGreater(a, b int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if a < b {
		go func() { ch <- 1 }()
	}
	if a > b {
		<-ch
	}
}

func okLessOrEqual(a, b int) {
	ch := make(chan int)
	if a <= b {
		go func() { ch <- 1 }()
	}
	if !(b < a) {
		<-ch
	}
}

func badLessOrEqual(a, b int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if a <= b {
		go func() { ch <- 1 }()
	}
	if b < a {
		<-ch
	}
}

func okGreaterOrEqual(a, b int) {
	ch := make(chan int)
	if a >= b {
		go func() { ch <- 1 }()
	}
	if b <= a {
		<-ch
	}
}

func badGreaterOrEqual(a, b int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if a >= b {
		go func() { ch <- 1 }()
	}
	if a <= b {
		<-ch
	}
}

func okArithmetic(a, b int) {
	ch := make(chan int)
	if a+1 == b*2 {
		go func() { ch <- 1 }()
	}
	if a+1 == b*2 {
		<-ch
	}
}

func badArithmetic(a, b int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if a+1 == b*2 {
		go func() { ch <- 1 }()
	}
	if a+2 == b*2 {
		<-ch
	}
}

func okLength(s string) {
	ch := make(chan int)
	if len(s) == 0 {
		go func() { ch <- 1 }()
	}
	if len(s) == 0 {
		<-ch
	}
}

func badLength(s string) {
	ch := make(chan int) // want "sending to ch: function can return"
	if len(s) == 0 {
		go func() { ch <- 1 }()
	}
	if cap([]byte(s)) == 0 {
		<-ch
	}
}

func okConversion(n int) {
	ch := make(chan int)
	if int8(n) == 1 {
		go func() { ch <- 1 }()
	}
	if int8(n) == 1 {
		<-ch
	}
}

func badConversion(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if int8(n) == 1 {
		go func() { ch <- 1 }()
	}
	if uint8(n) == 1 {
		<-ch
	}
}

func okCall(n int) {
	ch := make(chan int)
	if test(n) {
		go func() { ch <- 1 }()
	}
	if test(n) {
		<-ch
	}
}

func badCall(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if test(n) {
		go func() { ch <- 1 }()
	}
	if test(n + 1) {
		<-ch
	}
}

func okMethod(ctx, other context.Context) {
	ch := make(chan int)
	if ctx.Err() != nil {
		go func() { ch <- 1 }()
	}
	if ctx.Err() != nil {
		<-ch
	}
}

func badMethodOfOther(ctx, other context.Context) {
	ch := make(chan int) // want "sending to ch: function can return"
	if ctx.Err() != nil {
		go func() { ch <- 1 }()
	}
	if other.Err() != nil {
		<-ch
	}
}

func okField(a, b *box) {
	ch := make(chan int)
	if a.ok {
		go func() { ch <- 1 }()
	}
	if a.ok {
		<-ch
	}
}

func badFieldOfOther(a, b *box) {
	ch := make(chan int) // want "sending to ch: function can return"
	if a.ok {
		go func() { ch <- 1 }()
	}
	if b.ok {
		<-ch
	}
}

func okOtherField(a *box) {
	ch := make(chan int)
	if a.ok {
		go func() { ch <- 1 }()
	}
	if a.ok {
		<-ch
	}
}

func badOtherField(a *box) {
	ch := make(chan int) // want "sending to ch: function can return"
	if a.ok {
		go func() { ch <- 1 }()
	}
	if a.done {
		<-ch
	}
}

func okElement(list []bool) {
	ch := make(chan int)
	if list[0] {
		go func() { ch <- 1 }()
	}
	if list[0] {
		<-ch
	}
}

func badElement(list []bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if list[0] {
		go func() { ch <- 1 }()
	}
	if list[1] {
		<-ch
	}
}

func okSlice(s string) {
	ch := make(chan int)
	if s[1:] == "" {
		go func() { ch <- 1 }()
	}
	if s[1:] == "" {
		<-ch
	}
}

func badSlice(s string) {
	ch := make(chan int) // want "sending to ch: function can return"
	if s[1:] == "" {
		go func() { ch <- 1 }()
	}
	if s[:1] == "" {
		<-ch
	}
}

func okPointer(p, q *bool) {
	ch := make(chan int)
	if *p {
		go func() { ch <- 1 }()
	}
	if *p {
		<-ch
	}
}

func badPointer(p, q *bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if *p {
		go func() { ch <- 1 }()
	}
	if *q {
		<-ch
	}
}

func okTypeAssertion(x any) {
	ch := make(chan int)
	if x.(bool) {
		go func() { ch <- 1 }()
	}
	if x.(bool) {
		<-ch
	}
}

func badTypeAssertion(x any) {
	ch := make(chan int) // want "sending to ch: function can return"
	if x.(bool) {
		go func() { ch <- 1 }()
	}
	if !x.(bool) {
		<-ch
	}
}

func okOtherPackage() {
	ch := make(chan int)
	if os.Args == nil {
		go func() { ch <- 1 }()
	}
	if os.Args == nil {
		<-ch
	}
}

func badOtherPackage() {
	ch := make(chan int) // want "sending to ch: function can return"
	if os.Args == nil {
		go func() { ch <- 1 }()
	}
	if flag.Args() == nil {
		<-ch
	}
}

func okPackageVariable() {
	ch := make(chan int)
	if verbose {
		go func() { ch <- 1 }()
	}
	if verbose {
		<-ch
	}
}

func badPackageVariable() {
	ch := make(chan int) // want "sending to ch: function can return"
	if verbose {
		go func() { ch <- 1 }()
	}
	if !verbose {
		<-ch
	}
}

func okGenericCall() {
	ch := make(chan int)
	if convert[bool](1) {
		go func() { ch <- 1 }()
	}
	if convert[bool](1) {
		<-ch
	}
}

func badGenericCall() {
	ch := make(chan int) // want "sending to ch: function can return"
	if convert[bool](1) {
		go func() { ch <- 1 }()
	}
	if convert[myBool](1) == true {
		<-ch
	}
}

// The inner variable is another one.
func badShadowed(ok bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if ok {
		go func() { ch <- 1 }()
	}
	{
		ok := cond()
		if ok {
			<-ch
		}
	}
}

func okNotShadowed(ok bool) {
	ch := make(chan int)
	if ok {
		go func() { ch <- 1 }()
	}
	{
		use(cond())
		if ok {
			<-ch
		}
	}
}

// Conditions that are not compared, so each has both results.

// Each receive gives another value.
func badReceiveInCondition(other chan bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if <-other {
		go func() { ch <- 1 }()
	}
	if <-other {
		<-ch
	}
}

func badReceiveInPartOfCondition(other chan int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if <-other+1 == 2 {
		go func() { ch <- 1 }()
	}
	if <-other+1 == 2 {
		<-ch
	}
}

func badFunctionLiteral() {
	ch := make(chan int) // want "sending to ch: function can return"
	if test(func() int { return 1 }()) {
		go func() { ch <- 1 }()
	}
	if test(func() int { return 2 }()) {
		<-ch
	}
}

// Conditions that are combined.

func okBothOfAnd(a, b, c bool) {
	ch := make(chan int)
	if a && b {
		go func() { ch <- 1 }()
	}
	if a {
		<-ch
	}
}

func badNotPartOfAnd(a, b, c bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if a && b {
		go func() { ch <- 1 }()
	}
	if c {
		<-ch
	}
}

func okSecondOfAnd(a, b bool) {
	ch := make(chan int)
	if a && b {
		go func() { ch <- 1 }()
	}
	if b {
		<-ch
	}
}

func badSecondOfOr(a, b bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if a || b {
		go func() { ch <- 1 }()
	}
	if b {
		<-ch
	}
}

func okNeitherOfOr(a, b bool) {
	ch := make(chan int)
	if !(a || b) {
		go func() { ch <- 1 }()
	}
	if !b {
		<-ch
	}
}

func badNeitherOfAnd(a, b bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if !(a && b) {
		go func() { ch <- 1 }()
	}
	if !b {
		<-ch
	}
}

func okPartDecidedBefore(a, b bool) {
	ch := make(chan int)
	if !a {
		return
	}
	if a && b {
		go func() { ch <- 1 }()
	}
	if b {
		<-ch
	}
}

func badPartNotDecidedBefore(a, b, c bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if !c {
		return
	}
	if a || b {
		go func() { ch <- 1 }()
	}
	if b {
		<-ch
	}
}

func okElse(ok bool) {
	ch := make(chan int)
	if ok {
		use()
	} else {
		go func() { ch <- 1 }()
	}
	if !ok {
		<-ch
	}
}

func badElse(ok bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if ok {
		use()
	} else {
		go func() { ch <- 1 }()
	}
	if ok {
		<-ch
	}
}

// Constants. A subject that equals one does not equal another.

func okOtherConstant(n int) {
	ch := make(chan int)
	if n == 1 {
		go func() { ch <- 1 }()
	}
	if n != 2 {
		<-ch
	}
}

func badOtherConstant(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if n != 1 {
		go func() { ch <- 1 }()
	}
	if n != 2 {
		<-ch
	}
}

func okZero(f float64) {
	ch := make(chan int)
	if f == 1 {
		go func() { ch <- 1 }()
	}
	if f == 1.0 {
		<-ch
	}
}

func badZero(f float64) {
	ch := make(chan int) // want "sending to ch: function can return"
	if f == 1 {
		go func() { ch <- 1 }()
	}
	if f == 1.5 {
		<-ch
	}
}

func okText(s string) {
	ch := make(chan int)
	if s == "a" {
		go func() { ch <- 1 }()
	}
	if s != "b" {
		<-ch
	}
}

func badText(s string) {
	ch := make(chan int) // want "sending to ch: function can return"
	if s == "a" {
		go func() { ch <- 1 }()
	}
	if s != "a" {
		<-ch
	}
}

func okNamedConstant(n int) {
	ch := make(chan int)
	if n == one {
		go func() { ch <- 1 }()
	}
	if n == 1 {
		<-ch
	}
}

func badNamedConstant(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if n == one {
		go func() { ch <- 1 }()
	}
	if n == 1+one {
		<-ch
	}
}

func okNilIsConstant(x any) {
	ch := make(chan int)
	if x == nil {
		go func() { ch <- 1 }()
	}
	if x != 1 {
		<-ch
	}
}

func badNilIsConstant(x any) {
	ch := make(chan int) // want "sending to ch: function can return"
	if x != nil {
		go func() { ch <- 1 }()
	}
	if x != 1 {
		<-ch
	}
}

func okTypesOfConstants(x any) {
	ch := make(chan int)
	if x == int8(1) {
		go func() { ch <- 1 }()
	}
	if x != 1 {
		<-ch
	}
}

func badTypesOfConstants(x any) {
	ch := make(chan int) // want "sending to ch: function can return"
	if x == int8(1) {
		go func() { ch <- 1 }()
	}
	if x != int8(1) {
		<-ch
	}
}

func okNotConstant(err error) {
	ch := make(chan int)
	if err == io.EOF {
		go func() { ch <- 1 }()
	}
	if err == io.EOF {
		<-ch
	}
}

func badNotConstant(err error) {
	ch := make(chan int) // want "sending to ch: function can return"
	if err == io.EOF {
		go func() { ch <- 1 }()
	}
	if err != nil {
		<-ch
	}
}

// Switch statements.

func okSwitchWithoutTag(n int) {
	ch := make(chan int)
	switch {
	case n == 1:
		go func() { ch <- 1 }()
	}
	switch {
	case n == 2:
		return
	case n != 1:
		return
	}
	<-ch
}

func badSwitchWithoutTag(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	switch {
	case n == 1:
		go func() { ch <- 1 }()
	}
	switch {
	case n == 2:
		return
	case n == 1:
		return
	}
	<-ch
}

func okSwitchWithTag(n int) {
	ch := make(chan int)
	switch n {
	case 1, 2:
		go func() { ch <- 1 }()
	}
	switch n {
	case 2:
		<-ch
	case 1:
		<-ch
	}
}

func badSwitchWithTag(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	switch n {
	case 1, 2:
		go func() { ch <- 1 }()
	}
	switch n {
	case 2:
		<-ch
	case 3:
		<-ch
	}
}

func okSwitchDefault(n int) {
	ch := make(chan int)
	if n == 1 {
		go func() { ch <- 1 }()
	}
	switch n {
	default:
		return
	case 1:
		<-ch
	}
}

func badSwitchDefault(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if n != 1 {
		go func() { ch <- 1 }()
	}
	switch n {
	default:
		return
	case 1:
		<-ch
	}
}

func okSwitchFallthrough(n int) {
	ch := make(chan int)
	if n == 1 {
		go func() { ch <- 1 }()
	}
	switch n {
	case 1:
		fallthrough
	case 2:
		<-ch
	}
}

func badSwitchFallthrough(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if n == 1 {
		go func() { ch <- 1 }()
	}
	switch n {
	case 0:
		fallthrough
	case 2:
		<-ch
	}
}

func okSwitchConstantCase(n int) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	switch {
	case disabled:
		return
	}
	<-ch
}

func badSwitchConstantCase(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	switch {
	case !disabled:
		return
	}
	<-ch
}

// Assignments end the facts about a variable.

func badAssigned(ok, other bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if ok {
		go func() { ch <- 1 }()
	}
	ok = cond()
	if ok {
		<-ch
	}
}

func okNotAssigned(ok, other bool) {
	ch := make(chan int)
	if ok {
		go func() { ch <- 1 }()
	}
	other = cond()
	if ok {
		<-ch
	}
}

func badAssignedAsSecond(ok bool, n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if ok {
		go func() { ch <- 1 }()
	}
	n, ok = 1, cond()
	if ok {
		<-ch
	}
}

func okNotAssignedAsSecond(ok bool, n int) {
	ch := make(chan int)
	if ok {
		go func() { ch <- 1 }()
	}
	n, _ = 1, cond()
	if ok {
		<-ch
	}
}

func badAssignedInBranch(ok, other bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if ok {
		go func() { ch <- 1 }()
	}
	if other {
		ok = cond()
	}
	if ok {
		<-ch
	}
}

func okNotAssignedInBranch(ok, other bool) {
	ch := make(chan int)
	if ok {
		go func() { ch <- 1 }()
	}
	if other {
		use(ok)
	}
	if ok {
		<-ch
	}
}

func badAssignedByRedeclaration(ok bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if ok {
		go func() { ch <- 1 }()
	}
	n, ok := both()
	use(n)
	if ok {
		<-ch
	}
}

func okNotAssignedByRedeclaration(ok bool) {
	ch := make(chan int)
	if ok {
		go func() { ch <- 1 }()
	}
	n, _ := both()
	use(n)
	if ok {
		<-ch
	}
}

func badIncrement(n, m int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if n == 1 {
		go func() { ch <- 1 }()
	}
	n++
	if n == 1 {
		<-ch
	}
}

func okNoIncrement(n, m int) {
	ch := make(chan int)
	if n == 1 {
		go func() { ch <- 1 }()
	}
	m++
	if n == 1 {
		<-ch
	}
}

func badOperatorAssignment(n, m int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if n == 1 {
		go func() { ch <- 1 }()
	}
	n += 2
	if n == 1 {
		<-ch
	}
}

func okNoOperatorAssignment(n, m int) {
	ch := make(chan int)
	if n == 1 {
		go func() { ch <- 1 }()
	}
	m += 2
	if n == 1 {
		<-ch
	}
}

func badOperand(a, b, c int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if a < b {
		go func() { ch <- 1 }()
	}
	b = 1
	if a < b {
		<-ch
	}
}

func okNoOperand(a, b, c int) {
	ch := make(chan int)
	if a < b {
		go func() { ch <- 1 }()
	}
	c = 1
	if a < b {
		<-ch
	}
}

func badRangeKey(n, m int, list []int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if n == 1 {
		go func() { ch <- 1 }()
	}
	for n = range list {
		use()
	}
	if n == 1 {
		<-ch
	}
}

func okNoRangeKey(n, m int, list []int) {
	ch := make(chan int)
	if n == 1 {
		go func() { ch <- 1 }()
	}
	for m = range list {
		use()
	}
	if n == 1 {
		<-ch
	}
}

func badRangeValue(n, m int, list []int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if n == 1 {
		go func() { ch <- 1 }()
	}
	for _, n = range list {
		use()
	}
	if n == 1 {
		<-ch
	}
}

func okNoRangeValue(n, m int, list []int) {
	ch := make(chan int)
	if n == 1 {
		go func() { ch <- 1 }()
	}
	for _, m = range list {
		use()
	}
	if n == 1 {
		<-ch
	}
}

func badAssignedFromSelect(ok bool, other chan bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if ok {
		go func() { ch <- 1 }()
	}
	select {
	case ok = <-other:
	}
	if ok {
		<-ch
	}
}

func okNotAssignedFromSelect(ok bool, other chan bool) {
	ch := make(chan int)
	if ok {
		go func() { ch <- 1 }()
	}
	select {
	case <-other:
	}
	if ok {
		<-ch
	}
}

func badPackageVariableAssigned() {
	ch := make(chan int) // want "sending to ch: function can return"
	if verbose {
		go func() { ch <- 1 }()
	}
	verbose = cond()
	if verbose {
		<-ch
	}
}

func okPackageVariableNotAssigned() {
	ch := make(chan int)
	if verbose {
		go func() { ch <- 1 }()
	}
	quiet = cond()
	if verbose {
		<-ch
	}
}

func badDeclaredInLoop() {
	for range 3 {
		ch := make(chan int) // want "sending to ch: function can return"
		ok := cond()
		if ok {
			go func() { ch <- 1 }()
		}
		if !ok {
			<-ch
		}
	}
}

// What is known about ok ends with each iteration.
func okDeclaredInLoop() {
	for range 3 {
		ch := make(chan int)
		ok := cond()
		if ok {
			go func() { ch <- 1 }()
		}
		if ok {
			<-ch
		}
	}
}

// The variable is a new one in each iteration.
func badTypeSwitchVariable(err error, list []any) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if err == nil {
		<-ch
		return
	}
	for _, x := range list {
		switch v := x.(type) {
		case bool:
			if v {
				if err = cause(); err != nil {
					<-ch
					return
				}
				continue
			}
			if err != nil {
				<-ch
			}
			return
		}
	}
	<-ch
}

func okVariableOutsideTypeSwitch(v bool, err error, list []any) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if err == nil {
		<-ch
		return
	}
	for _, x := range list {
		switch x.(type) {
		case bool:
			if v {
				if err = cause(); err != nil {
					<-ch
					return
				}
				continue
			}
			if err != nil {
				<-ch
			}
			return
		}
	}
	<-ch
}

// What is assigned.

// Things that can change unseen. Two places agree, but the same place, when a path
// comes to it again, does not.

// The function can return without a receive only if the loop runs once and then
// ends.
func badLoopUntilCall(err error) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if err == nil {
		<-ch
		return
	}
	for cond() {
		if err = cause(); err != nil {
			<-ch
			return
		}
	}
	if err != nil {
		<-ch
	}
}

func badLoopUntilField(err error, b *box) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if err == nil {
		<-ch
		return
	}
	for b.ok {
		if err = cause(); err != nil {
			<-ch
			return
		}
	}
	if err != nil {
		<-ch
	}
}

func badAfterLoopUntilField(b *box) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	first := true
	for b.ok {
		first = false
	}
	if first {
		<-ch
	}
}

func badLoopUntilElement(err error, list []bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if err == nil {
		<-ch
		return
	}
	for list[0] {
		if err = cause(); err != nil {
			<-ch
			return
		}
	}
	if err != nil {
		<-ch
	}
}

func badLoopUntilPointer(err error, p *bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if err == nil {
		<-ch
		return
	}
	for *p {
		if err = cause(); err != nil {
			<-ch
			return
		}
	}
	if err != nil {
		<-ch
	}
}

func badLoopUntilPackageVariable(err error) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if err == nil {
		<-ch
		return
	}
	for verbose {
		if err = cause(); err != nil {
			<-ch
			return
		}
	}
	if err != nil {
		<-ch
	}
}

func badLoopUntilOperand(err error, n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if err == nil {
		<-ch
		return
	}
	for test(n) && n == 1 {
		if err = cause(); err != nil {
			<-ch
			return
		}
	}
	if err != nil {
		<-ch
	}
}

func badLoopUntilAssignedByLiteral(err error, ok bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	time.AfterFunc(1, func() { ok = false })
	if err == nil {
		<-ch
		return
	}
	for ok {
		if err = cause(); err != nil {
			<-ch
			return
		}
	}
	if err != nil {
		<-ch
	}
}

func badLoopUntilAddressTaken(err error, ok bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	use(&ok)
	if err == nil {
		<-ch
		return
	}
	for ok {
		if err = cause(); err != nil {
			<-ch
			return
		}
	}
	if err != nil {
		<-ch
	}
}

// Nothing changes the variable, so the loop does not end.
func okLoopUntilNeverChanged(err error, ok bool) {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if err == nil {
		<-ch
		return
	}
	for ok {
		if err = cause(); err != nil {
			<-ch
			return
		}
	}
	if err != nil {
		<-ch
	}
}

// The other function may change the variable.
func badLoopInLiteral(ok bool) {
	func(err error) {
		ch := make(chan int) // want "sending to ch: function can return"
		go func() { ch <- 1 }()
		if err == nil {
			<-ch
			return
		}
		for ok {
			if err = cause(); err != nil {
				<-ch
				return
			}
		}
		if err != nil {
			<-ch
		}
	}(cause())
}

// The loop is taken to agree with the condition before it, and so never to end.
func missedLoopAfterCondition() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	if !cond() {
		<-ch
		return
	}
	for cond() {
		use()
	}
}

func okTwoPlacesInLoop(b *box) {
	for range 3 {
		ch := make(chan int)
		if b.ok {
			go func() { ch <- 1 }()
		}
		if b.ok {
			<-ch
		}
	}
}

func badTwoPlacesInLoop(b *box) {
	ch := make(chan int) // want "sending to ch: function can return"
	for range 3 {
		if b.ok {
			break
		}
		if b.done {
			go func() { ch <- 1 }()
			break
		}
	}
	if b.ok {
		<-ch
	}
}

// In the second iteration, all cases are possible again.
func badSwitchInLoop() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	for {
		switch number() {
		case 1:
			use()
		case 2:
			return
		}
	}
}

// The context may be canceled after the first condition. The analyzer assumes that
// the two agree.
func missedConditionBeforeStart(ctx context.Context) {
	ch := make(chan int)
	if ctx.Err() != nil {
		return
	}
	go func() { ch <- 1 }()
	if ctx.Err() != nil {
		return
	}
	<-ch
}

func badConditionAfterStart(ctx context.Context) {
	ch := make(chan int) // want "sending to ch: function can return"
	use(ctx)
	go func() { ch <- 1 }()
	if ctx.Err() != nil {
		return
	}
	<-ch
}

// Two places agree, even if something else can change the variable.
func okLiteralBetweenEqualConditions(ok bool) {
	ch := make(chan int)
	if ok {
		go func() { ch <- 1 }()
	}
	time.AfterFunc(1, func() { ok = false })
	if ok {
		<-ch
	}
}

// Conditions in the goroutine about captured variables.

func okCaptured(ok bool) {
	ch := make(chan int)
	go func() {
		if ok {
			ch <- 1
		}
	}()
	if ok {
		<-ch
	}
}

func badCaptured(ok, other bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		if ok {
			ch <- 1
		}
	}()
	if other {
		<-ch
	}
}

func okCapturedKnownBefore(ok bool) {
	ch := make(chan int)
	if ok {
		return
	}
	go func() {
		if ok {
			ch <- 1
		}
	}()
}

func badCapturedKnownBefore(ok bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if !ok {
		return
	}
	go func() {
		if ok {
			ch <- 1
		}
	}()
}

func okCapturedCall() {
	ch := make(chan int)
	go func() {
		if cond() {
			ch <- 1
		}
	}()
	if cond() {
		<-ch
	}
}

func badCapturedCall() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		if cond() {
			ch <- 1
		}
	}()
	if test(1) {
		<-ch
	}
}

func okCapturedTwice(ok bool) {
	ch := make(chan int)
	go func() {
		if ok {
			ch <- 1
		}
		if !ok {
			ch <- 2
		}
	}()
	if ok {
		use()
	}
	<-ch
}

func badCapturedTwice(ok, other bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		if ok {
			ch <- 1
		}
		if !other {
			ch <- 2
		}
	}()
	<-ch
}

func badShadowedInSender(ok bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		ok := cond()
		if ok {
			ch <- 1
		}
	}()
	if ok {
		<-ch
	}
}

func okNotShadowedInSender(ok bool) {
	ch := make(chan int)
	go func() {
		use(cond())
		if ok {
			ch <- 1
		}
	}()
	if ok {
		<-ch
	}
}

func okCapturedCallInLoop() {
	for range 3 {
		ch := make(chan int)
		go func() {
			if cond() {
				ch <- 1
			}
		}()
		if cond() {
			<-ch
		}
	}
}

func badCapturedCallInLoop() {
	for range 3 {
		ch := make(chan int) // want "sending to ch: function can return"
		go func() {
			if cond() {
				ch <- 1
			}
		}()
		if test(1) {
			<-ch
		}
	}
}

// Captured variables that a goroutine tests, and that are assigned while it runs.
// The analyzer cannot tell what the goroutine sees, and gives up.

func okCapturedChangesAfterStart(ok bool) {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		if ok {
			second <- 2
		}
	}()
	ok = false
	<-first
}

func silentCapturedChangesAfterStart(ok bool) {
	first, second := make(chan int), make(chan int)
	go func() {
		first <- 1
		if ok {
			second <- 2
		}
	}()
	ok = true
	<-first
}

func badOtherChangesAfterStart(ok, other bool) {
	first := make(chan int)
	second := make(chan int) // want "sending to second: function can return"
	go func() {
		first <- 1
		if ok {
			second <- 2
		}
	}()
	other = true
	<-first
	use(other)
}

func okSenderChangesCaptured() {
	var err error
	done, res := make(chan bool), make(chan int)
	go func() {
		err = cause()
		done <- true
		if err == nil {
			res <- 1
		}
	}()
	<-done
	if err == nil {
		<-res
	}
}

func badSenderChangesOwn() {
	done := make(chan bool)
	res := make(chan int) // want "sending to res: function can return"
	go func() {
		err := cause()
		done <- true
		if err == nil {
			res <- 1
		}
	}()
	<-done
	if cond() {
		<-res
	}
}

// Two places still agree if something else can change the variable.
func badOtherAssignsCaptured(ok bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		if ok {
			ch <- 1
		}
	}()
	time.AfterFunc(1, func() { ok = false })
}

func badOtherReadsCaptured(ok bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		if ok {
			ch <- 1
		}
	}()
	time.AfterFunc(1, func() { use(ok) })
}

// Each iteration has a new variable.
func badCapturedRangeVariable(list []bool) {
	for _, ok := range list {
		if cond() {
			continue
		}
		ch := make(chan int) // want "sending to ch: function can return"
		go func() {
			if ok {
				ch <- 1
			}
		}()
	}
}

func badCapturedDefinedInLoop() {
	for range 3 {
		ok := cond()
		if cond() {
			continue
		}
		ch := make(chan int) // want "sending to ch: function can return"
		go func() {
			if ok {
				ch <- 1
			}
		}()
	}
}

// The change comes only when the function has a new channel.
func badCapturedAssignedBeforeMake(ok bool) {
	for range 3 {
		ok = cond()
		ch := make(chan int) // want "sending to ch: function can return"
		go func() {
			if ok {
				ch <- 1
			}
		}()
	}
}

// No condition asks about the value.
func badSentVariableChanges(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- n }()
	n = 2
	if cond() {
		v := <-ch
		use(v)
	}
}

// Values that are sent.

func okSentDefinition() {
	res := make(chan int)
	errc := make(chan error)
	go func() {
		v, err := work()
		errc <- err
		if err == nil {
			res <- v
		}
	}()
	err := <-errc
	if err != nil {
		return
	}
	<-res
}

func badSentDefinition() {
	res := make(chan int) // want "sending to res: function can return"
	errc := make(chan error)
	go func() {
		v, err := work()
		errc <- err
		if err == nil {
			res <- v
		}
	}()
	err := <-errc
	if err == nil {
		return
	}
	<-res
}

func okSentDeclaration() {
	res := make(chan int)
	errc := make(chan error)
	go func() {
		v, err := work()
		errc <- err
		if err == nil {
			res <- v
		}
	}()
	var err = <-errc
	if err != nil {
		return
	}
	<-res
}

func badSentDeclarationAssigned() {
	res := make(chan int) // want "sending to res: function can return"
	errc := make(chan error)
	go func() {
		v, err := work()
		errc <- err
		if err == nil {
			res <- v
		}
	}()
	var err = <-errc
	err = cause()
	if err != nil {
		return
	}
	<-res
}

func okSentAssignment() {
	res := make(chan int)
	errc := make(chan error)
	go func() {
		v, err := work()
		errc <- err
		if err == nil {
			res <- v
		}
	}()
	var err error
	err = <-errc
	if err != nil {
		return
	}
	<-res
}

func badSentAssignment() {
	res := make(chan int) // want "sending to res: function can return"
	errc := make(chan error)
	go func() {
		v, err := work()
		errc <- err
		if err == nil {
			res <- v
		}
	}()
	var err error
	_ = <-errc
	err = cause()
	if err != nil {
		return
	}
	<-res
}

func okSentInSelect() {
	res := make(chan int)
	errc := make(chan error)
	go func() {
		v, err := work()
		errc <- err
		if err == nil {
			res <- v
		}
	}()
	select {
	case err := <-errc:
		if err != nil {
			return
		}
	}
	<-res
}

func badSentInSelect() {
	res := make(chan int) // want "sending to res: function can return"
	errc := make(chan error)
	go func() {
		v, err := work()
		errc <- err
		if err == nil {
			res <- v
		}
	}()
	select {
	case err := <-errc:
		if err == nil {
			return
		}
	}
	<-res
}

func okSentNil() {
	res := make(chan int)
	errc := make(chan error)
	go func() {
		v, err := work()
		if err != nil {
			errc <- err
			return
		}
		errc <- nil
		res <- v
	}()
	if err := <-errc; err != nil {
		return
	}
	<-res
}
func badSentNil() {
	res := make(chan int) // want "sending to res: function can return"
	errc := make(chan error)
	go func() {
		v, err := work()
		if err != nil {
			errc <- err
			return
		}
		errc <- cause()
		res <- v
	}()
	if err := <-errc; err != nil {
		return
	}
	<-res
}

// The value is that at the time of the send.
func okSentBeforeAssignment() {
	res := make(chan int)
	errc := make(chan error)
	go func() {
		v, err := work()
		errc <- err
		if err != nil {
			return
		}
		err = cause()
		res <- v
	}()
	err := <-errc
	if err != nil {
		return
	}
	<-res
}

func badSentThenAssigned() {
	res := make(chan int) // want "sending to res: function can return"
	errc := make(chan error)
	go func() {
		v, err := work()
		errc <- err
		err = cause()
		if err != nil {
			return
		}
		res <- v
	}()
	err := <-errc
	if err != nil {
		return
	}
	<-res
}

// The channel gets an interface that has a nil pointer. It is not nil.
func badSentTypedNil() {
	ch := make(chan int) // want "sending to ch: function can return"
	errc := make(chan error)
	go func() {
		var err *failure
		errc <- err
		if err == nil {
			ch <- 1
		}
	}()
	if err := <-errc; err == nil {
		<-ch
	}
}

func okSentToOuterVariable() {
	var err error
	func() {
		res := make(chan int)
		errc := make(chan error)
		go func() {
			v, err := work()
			errc <- err
			if err == nil {
				res <- v
			}
		}()
		err = <-errc
		if err != nil {
			return
		}
		<-res
	}()
}

func badSentToOuterVariableAssigned() {
	var err error
	func() {
		res := make(chan int) // want "sending to res: function can return"
		errc := make(chan error)
		go func() {
			v, err := work()
			errc <- err
			if err == nil {
				res <- v
			}
		}()
		err = <-errc
		err = cause()
		if err != nil {
			return
		}
		<-res
	}()
}

// If ok is false, the channel is closed, and nothing is sent.
func okReceivedFromSender() {
	ch := make(chan int)
	go func() {
		defer close(ch)
		if cond() {
			return
		}
		ch <- 1
		ch <- 2
	}()
	v, ok := <-ch
	if !ok {
		return
	}
	use(v)
	<-ch
}

func badReceivedFromSender() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		defer close(ch)
		if cond() {
			return
		}
		ch <- 1
		ch <- 2
	}()
	v, ok := <-ch
	if ok {
		return
	}
	use(v)
	<-ch
}

// Nothing is known about what another channel gives.
func badReceivedUnknownValue() {
	errc := make(chan error)
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		errc <- cause()
		ch <- 1
	}()
	err := cause()
	if err != nil {
		<-errc
		<-ch
		return
	}
	err = <-errc
	if err != nil {
		return
	}
	<-ch
}

func badClosedIsNotOK() {
	more := make(chan int) // want "sending to more: function can return"
	ch := make(chan int)
	go func() {
		if cond() {
			close(ch)
			more <- 1
			return
		}
		ch <- 1
	}()
	v, ok := <-ch
	if !ok {
		return
	}
	use(v)
	<-more
}

func badTwoValues() {
	errs, others := make(chan error), make(chan error)
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		err, other := cause(), cause()
		errs <- err
		others <- other
		if err == nil && other != nil {
			ch <- 1
		}
	}()
	if err := <-errs; err != nil {
		<-others
		return
	}
	if err := <-others; err != nil {
		return
	}
}

func badValuesOfTwoSenders() {
	errs, others := make(chan error), make(chan error)
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		err := cause()
		errs <- err
		if err == nil {
			ch <- 1
		}
	}()
	go func() {
		err := cause()
		others <- err
		if err != nil {
			ch <- 1
		}
	}()
	err := <-errs
	other := <-others
	if err == nil && other != nil {
		return
	}
	if err == nil || other != nil {
		<-ch
	}
}

// The second variable gets a value, not whether the channel is open.
func badTwoReceives() {
	numbers, more := make(chan int), make(chan bool)
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		numbers <- 1
		more <- cond()
		ch <- 1
	}()
	n, ok := <-numbers, <-more
	if !ok {
		return
	}
	use(n)
	<-ch
}

// The variable of the loop is a new one in each iteration.
func badRangeInSender(list []bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		err := cause()
		if err == nil {
			return
		}
		for _, ok := range list {
			if ok {
				if err = cause(); err != nil {
					return
				}
				continue
			}
			if err == nil {
				ch <- 1
			}
			return
		}
	}()
}

func okVariableOutsideRangeInSender(ok bool, list []bool) {
	ch := make(chan int)
	go func() {
		err := cause()
		if err == nil {
			return
		}
		for range list {
			if ok {
				if err = cause(); err != nil {
					return
				}
				continue
			}
			if err == nil {
				ch <- 1
			}
			return
		}
	}()
}

// The interface is not nil, even if the pointer is.
func badReceivedAsInterface() {
	ch := make(chan int) // want "sending to ch: function can return"
	errc := make(chan *failure)
	go func() {
		var err *failure
		if cond() {
			err = new(failure)
		}
		errc <- err
		if err == nil {
			ch <- 1
		}
	}()
	var err error
	err = <-errc
	if err != nil {
		return
	}
	<-ch
}

func badReceivedFromOther(other chan bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	if v, ok := <-other; ok || v {
		return
	}
	<-ch
}

// The goroutine stops without a return.
func okSenderBlocks(ok bool) {
	ch := make(chan int)
	go func() {
		if ok {
			ch <- 1
			select {}
		}
	}()
	if ok {
		<-ch
	}
}

func badSenderBlocks(ok, other bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		if ok {
			ch <- 1
			select {}
		}
	}()
	if other {
		<-ch
	}
}

// Known values that are assigned.

func okFlag() {
	ch := make(chan int)
	started := false
	if cond() {
		started = true
		go func() { ch <- 1 }()
	}
	if started {
		<-ch
	}
}

func badFlagReset() {
	ch := make(chan int) // want "sending to ch: function can return"
	started := false
	if cond() {
		started = true
		go func() { ch <- 1 }()
	}
	started = false
	if started {
		<-ch
	}
}

func okFlagTwice() {
	ch := make(chan int)
	started := false
	if cond() {
		started = true
		go func() { ch <- 1 }()
	}
	if !started {
		return
	}
	<-ch
}

func badFlagUnknown() {
	ch := make(chan int) // want "sending to ch: function can return"
	started := false
	if cond() {
		started = test(1)
		go func() { ch <- 1 }()
	}
	if !started {
		return
	}
	<-ch
}

func okZeroError() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	var err error
	if err != nil {
		return
	}
	<-ch
}

func badZeroError() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	var err error = cause()
	if err != nil {
		return
	}
	<-ch
}

func okZeroErrorThenAssigned() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	var err error
	if test(1) {
		<-ch
		if err = cause(); err != nil {
			return
		}
		return
	}
	if err != nil {
		return
	}
	<-ch
}

func badZeroErrorThenAssigned() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	var err error
	if test(1) {
		if err = cause(); err != nil {
			return
		}
		return
	}
	if err != nil {
		return
	}
	<-ch
}

func okZeroNumber() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	var n int
	if n != 0 {
		return
	}
	<-ch
}

func badZeroNumber() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	var n int
	if n != 1 {
		return
	}
	<-ch
}

func okZeroFloat() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	var x float64
	if x != 0 {
		return
	}
	<-ch
}

func badZeroFloat() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	var x float64
	if x != 0.5 {
		return
	}
	<-ch
}

func okZeroString() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	var s string
	if s != "" {
		return
	}
	<-ch
}

func badZeroString() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	var s string
	if s != "a" {
		return
	}
	<-ch
}

func okZeroPointer() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	var p *box
	if p != nil {
		return
	}
	<-ch
}

func badZeroPointer() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	var p *box
	if p == nil {
		return
	}
	<-ch
}

func okZeroSlice() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	var list []int
	if list != nil {
		return
	}
	<-ch
}

func badZeroSlice() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	var list []int
	if list == nil {
		return
	}
	<-ch
}

func okZeroBoolean() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	var b myBool
	if b {
		return
	}
	<-ch
}

func badZeroBoolean() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	var b myBool
	if !b {
		return
	}
	<-ch
}

func okConstantNumber() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	n := one
	if n != 1 {
		return
	}
	<-ch
}

func badConstantNumber() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	n := one
	if n != 2 {
		return
	}
	<-ch
}

func okConstantString() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	var s = "a"
	if s != "a" {
		return
	}
	<-ch
}

func badConstantString() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	var s = "a"
	if s != "b" {
		return
	}
	<-ch
}

func okConstantInInterface() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	var x any = 1
	if x != 1 {
		return
	}
	<-ch
}

func badConstantInInterface() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	var x any = 1
	if x != int8(1) {
		return
	}
	<-ch
}

func okBooleanInInterface() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	var x any = true
	if x != true {
		return
	}
	<-ch
}

func badBooleanInInterface() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	var x any = true
	if x != false {
		return
	}
	<-ch
}

func okSecondOfTwo() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	n, ok := number(), true
	use(n)
	if !ok {
		return
	}
	<-ch
}

func badSecondOfTwo() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	n, ok := number(), true
	use(n)
	if ok {
		return
	}
	<-ch
}

func badZeroOfTypeParameter[T ~int]() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	var x T
	if x == 0 {
		return
	}
	<-ch
}

func badDecremented(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	n = n - 1
	if n != n-1 {
		return
	}
	if n == n-1 {
		<-ch
	}
}

func okSentInParentheses() {
	ch := make(chan int)
	errc := make(chan error)
	go func() {
		err := cause()
		errc <- (err)
		if err == nil {
			ch <- 1
		}
	}()
	if err := <-errc; err != nil {
		return
	}
	<-ch
}

func badSentInParentheses() {
	ch := make(chan int) // want "sending to ch: function can return"
	errc := make(chan error)
	go func() {
		err := cause()
		errc <- (cause())
		if err == nil {
			ch <- 1
		}
	}()
	if err := <-errc; err != nil {
		return
	}
	<-ch
}

func okAssignedTwoValues() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	n := 1
	n += 1
	n = 1
	if n != 1 {
		return
	}
	<-ch
}

func badConstantAdded() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	n := 1
	n += 1
	if n != 1 {
		return
	}
	<-ch
}

func okFlagInSender() {
	ch := make(chan int)
	go func() {
		failed := false
		if cond() {
			failed = true
			ch <- 1
		}
		if !failed {
			ch <- 2
		}
	}()
	<-ch
}

func badFlagResetInSender() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() {
		failed := false
		if cond() {
			failed = true
			ch <- 1
		}
		failed = false
		if !failed {
			ch <- 2
		}
	}()
	<-ch
}

func okSentError() {
	ch := make(chan int)
	errc := make(chan error)
	go func() {
		var err error
		if cond() {
			err = cause()
		}
		errc <- err
		if err == nil {
			ch <- 1
		}
	}()
	if err := <-errc; err != nil {
		return
	}
	<-ch
}

func badSentErrorReset() {
	ch := make(chan int) // want "sending to ch: function can return"
	errc := make(chan error)
	go func() {
		var err error
		if cond() {
			err = cause()
		}
		errc <- err
		if err = nil; err == nil {
			ch <- 1
		}
	}()
	if err := <-errc; err != nil {
		return
	}
	<-ch
}

func okCapturedFlag() {
	ch := make(chan int)
	wanted := false
	go func() {
		if wanted {
			ch <- 1
		}
	}()
}

func badCapturedFlag() {
	ch := make(chan int) // want "sending to ch: function can return"
	wanted := true
	go func() {
		if wanted {
			ch <- 1
		}
	}()
}

// The flag is a new one in each iteration.
func okFlagInLoop() {
	for range 3 {
		ch := make(chan int)
		started := false
		if cond() {
			started = true
			go func() { ch <- 1 }()
		}
		if started {
			<-ch
		}
	}
}

func badFlagInLoop() {
	for range 3 {
		ch := make(chan int) // want "sending to ch: function can return"
		started := false
		if cond() {
			started = true
			go func() { ch <- 1 }()
		}
		if !started {
			<-ch
		}
	}
}

// The other function may have changed the variable.
func badFlagOfOtherFunction() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	late := false
	time.AfterFunc(1, func() { late = true })
	if late {
		return
	}
	<-ch
}

func badFlagEndsLoop() {
	done := false
	time.AfterFunc(1, func() { done = true })
	for !done {
		time.Sleep(1)
	}
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
}

func badZeroFlagEndsLoop() {
	var done bool
	time.AfterFunc(1, func() { done = true })
	for !done {
		time.Sleep(1)
	}
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
}

// This is correct. The analyzer does not see that the function literal, which
// changes started, runs at the end.
func badThoughFlagIsResetAtEnd() {
	ch := make(chan int) // want "sending to ch: function can return"
	started := false
	defer func() { started = false }()
	if cond() {
		started = true
		go func() { ch <- 1 }()
	}
	if started {
		<-ch
	}
}

// Changes that the analyzer does not see. These functions have a leak that is
// not reported.

func missedFieldAssigned(b *box) {
	ch := make(chan int)
	if b.ok {
		go func() { ch <- 1 }()
	}
	b.ok = false
	if b.ok {
		<-ch
	}
}

func silentSenderAssignsCaptured(ok bool) {
	ch := make(chan int)
	go func() {
		ok = cond()
		if ok {
			ch <- 1
		}
	}()
}

func missedSenderAssigns(ok bool) {
	if ok {
		return
	}
	ch := make(chan int)
	go func() {
		ok = cond()
		ch <- 1
	}()
	if ok {
		return
	}
	<-ch
}

// A variable that gets a received value is tested only once, in a sender.

func okReceivedOkTestedOnce() {
	ch := make(chan int)
	go func() { ch <- 1 }()
	_, ok := <-ch
	go func() {
		if !ok {
			ch <- 2
		}
	}()
}

func badReceivedOkTestedOnce() {
	ch := make(chan int) // want "sending to ch: function can return"
	go func() { ch <- 1 }()
	_, ok := <-ch
	go func() {
		if ok {
			ch <- 2
		}
	}()
}

func okReceivedNilTestedOnce() {
	ch := make(chan error)
	go func() { ch <- nil }()
	err := <-ch
	go func() {
		if err != nil {
			ch <- cause()
		}
	}()
}

func badReceivedNilTestedOnce() {
	ch := make(chan error) // want "sending to ch: function can return"
	go func() { ch <- nil }()
	err := <-ch
	go func() {
		if err == nil {
			ch <- cause()
		}
	}()
}

// Conditions that depend on each other in a way that is not understood. All
// these functions are correct, but they are reported.

func badThoughComputed(err error) {
	ch := make(chan int) // want "sending to ch: function can return"
	failed := err != nil
	if err != nil {
		go func() { ch <- 1 }()
	}
	if failed {
		<-ch
	}
}

func badThoughParameter(ok bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	go func(start bool) {
		if start {
			ch <- 1
		}
	}(ok)
	if ok {
		<-ch
	}
}

func badThoughFieldIsSent() {
	ch := make(chan int) // want "sending to ch: function can return"
	results := make(chan box)
	go func() {
		b := box{ok: cond()}
		results <- b
		if b.ok {
			ch <- 1
		}
	}()
	if b := <-results; b.ok {
		<-ch
	}
}

func badThoughConstantIsSent() {
	ch := make(chan int) // want "sending to ch: function can return"
	more := make(chan bool)
	go func() {
		if cond() {
			more <- true
			ch <- 1
		} else {
			more <- false
		}
	}()
	if ok := <-more; ok {
		<-ch
	}
}

// The function knows the value that the goroutine sends.
func badThoughCapturedIsSent(err error) {
	if err != nil {
		return
	}
	ch := make(chan int) // want "sending to ch: function can return"
	errc := make(chan error)
	go func() {
		errc <- err
		ch <- 1
	}()
	if err := <-errc; err != nil {
		return
	}
	<-ch
}

func badThoughAssignedToField(b *box) {
	ch := make(chan int) // want "sending to ch: function can return"
	more := make(chan bool)
	go func() {
		ok := cond()
		more <- ok
		if ok {
			ch <- 1
		}
	}()
	b.ok = <-more
	if b.ok {
		<-ch
	}
}

func badThoughNotAssigned() {
	ch := make(chan int) // want "sending to ch: function can return"
	errc := make(chan error)
	go func() {
		err := cause()
		errc <- err
		if err == nil {
			ch <- 1
		}
	}()
	if <-errc != nil {
		return
	}
	<-ch
}

// This is correct. The two channels have no goroutine in common, so ch is judged
// alone, and the value from errc is unknown.
func badThoughReceivedFromSeparate() {
	ch := make(chan int) // want "sending to ch: function can return"
	errc := make(chan error)
	go func() { errc <- nil }()
	err := <-errc
	go func() {
		if err != nil {
			ch <- 1
		}
	}()
}

func badThoughTypeSwitch(x any) {
	ch := make(chan int) // want "sending to ch: function can return"
	switch x.(type) {
	case int:
		go func() { ch <- 1 }()
	}
	switch x.(type) {
	case int:
		<-ch
	}
}

func badThoughArithmetic(n int) {
	ch := make(chan int) // want "sending to ch: function can return"
	if n > 3 {
		go func() { ch <- 1 }()
	}
	if n > 2 {
		<-ch
	}
}

// Not both are true, so b is false if a is true.
func badThoughRemainingPart(a, b bool) {
	ch := make(chan int) // want "sending to ch: function can return"
	if a && b {
		return
	}
	if a {
		go func() { ch <- 1 }()
		if b {
			return
		}
		<-ch
	}
}
