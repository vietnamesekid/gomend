// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ignore

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"
)

// parse returns the directives in a file with the given source, and a function
// that returns the position of the first occurrence of a string in it.
func parse(t *testing.T, src string) (*Directives, func(string) token.Pos) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "a.go", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	find := func(s string) token.Pos {
		t.Helper()
		i := strings.Index(src, s)
		if i < 0 {
			t.Fatalf("source does not contain %q", s)
		}
		return f.FileStart + token.Pos(i)
	}
	return Parse(fset, []*ast.File{f}), find
}

// TestIgnored checks whether a diagnostic of chanleak at the variable named
// target is ignored.
func TestIgnored(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want bool
	}{
		{"same line", "var target int //gomend:ignore chanleak a reason", true},
		{"previous line", "//gomend:ignore chanleak a reason\nvar target int", true},
		{"previous line, after another comment", "/* comment */ //gomend:ignore chanleak a reason\nvar target int", true},
		{"previous line, indented", "func f() {\n\t//gomend:ignore chanleak a reason\n\tvar target int\n}", true},
		{"with a directive for another analyzer above", "//gomend:ignore atomicmix a reason\nvar target int //gomend:ignore chanleak a reason", true},
		{"end of a doc comment", "// target is a variable.\n//\n//gomend:ignore chanleak a reason\nvar target int", true},
		{"separated by a tab", "//gomend:ignore\tchanleak\ta reason\nvar target int", true},
		{"a line directive in between", "//gomend:ignore chanleak a reason\n/*line b.go:100*/ var target int", true},

		{"no directive", "var target int", false},
		{"two lines above", "//gomend:ignore chanleak a reason\n\nvar target int", false},
		{"previous line, after a declaration", "var x int //gomend:ignore chanleak a reason\nvar target int", false},
		{"previous line, after an opening brace", "func f() { //gomend:ignore chanleak a reason\n\tvar target int\n}", false},
		{"previous line, after a closing brace", "func f() {\n} //gomend:ignore chanleak a reason\nvar target int", false},
		{"previous line, after a closing parenthesis", "var (\n\tx int\n) //gomend:ignore chanleak a reason\nvar target int", false},
		{"previous line, after a multiline string", "var x = `\n` //gomend:ignore chanleak a reason\nvar target int", false},
		{"next line", "var target int\n//gomend:ignore chanleak a reason", false},
		{"another analyzer", "//gomend:ignore atomicmix a reason\nvar target int", false},
		{"prefix of the name", "//gomend:ignore chan a reason\nvar target int", false},
		{"list of names", "//gomend:ignore atomicmix,chanleak a reason\nvar target int", false},
		{"no reason", "//gomend:ignore chanleak\nvar target int", false},
		{"no reason, trailing space", "//gomend:ignore chanleak  \nvar target int", false},
		{"no name", "//gomend:ignore\nvar target int", false},
		{"space before the directive", "// gomend:ignore chanleak a reason\nvar target int", false},
		{"block comment", "/*gomend:ignore chanleak a reason*/\nvar target int", false},
		{"another directive", "//gomend:ignored chanleak a reason\nvar target int", false},
		{"another tool", "//other:ignore chanleak a reason\nvar target int", false},
		{"in a string", "var target = \"//gomend:ignore chanleak a reason\"", false},
		{"in a raw string", "var x = `\n//gomend:ignore chanleak a reason`; var target int", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, find := parse(t, "package p\n\n"+tt.src+"\n")
			// The name also occurs in a comment, so look for the declaration.
			pos := find("var target") + token.Pos(len("var "))
			if got := d.Ignored("chanleak", pos); got != tt.want {
				t.Errorf("Ignored = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestIgnoredOtherFile checks that a directive has no effect on the same line
// of another file.
func TestIgnoredOtherFile(t *testing.T) {
	fset := token.NewFileSet()
	var files []*ast.File
	for name, src := range map[string]string{
		"a.go": "package p\n\nvar a int //gomend:ignore chanleak a reason\n",
		"b.go": "package p\n\nvar b int\n",
	} {
		f, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	d := Parse(fset, files)
	for _, f := range files {
		name := fset.File(f.FileStart).Name()
		if got, want := d.Ignored("chanleak", f.Decls[0].Pos()), name == "a.go"; got != want {
			t.Errorf("%s: Ignored = %v, want %v", name, got, want)
		}
	}
}

// TestIgnoredInvalidPosition checks that an unknown position is not ignored.
func TestIgnoredInvalidPosition(t *testing.T) {
	d, _ := parse(t, "package p //gomend:ignore chanleak a reason\n")
	if d.Ignored("chanleak", token.NoPos) {
		t.Error("Ignored(NoPos) = true, want false")
	}
}

// TestInvalid checks that directives without a name or a reason are listed in
// source order, and that others are not.
func TestInvalid(t *testing.T) {
	d, find := parse(t, `package p

//gomend:ignore chanleak
var a int

//gomend:ignore chanleak a reason
var b int

var c int //gomend:ignore

// gomend:ignore
var d int
`)
	want := []Directive{
		{Pos: find("//gomend:ignore chanleak\n"), End: find("\nvar a"), Analyzer: "chanleak"},
		{Pos: find("//gomend:ignore\n"), End: find("\n\n// gomend")},
	}
	if got := d.Invalid(); !slices.Equal(got, want) {
		t.Errorf("Invalid() = %+v, want %+v", got, want)
	}
}
