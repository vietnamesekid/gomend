// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package ignore finds the comments that tell gomend to ignore a diagnostic.
//
// Such a comment is a directive that names one analyzer and gives a reason:
//
//	//gomend:ignore chanleak the process exits right after this call
//	ch := make(chan int)
//
// On a line of its own, as above, a directive applies to the next line. After
// code, it applies to that code's line only, so that it cannot hide a problem on
// the line below by accident:
//
//	ch := make(chan int) //gomend:ignore chanleak the process exits right after this call
//
// As with other Go directives, there is no space after the slashes.
//
// The reason is required. A directive without one has no effect, and
// [Directives.Invalid] lists it so that it can be reported. No directive
// applies to every analyzer.
package ignore

import (
	"go/ast"
	"go/token"
	"strings"
)

// A Directive is a single gomend:ignore comment.
type Directive struct {
	Pos, End token.Pos // extent of the comment
	Analyzer string    // name of the analyzer, or "" if missing
	Reason   string    // why the diagnostic is ignored, or "" if missing
}

// Directives holds the ignore directives of a set of files.
type Directives struct {
	fset    *token.FileSet
	ignored map[key]bool
	invalid []Directive
}

// A key identifies a line on which the diagnostics of an analyzer are ignored.
type key struct {
	file     *token.File
	line     int
	analyzer string
}

// Parse returns the ignore directives in files. The files must belong to fset
// and must have been parsed with comments.
func Parse(fset *token.FileSet, files []*ast.File) *Directives {
	d := &Directives{fset: fset, ignored: make(map[key]bool)}
	for _, file := range files {
		var code map[int]bool // computed only for files with directives
		for _, group := range file.Comments {
			for _, comment := range group.List {
				directive, ok := parseComment(comment)
				if !ok {
					continue
				}
				if directive.Analyzer == "" || directive.Reason == "" {
					d.invalid = append(d.invalid, directive)
					continue
				}
				if code == nil {
					code = codeLines(fset, file)
				}
				k := d.key(directive.Analyzer, directive.Pos)
				if !code[k.line] {
					k.line++
				}
				d.ignored[k] = true
			}
		}
	}
	return d
}

// parseComment parses a comment as an ignore directive. It returns false if
// the comment is something else.
func parseComment(comment *ast.Comment) (Directive, bool) {
	parsed, ok := ast.ParseDirective(comment.Slash, comment.Text)
	if !ok || parsed.Tool != "gomend" || parsed.Name != "ignore" {
		return Directive{}, false
	}
	directive := Directive{Pos: comment.Pos(), End: comment.End(), Analyzer: parsed.Args}
	if i := strings.IndexAny(parsed.Args, " \t"); i >= 0 {
		directive.Analyzer = parsed.Args[:i]
		directive.Reason = strings.TrimSpace(parsed.Args[i:])
	}
	return directive, true
}

// Ignored reports whether a diagnostic of the named analyzer at pos is ignored.
func (d *Directives) Ignored(analyzer string, pos token.Pos) bool {
	return pos.IsValid() && d.ignored[d.key(analyzer, pos)]
}

// Invalid returns the directives that have no effect because the name of the
// analyzer or the reason is missing. They are in the order of the files given
// to [Parse], and in source order within each file.
func (d *Directives) Invalid() []Directive {
	return d.invalid
}

// key returns the key for the line that contains pos. It does not take //line
// comments into account, because they can give adjacent lines unrelated numbers.
func (d *Directives) key(analyzer string, pos token.Pos) key {
	return key{
		file:     d.fset.File(pos),
		line:     line(d.fset, pos),
		analyzer: analyzer,
	}
}

// codeLines returns the lines of file on which a syntax node other than a
// comment starts or ends. In formatted code, these are the lines with code,
// except for lines inside a multiline string.
func codeLines(fset *token.FileSet, file *ast.File) map[int]bool {
	lines := make(map[int]bool)
	ast.Inspect(file, func(n ast.Node) bool {
		switch n.(type) {
		case nil, *ast.Comment, *ast.CommentGroup:
			return false
		}
		if n.Pos() < n.End() {
			lines[line(fset, n.Pos())] = true
			lines[line(fset, n.End()-1)] = true
		}
		return true
	})
	return lines
}

// line returns the line of pos in the file itself.
func line(fset *token.FileSet, pos token.Pos) int {
	return fset.PositionFor(pos, false).Line
}
