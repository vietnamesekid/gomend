// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package badignore

import (
	"golang.org/x/tools/go/analysis"

	"github.com/vietnamesekid/gomend/internal/ignore"
	"github.com/vietnamesekid/gomend/internal/report"
)

const doc = `report gomend:ignore directives that have no effect

A gomend:ignore directive must name an analyzer and give a reason:

	//gomend:ignore chanleak the process exits right after this call

If either is missing, the directive has no effect.`

// Analyzer reports gomend:ignore directives that have no effect.
// See the package documentation for details.
var Analyzer = &analysis.Analyzer{
	Name: "badignore",
	Doc:  doc,
	URL:  "https://pkg.go.dev/github.com/vietnamesekid/gomend/passes/badignore",
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	r := report.New(pass)
	for _, d := range ignore.Parse(pass.Fset, pass.Files).Invalid() {
		// Without a name there is no reason either, because the first word is
		// taken as the name.
		message := "gomend:ignore directive has no effect: the analyzer name and the reason are missing"
		if d.Analyzer != "" {
			message = "gomend:ignore directive for " + d.Analyzer + " has no effect: the reason is missing"
		}
		r.Report(report.Problem{Pos: d.Pos, End: d.End, Message: message})
	}
	return nil, nil
}
