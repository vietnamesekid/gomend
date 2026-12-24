// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"errors"
	"go/ast"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
)

// toolEnv, when set, makes the test binary behave like the gomend command with
// testAnalyzer as its only analyzer. The go command can then run the test
// binary as an analysis tool.
const toolEnv = "GOMEND_TEST_TOOL"

func TestMain(m *testing.M) {
	if os.Getenv(toolEnv) != "" {
		os.Exit(run(os.Args[1:], []*analysis.Analyzer{testAnalyzer}))
	}
	os.Exit(m.Run())
}

// testAnalyzer reports functions by name: fixMe with two alternative fixes, and
// reportMe without a fix.
var testAnalyzer = &analysis.Analyzer{
	Name: "testanalyzer",
	Doc:  "report functions named fixMe and reportMe",
	Run: func(pass *analysis.Pass) (any, error) {
		rename := func(id *ast.Ident, name string) analysis.SuggestedFix {
			return analysis.SuggestedFix{
				Message: "rename to " + name,
				TextEdits: []analysis.TextEdit{
					{Pos: id.Pos(), End: id.End(), NewText: []byte(name)},
				},
			}
		}
		for _, file := range pass.Files {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok {
					continue
				}
				switch fn.Name.Name {
				case "fixMe":
					pass.Report(analysis.Diagnostic{
						Pos:     fn.Name.Pos(),
						Message: "found fixMe",
						SuggestedFixes: []analysis.SuggestedFix{
							rename(fn.Name, "firstFix"),
							rename(fn.Name, "secondFix"),
						},
					})
				case "reportMe":
					pass.Reportf(fn.Name.Pos(), "found reportMe")
				}
			}
		}
		return nil, nil
	},
}

const (
	problemSource = "package p\n\nfunc fixMe() {}\n\nfunc reportMe() {}\n"
	fixedSource   = "package p\n\nfunc firstFix() {}\n\nfunc reportMe() {}\n"
	cleanSource   = "package p\n\nfunc clean() {}\n"
	invalidSource = "package p\n\nvar x int = \"\"\n"
)

// writeModule creates a module with one source file and returns its directory.
func writeModule(t *testing.T, source string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"go.mod": "module example.com/p\n\ngo 1.26.0\n",
		"p.go":   source,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func readSource(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "p.go"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// result is the outcome of a command.
type result struct {
	stdout, stderr string
	code           int
}

// command runs a program in dir, with the test binary set to act as gomend.
func command(t *testing.T, dir, name string, args ...string) result {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		toolEnv+"=1",
		"GOFLAGS=",
		"GOWORK=off",
		// By default, a program built with -race sleeps for a second at exit.
		"GORACE=atexit_sleep_ms=0",
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("%s %q: %v", name, args, err)
	}
	r := result{stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()}
	t.Logf("%s %q: exit status %d\nstdout:\n%s\nstderr:\n%s", filepath.Base(name), args, r.code, r.stdout, r.stderr)
	return r
}

// testTool returns the path of the test binary.
func testTool(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return exe
}

// TestVet checks that both ways to run go vet print every diagnostic, change
// nothing and fail.
func TestVet(t *testing.T) {
	tool := testTool(t)
	tests := []struct {
		name string
		args []string
	}{
		{"go vet", []string{"go", "vet", "-vettool=" + tool, "./..."}},
		{"gomend", []string{tool, "./..."}},
		{"gomend without arguments", []string{tool}},
		{"gomend with a flag", []string{tool, "-testanalyzer", "./..."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeModule(t, problemSource)
			r := command(t, dir, tt.args[0], tt.args[1:]...)
			if r.code != 1 {
				t.Errorf("exit status = %d, want 1", r.code)
			}
			for _, want := range []string{"found fixMe", "found reportMe"} {
				if !strings.Contains(r.stderr, want) {
					t.Errorf("stderr does not contain %q", want)
				}
			}
			if got := readSource(t, dir); got != problemSource {
				t.Errorf("source was changed:\n%s", got)
			}
		})
	}
}

// TestFix checks that both ways to run go fix apply the first fix of a
// diagnostic, and neither change nor mention a diagnostic without a fix.
func TestFix(t *testing.T) {
	tool := testTool(t)
	tests := []struct {
		name string
		args []string
	}{
		{"go fix", []string{"go", "fix", "-fixtool=" + tool, "./..."}},
		{"gomend fix", []string{tool, "fix", "./..."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeModule(t, problemSource)
			r := command(t, dir, tt.args[0], tt.args[1:]...)
			if r.code != 0 {
				t.Errorf("exit status = %d, want 0", r.code)
			}
			if strings.Contains(r.stdout+r.stderr, "found reportMe") {
				t.Error("output mentions the diagnostic without a fix")
			}
			if got := readSource(t, dir); got != fixedSource {
				t.Errorf("source after fix:\n%s\nwant:\n%s", got, fixedSource)
			}
		})
	}
}

// TestFixDiff checks that a preview prints the change without making it.
func TestFixDiff(t *testing.T) {
	dir := writeModule(t, problemSource)
	r := command(t, dir, testTool(t), "fix", "-diff", "./...")
	if !strings.Contains(r.stdout, "+func firstFix() {}") {
		t.Error("stdout does not contain the change")
	}
	if got := readSource(t, dir); got != problemSource {
		t.Errorf("source was changed:\n%s", got)
	}
}

// TestExitStatus checks that gomend returns the exit status of the go command.
func TestExitStatus(t *testing.T) {
	tool := testTool(t)
	tests := []struct {
		name, source string
		args         []string
	}{
		{"clean", cleanSource, []string{"./..."}},
		{"problem", problemSource, []string{"./..."}},
		{"type error", invalidSource, []string{"./..."}},
		{"unknown flag", cleanSource, []string{"-nosuchflag", "./..."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeModule(t, tt.source)
			want := command(t, dir, "go", append([]string{"vet", "-vettool=" + tool}, tt.args...)...)
			got := command(t, dir, tool, tt.args...)
			if got.code != want.code {
				t.Errorf("exit status = %d, want %d as from go vet", got.code, want.code)
			}
		})
	}
}

// TestHelp checks that every form of help lists the analyzers.
func TestHelp(t *testing.T) {
	for _, arg := range []string{"help", "-h", "-help", "--help"} {
		t.Run(arg, func(t *testing.T) {
			r := command(t, t.TempDir(), testTool(t), arg)
			if r.code != 0 {
				t.Errorf("exit status = %d, want 0", r.code)
			}
			if !strings.Contains(r.stdout, testAnalyzer.Name) {
				t.Errorf("stdout does not contain %q", testAnalyzer.Name)
			}
		})
	}
}

// TestGoCommandNotFound checks the error when the go command is missing.
func TestGoCommandNotFound(t *testing.T) {
	cmd := exec.Command(testTool(t), "./...")
	cmd.Env = append(os.Environ(), toolEnv+"=1", "PATH=")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Error("gomend succeeded without the go command")
	}
	if !strings.HasPrefix(string(out), "gomend: ") {
		t.Errorf("output = %q, want an error from gomend", out)
	}
}

// TestBinary builds the real command and runs it on a module without problems.
func TestBinary(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "gomend")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if r := command(t, ".", "go", "build", "-o", exe, "."); r.code != 0 {
		t.Fatal("go build failed")
	}
	if r := command(t, ".", exe, "help"); !strings.Contains(r.stdout, "chanleak") {
		t.Error("help does not list chanleak")
	}
	dir := writeModule(t, cleanSource)
	for _, args := range [][]string{
		{"go", "vet", "-vettool=" + exe, "./..."},
		{"go", "fix", "-fixtool=" + exe, "./..."},
		{exe, "./..."},
		{exe, "fix", "./..."},
	} {
		if r := command(t, dir, args[0], args[1:]...); r.code != 0 {
			t.Errorf("%q: exit status = %d, want 0", args, r.code)
		}
	}
}
