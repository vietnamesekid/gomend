// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Gomend finds bugs in Go programs and fixes them when the fix is known to be
// safe.
//
// Usage:
//
//	gomend [flags] [packages]
//	gomend fix [flags] [packages]
//	gomend help [analyzer]
//
// The first form prints every problem found. The second applies the safe fixes;
// with the -diff flag, it prints the changes without making them. The third
// lists the analyzers, or describes one of them.
//
// Packages are named as for the go command. Without any, gomend checks the
// package in the current directory.
//
// Gomend runs through go vet and go fix, so it accepts their flags, except -C,
// and returns their exit status. It can also be given to them as a tool. These commands are
// the same as the first two forms:
//
//	go vet -vettool=$(which gomend) [flags] [packages]
//	go fix -fixtool=$(which gomend) [flags] [packages]
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/unitchecker"

	"github.com/vietnamesekid/gomend"
)

func main() {
	os.Exit(run(os.Args[1:], gomend.All()))
}

// run executes the command with the given arguments, not including the program
// name, and returns its exit status.
func run(args []string, analyzers []*analysis.Analyzer) int {
	if isHelp(args) {
		// Main reads os.Args, and only knows the "help" spelling.
		os.Args = append([]string{os.Args[0], "help"}, args[1:]...)
		unitchecker.Main(analyzers...) // does not return
	}
	if isToolCall(args) {
		unitchecker.Main(analyzers...) // does not return
	}
	if len(args) > 0 && args[0] == "fix" {
		return runGo("fix", "-fixtool", args[1:])
	}
	return runGo("vet", "-vettool", args)
}

// isHelp reports whether args ask for help.
func isHelp(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "help", "-h", "-help", "--help":
		return true
	}
	return false
}

// isToolCall reports whether args come from the go command, which runs an
// analysis tool in three ways:
//
//	tool -V=full          to identify the tool's version
//	tool -flags           to list the tool's flags
//	tool [flags] x.cfg    to analyze the package that x.cfg describes
func isToolCall(args []string) bool {
	if len(args) == 0 {
		return false
	}
	return args[0] == "-V=full" || args[0] == "-flags" || strings.HasSuffix(args[len(args)-1], ".cfg")
}

// runGo runs a go subcommand that uses this executable as its analysis tool,
// and returns the exit status.
func runGo(subcommand, toolFlag string, args []string) int {
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "gomend: finding the gomend executable: %v\n", err)
		return 1
	}
	cmd := exec.Command("go", append([]string{subcommand, toolFlag + "=" + exe}, args...)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err = cmd.Run()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		// The status is negative if a signal ended the command.
		return max(exit.ExitCode(), 1)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "gomend: running go %s: %v\n", subcommand, err)
		return 1
	}
	return 0
}
