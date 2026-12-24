// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package badignore

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func Test(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), Analyzer, "invalid", "valid", "ignored")
}

// TestTrailingSpace checks that white space after the name is not a reason. The
// source is not in testdata, because gofmt removes white space at the end of a
// line.
func TestTrailingSpace(t *testing.T) {
	const want = `/* want "^badignore: gomend:ignore directive for chanleak has no effect: the reason is missing$" */`
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"p/p.go": "package p\n\n" +
			want + " //gomend:ignore chanleak  \n" +
			want + " //gomend:ignore chanleak\t\t\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	analysistest.Run(t, dir, Analyzer, "p")
}
