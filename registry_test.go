// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gomend

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
)

const modulePath = "github.com/vietnamesekid/gomend"

// registered returns every analyzer, stable or experimental.
func registered() []*analysis.Analyzer {
	return append(All(), Experimental()...)
}

// TestAnalyzersAreValid checks that drivers accept the registered analyzers.
func TestAnalyzersAreValid(t *testing.T) {
	if err := analysis.Validate(registered()); err != nil {
		t.Fatal(err)
	}
}

// TestAnalyzerMetadata checks the naming and documentation conventions that
// every analyzer follows.
func TestAnalyzerMetadata(t *testing.T) {
	validName := regexp.MustCompile(`^[a-z]{1,12}$`)
	seen := make(map[string]bool)
	for _, a := range registered() {
		if !validName.MatchString(a.Name) {
			t.Errorf("analyzer %q: name must be one lowercase word of at most 12 letters", a.Name)
		}
		if seen[a.Name] {
			t.Errorf("analyzer %q is registered more than once", a.Name)
		}
		seen[a.Name] = true
		if strings.TrimSpace(a.Doc) == "" {
			t.Errorf("analyzer %q: Doc is empty", a.Name)
		}
		if a.URL == "" {
			t.Errorf("analyzer %q: URL is empty", a.Name)
		}
		if info, err := os.Stat(filepath.Join("passes", a.Name)); err != nil || !info.IsDir() {
			t.Errorf("analyzer %q: directory passes/%s not found", a.Name, a.Name)
		}
	}
}

// walkGoFiles calls fn for every Go file below root that is part of the
// module's source code.
func walkGoFiles(t *testing.T, root string, fn func(file string) error) {
	t.Helper()
	err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if file != root && (name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(file) != ".go" {
			return nil
		}
		return fn(file)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestImportRules checks that analyzers do not depend on each other.
func TestImportRules(t *testing.T) {
	fset := token.NewFileSet()
	walkGoFiles(t, ".", func(file string) error {
		f, err := parser.ParseFile(fset, file, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		pkg := path.Dir(filepath.ToSlash(file))
		for _, spec := range f.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if reason := forbiddenImport(pkg, imported); reason != "" {
				t.Errorf("%s imports %s: %s", fset.Position(spec.Pos()), imported, reason)
			}
		}
		return nil
	})
}

// forbiddenImport returns why the package in directory pkg, relative to the
// module root, must not import the given path. It returns "" if it may.
func forbiddenImport(pkg, imported string) string {
	target, ok := strings.CutPrefix(imported, modulePath+"/")
	if !ok {
		return ""
	}
	if within(pkg, "passes") && within(target, "passes") && analyzerDir(pkg) != analyzerDir(target) {
		return "an analyzer must not import another analyzer"
	}
	return ""
}

// within reports whether p is dir or a directory below it.
func within(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, dir+"/")
}

// analyzerDir returns the name directly below passes/.
func analyzerDir(p string) string {
	name, _, _ := strings.Cut(strings.TrimPrefix(p, "passes/"), "/")
	return name
}

func TestForbiddenImport(t *testing.T) {
	tests := []struct {
		pkg, target string
		forbidden   bool
	}{
		{".", "passes/chanleak", false},
		{"cmd/gomend", "passes/chanleak", false},
		{"passes/chanleak", "internal/report", false},
		{"passes/chanleak", "passes/chanleak", false}, // external test package
		{"passes/chanleak", "passes/atomicmix", true},
		{"passes/chanleak", "passes/chanleakextra", true},
	}
	for _, tt := range tests {
		got := forbiddenImport(tt.pkg, modulePath+"/"+tt.target)
		if (got != "") != tt.forbidden {
			t.Errorf("forbiddenImport(%q, %q) = %q, want forbidden = %v", tt.pkg, tt.target, got, tt.forbidden)
		}
	}
	if got := forbiddenImport("passes/chanleak", "go/ast"); got != "" {
		t.Errorf("standard library import is forbidden: %s", got)
	}
}

// TestDirectReports checks that analyzers report only through internal/report,
// which makes sure that a fix is attached only where it is allowed.
func TestDirectReports(t *testing.T) {
	// A directory can hold files of more than one package, such as a program
	// that is excluded from the build.
	type pkg struct{ dir, name string }
	packages := make(map[pkg][]*ast.File)
	fset := token.NewFileSet()
	walkGoFiles(t, "passes", func(file string) error {
		if strings.HasSuffix(file, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, file, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		key := pkg{filepath.Dir(file), f.Name.Name}
		packages[key] = append(packages[key], f)
		return nil
	})
	if len(packages) == 0 {
		t.Fatal("no analyzers found")
	}
	for _, files := range packages {
		for _, id := range directReports(fset, files) {
			t.Errorf("%s: do not use %s of analysis.Pass; report through internal/report", fset.Position(id.Pos()), id.Name)
		}
	}
}

const analysisPath = "golang.org/x/tools/go/analysis"

// analysisStub declares the part of the analysis package that directReports
// needs.
const analysisStub = `package analysis

type Pass struct{ Report func(any) }

func (*Pass) Reportf(any, string, ...any)
func (*Pass) ReportRangef(any, string, ...any)
`

// directReports returns the uses of Report, Reportf and ReportRangef of
// [analysis.Pass] in the files of one package, in source order. A use does not
// have to be a call, so storing pass.Report in a variable counts as well.
//
// The check uses types, so that it finds a pass under any name and does not
// confuse it with another type that has a method named Report. To stay fast and
// simple, it resolves no import other than the analysis package, and ignores
// the type errors that follow. It therefore misses a pass whose type is known
// only from another package, such as the result of an imported function.
func directReports(fset *token.FileSet, files []*ast.File) []*ast.Ident {
	conf := types.Config{
		Importer: importerFunc(func(path string) (*types.Package, error) {
			if path != analysisPath {
				return nil, errors.New("not resolved")
			}
			f, err := parser.ParseFile(fset, "analysis.go", analysisStub, parser.SkipObjectResolution)
			if err != nil {
				return nil, err
			}
			return new(types.Config).Check(path, fset, []*ast.File{f}, nil)
		}),
		Error: func(error) {}, // continue after an error
	}
	info := &types.Info{Uses: make(map[*ast.Ident]types.Object)}
	conf.Check("p", fset, files, info)

	var found []*ast.Ident
	for id, obj := range info.Uses {
		if obj.Pkg() == nil || obj.Pkg().Path() != analysisPath {
			continue
		}
		switch id.Name {
		case "Report", "Reportf", "ReportRangef":
			found = append(found, id)
		}
	}
	slices.SortFunc(found, func(a, b *ast.Ident) int { return int(a.Pos() - b.Pos()) })
	return found
}

type importerFunc func(path string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }

func TestDirectReportsCheck(t *testing.T) {
	tests := []struct {
		name string
		body string // of a function with the parameter pass *analysis.Pass
		want string // names found, separated by spaces
	}{
		{"calls", `pass.Report(analysis.Diagnostic{}); pass.Reportf(0, ""); pass.ReportRangef(nil, "")`, "Report Reportf ReportRangef"},
		{"another name", `p := pass; p.Reportf(0, "")`, "Reportf"},
		{"function value", `f := pass.Report; f(analysis.Diagnostic{})`, "Report"},
		{"method expression", `(*analysis.Pass).Reportf(pass, 0, "")`, "Reportf"},
		{"field", `s := struct{ pass *analysis.Pass }{pass}; s.pass.Reportf(0, "")`, "Reportf"},
		{"embedded", `s := struct{ *analysis.Pass }{pass}; s.Reportf(0, "")`, "Reportf"},
		{"argument of an unresolved function", `ast.Inspect(nil, func(n ast.Node) bool { pass.Reportf(n.Pos(), ""); return true })`, "Reportf"},
		{"loop over an unresolved value", `for c := range inspector.New(nil).Root().Preorder() { pass.Reportf(c.Node().Pos(), "") }`, "Reportf"},

		{"reporter", `report.New(pass).Report(report.Problem{})`, ""},
		{"reporter in a variable", `r := report.New(pass); r.Report(report.Problem{})`, ""},
		{"reporter named pass", `{ pass := report.New(pass); pass.Report(report.Problem{}) }`, ""},
		{"local type", `var l local; l.Report(); l.Reportf()`, ""},
		{"other members", `_ = pass.Fset; _ = pass.Files`, ""},
		{"comment and string", `_ = "pass.Report()" // pass.Report()`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := `package p

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/inspector"

	"github.com/vietnamesekid/gomend/internal/report"
)

type local struct{}

func (local) Report()  {}
func (local) Reportf() {}

func run(pass *analysis.Pass) {
	` + tt.body + `
}
`
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, "a.go", src, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, id := range directReports(fset, []*ast.File{f}) {
				names = append(names, id.Name)
			}
			if got := strings.Join(names, " "); got != tt.want {
				t.Errorf("found %q, want %q", got, tt.want)
			}
		})
	}
}
