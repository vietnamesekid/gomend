// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package gomend provides static analyzers that find bugs in Go programs and,
// where a change is known to be safe, suggest a fix.
//
// The analyzers are built on [golang.org/x/tools/go/analysis], so any driver
// for that framework can run them. The gomend command, in cmd/gomend, runs them
// through go vet and go fix.
//
// Each analyzer is a separate package under passes. [All] and [Experimental]
// list them for use by a driver.
package gomend

import (
	"golang.org/x/tools/go/analysis"

	"github.com/vietnamesekid/gomend/passes/atomicmix"
	"github.com/vietnamesekid/gomend/passes/badignore"
	"github.com/vietnamesekid/gomend/passes/chanleak"
	"github.com/vietnamesekid/gomend/passes/subslice"
)

// All returns the analyzers that the gomend command runs.
// Each call returns a new slice, which the caller may modify.
func All() []*analysis.Analyzer {
	return []*analysis.Analyzer{
		badignore.Analyzer,
		chanleak.Analyzer,
	}
}

// Experimental returns analyzers that are still being evaluated and may report
// too many false positives for general use. The gomend command does not run
// them. Each call returns a new slice, which the caller may modify.
func Experimental() []*analysis.Analyzer {
	return []*analysis.Analyzer{
		atomicmix.Analyzer,
		subslice.Analyzer,
	}
}
