// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package badignore defines an Analyzer that reports gomend:ignore directives
// that have no effect.
//
// # Analyzer badignore
//
// badignore: report gomend:ignore directives that have no effect
//
// A gomend:ignore directive tells gomend not to report a problem on one line. It
// must name an analyzer and give a reason. If either is missing, the directive
// has no effect, and the problem is still reported.
//
// For example, this directive has no effect, because it does not say why the
// problem can be ignored:
//
//	//gomend:ignore chanleak
//	ch := make(chan int)
//
// With a reason, it is correct:
//
//	//gomend:ignore chanleak the process exits right after this call
//	ch := make(chan int)
//
// The analyzer does not check that the name is that of an existing analyzer.
//
// It does not report a comment with a space after the slashes, as in
// "// gomend:ignore". As with other Go directives, that is an ordinary comment.
package badignore
