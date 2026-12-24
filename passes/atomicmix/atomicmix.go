// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package atomicmix

import "golang.org/x/tools/go/analysis"

const doc = `report variables accessed both atomically and directly

A variable that is changed through sync/atomic must not be read or written
directly at the same time. A direct read may see a stale value, and a direct
write may be lost.

This analyzer is under development and does not report any diagnostics yet.`

// Analyzer reports variables accessed both through sync/atomic and directly.
// See the package documentation for details.
var Analyzer = &analysis.Analyzer{
	Name: "atomicmix",
	Doc:  doc,
	URL:  "https://pkg.go.dev/github.com/vietnamesekid/gomend/passes/atomicmix",
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	return nil, nil
}
