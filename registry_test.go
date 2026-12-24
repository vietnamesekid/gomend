// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gomend

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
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

// TestImportRules checks that analyzers do not depend on each other.
func TestImportRules(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.WalkDir(".", func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if file != "." && (name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(file) != ".go" {
			return nil
		}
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
	if err != nil {
		t.Fatal(err)
	}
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
