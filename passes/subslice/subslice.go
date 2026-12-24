// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package subslice

import "golang.org/x/tools/go/analysis"

const doc = `report small slices that keep a large array in memory

A slice or substring keeps the whole array it refers to in memory. Storing a
small part of a large value somewhere long-lived keeps all of it.

This analyzer is an experiment. It is under development and does not report any
diagnostics yet.`

// Analyzer reports small slices and substrings that keep a large array in
// memory. See the package documentation for details.
var Analyzer = &analysis.Analyzer{
	Name: "subslice",
	Doc:  doc,
	URL:  "https://pkg.go.dev/github.com/vietnamesekid/gomend/passes/subslice",
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	return nil, nil
}
