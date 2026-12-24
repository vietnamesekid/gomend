// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package chanleak

import (
	"fmt"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/ctrlflow"
	"golang.org/x/tools/go/analysis/passes/inspect"

	"github.com/vietnamesekid/gomend/internal/report"
)

const doc = `report goroutines that may block forever sending on a channel

A goroutine that sends on an unbuffered channel blocks until the value is
received. If the function that started it returns without receiving, the
goroutine never finishes.

This analyzer reports a channel that is created by make(chan T), and used by one
goroutine that sends one value, if the function can return before it receives
the value.`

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
	r := report.New(pass)
	for _, cand := range collect(pass) {
		l := findLeak(pass.TypesInfo, cand)
		if l == nil {
			continue
		}
		reason := "the channel can be replaced by a new one without receiving"
		related := []analysis.RelatedInformation{{
			Pos:     l.send.Pos(),
			End:     l.send.End(),
			Message: "the goroutine blocks here",
		}}
		if l.ret.IsValid() {
			reason = fmt.Sprintf("function can return at line %d without receiving", pass.Fset.Position(l.ret).Line)
			related = append(related, analysis.RelatedInformation{
				Pos:     l.ret,
				Message: "the function returns here",
			})
		}
		r.Report(report.Problem{
			Pos:     cand.make.Pos(),
			End:     cand.make.End(),
			Message: fmt.Sprintf("goroutine may block forever sending to %s: %s", cand.ch.Name(), reason),
			Related: related,
		})
	}
	return nil, nil
}
