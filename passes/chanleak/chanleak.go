// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package chanleak

import (
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/ctrlflow"
	"golang.org/x/tools/go/analysis/passes/inspect"
)

const doc = `report goroutines that may block forever sending on a channel

A goroutine that sends on an unbuffered channel blocks until the value is
received. If the function that started it returns without receiving, the
goroutine never finishes.

This analyzer is under development and does not report any diagnostics yet.`

// Analyzer reports goroutines that may block forever sending on a channel.
// See the package documentation for details.
var Analyzer = &analysis.Analyzer{
	Name:     "chanleak",
	Doc:      doc,
	URL:      "https://pkg.go.dev/github.com/vietnamesekid/gomend/passes/chanleak",
	Requires: []*analysis.Analyzer{inspect.Analyzer, ctrlflow.Analyzer},
	Run:      run,
}

func run(pass *analysis.Pass) (any, error) {
	collect(pass) // nothing is reported about the candidates yet
	return nil, nil
}
