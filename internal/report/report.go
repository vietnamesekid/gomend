// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package report is the only way in which gomend's analyzers report problems.
//
// The go fix command applies the first fix of every diagnostic without asking,
// so attaching a fix is the same as declaring it safe. To keep that from
// happening by accident, an analyzer does not build diagnostics itself. It
// chooses one of three tiers, and this package decides whether a fix is
// attached:
//
//   - [Reporter.Safe] is for a problem with a fix that is proven correct from
//     the code of the package alone. The fix must compile, remove the problem
//     and change nothing else about the program's behavior. It is attached.
//   - [Reporter.Suggest] is for a problem with a likely fix that a person must
//     check. The message describes it, but it is attached only if the user
//     asks for that with the analyzer's suggest flag.
//   - [Reporter.Report] is for a problem whose fix depends on what the author
//     intended. It has neither a suggestion nor a fix.
//
// When in doubt between two tiers, use the later one.
//
// A generated file is never edited, because the change would be lost when the
// file is generated again. If a fix that is passed to Safe cannot be attached
// for this or another reason, the diagnostic is in the suggest tier instead.
//
// Every message is a single line that starts with the name of the analyzer.
// The category of a diagnostic is its tier: safe, suggest or report. A
// diagnostic that a gomend:ignore directive applies to is dropped.
//
// An analyzer that uses Suggest declares the flag, and creates a [Reporter] in
// each pass:
//
//	var Analyzer = &analysis.Analyzer{
//		Name:  "chanleak",
//		Flags: report.SuggestFlag(),
//		Run:   run,
//		// ...
//	}
//
//	func run(pass *analysis.Pass) (any, error) {
//		r := report.New(pass)
//		// For each call to make that has a problem:
//		p := report.Problem{
//			Pos:     call.Pos(),
//			End:     call.End(),
//			Message: "goroutine may block forever sending to ch",
//		}
//		edits := []analysis.TextEdit{{Pos: call.Rparen, End: call.Rparen, NewText: []byte(", 1")}}
//		switch {
//		case proven:
//			r.Safe(p, "consider make(chan int, 1)", edits)
//		case likely:
//			r.Suggest(p, "consider make(chan int, 1)", edits)
//		default:
//			r.Report(p)
//		}
//		return nil, nil
//	}
package report

import (
	"flag"
	"go/ast"
	"go/token"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/vietnamesekid/gomend/internal/ignore"
)

// The tiers, which are also the categories of the diagnostics.
const (
	tierSafe    = "safe"
	tierSuggest = "suggest"
	tierReport  = "report"
)

// suggestFlag is the name of the flag that [SuggestFlag] defines.
const suggestFlag = "suggest"

// SuggestFlag returns a value for the Flags field of an analyzer that calls
// [Reporter.Suggest]. It defines the boolean flag suggest, which is off by
// default and attaches the fixes of that tier. Each call returns a new flag
// set, so the flag of one analyzer does not affect another.
func SuggestFlag() flag.FlagSet {
	var flags flag.FlagSet
	flags.Bool(suggestFlag, false, "also offer fixes that may be wrong; review every change they make")
	return flags
}

// A Problem describes what is wrong at one place in the code.
type Problem struct {
	Pos, End token.Pos // the code to change; End is optional
	Message  string    // what can go wrong, without the name of the analyzer
	Related  []analysis.RelatedInformation
}

// A Reporter reports the problems that one analyzer finds in one package.
type Reporter struct {
	pass     *analysis.Pass
	ignored  *ignore.Directives
	editable map[*token.File]bool // files of the package that are not generated
	suggest  bool                 // whether the suggest flag is on
}

// New returns a Reporter for the analyzer and the package of pass.
func New(pass *analysis.Pass) *Reporter {
	r := &Reporter{
		pass:     pass,
		ignored:  ignore.Parse(pass.Fset, pass.Files),
		editable: make(map[*token.File]bool),
	}
	for _, file := range pass.Files {
		if !ast.IsGenerated(file) {
			r.editable[pass.Fset.File(file.FileStart)] = true
		}
	}
	if f := pass.Analyzer.Flags.Lookup(suggestFlag); f != nil {
		r.suggest = f.Value.String() == "true"
	}
	return r
}

// Safe reports a problem with a fix that is proven correct. The suggestion
// describes the fix, and the edits make it. The edits must not overlap.
//
// The diagnostic is in the suggest tier and has no fix if there are no edits,
// if the suggestion is blank, or if the problem or an edit is in a generated
// file or outside the package.
func (r *Reporter) Safe(p Problem, suggestion string, edits []analysis.TextEdit) {
	if r.fixable(p, suggestion, edits) {
		r.report(tierSafe, p, suggestion, edits)
	} else {
		r.report(tierSuggest, p, suggestion, nil)
	}
}

// Suggest reports a problem with a likely fix that a person must check. The
// arguments are those of [Reporter.Safe].
//
// The diagnostic has a fix only if the analyzer's suggest flag is on and Safe
// would attach the fix as well.
func (r *Reporter) Suggest(p Problem, suggestion string, edits []analysis.TextEdit) {
	if !r.suggest || !r.fixable(p, suggestion, edits) {
		edits = nil
	}
	r.report(tierSuggest, p, suggestion, edits)
}

// Report reports a problem whose fix depends on what the author intended.
func (r *Reporter) Report(p Problem) {
	r.report(tierReport, p, "", nil)
}

// fixable reports whether the edits may be attached to a diagnostic for p.
func (r *Reporter) fixable(p Problem, suggestion string, edits []analysis.TextEdit) bool {
	if len(edits) == 0 || oneLine(suggestion) == "" || !r.inEditableFile(p.Pos) {
		return false
	}
	for _, edit := range edits {
		if !r.inEditableFile(edit.Pos) {
			return false
		}
	}
	return true
}

// inEditableFile reports whether pos is in a file of the package that is not
// generated.
func (r *Reporter) inEditableFile(pos token.Pos) bool {
	return r.editable[r.pass.Fset.File(pos)]
}

// report reports p unless it is ignored. It attaches a fix if there are edits.
func (r *Reporter) report(tier string, p Problem, suggestion string, edits []analysis.TextEdit) {
	if r.ignored.Ignored(r.pass.Analyzer.Name, p.Pos) {
		return
	}
	d := analysis.Diagnostic{
		Pos:      p.Pos,
		End:      p.End,
		Category: tier,
		Message:  r.pass.Analyzer.Name + ": " + oneLine(p.Message),
		URL:      r.pass.Analyzer.URL,
		Related:  p.Related,
	}
	suggestion = oneLine(suggestion)
	if suggestion != "" {
		d.Message += "; " + suggestion
	}
	if len(edits) > 0 {
		d.SuggestedFixes = []analysis.SuggestedFix{{Message: suggestion, TextEdits: edits}}
	}
	r.pass.Report(d)
}

// oneLine returns s on one line, with every run of white space replaced by a
// single space. Source code that is quoted in a message can span lines.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
