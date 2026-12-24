# Contributing to gomend

Thank you for helping to improve gomend. For anything larger than a small fix, please open an issue first so that we can agree on the approach.

## Reporting a problem

Open an issue with the smallest piece of Go code that shows the problem, the output you got and the output you expected. Reports of false positives, where gomend complains about correct code, are especially useful.

## Repository layout

| Path | Contents |
|---|---|
| `registry.go` | The list of analyzers |
| `cmd/gomend` | The `gomend` command. It contains no analysis logic |
| `passes/<name>` | One analyzer per package |
| `internal` | Packages that the analyzers share |

An analyzer must not import another analyzer.

## Making a change

1. Add a test that fails without your change.
2. Keep the pull request to one topic.
3. When it is unclear whether code has a bug, the analyzer should stay silent. A missed problem is better than a false report.

Run these checks before you open a pull request. They need Go 1.26 or later:

```bash
test -z "$(gofmt -l .)"
go mod tidy -diff
go vet ./...
go test -race ./...
```

## Code conventions

gomend follows [Effective Go](https://go.dev/doc/effective_go), [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments) and [Go Doc Comments](https://go.dev/doc/comment).

Every Go file starts with this header, followed by a blank line. Use the year in which the file is created:

```go
// Copyright 2026 The gomend Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.
```

Each package has one package comment, in one file only:

| Package | File | The comment starts with |
|---|---|---|
| Analyzer | `doc.go` | `Package <name> defines an Analyzer that ...` |
| Command | `main.go` | The capitalized command name, followed by its usage |
| Other | The main file of the package | `Package <name> ...` |

Every exported name has a doc comment that starts with that name. Comments explain behavior and reasons, not what the code already says.

Constants use MixedCaps like all other names, never `ALL_CAPS`. Constants that belong together share a prefix or a suffix, as in `maxSequences` and `maxSends`.

## Adding an analyzer

1. Create `passes/<name>`. The name is one lowercase word of at most 12 letters, and is the same for the directory, the package and the analyzer.
2. In `doc.go`, write a section headed `# Analyzer <name>` that explains the problem and shows code with the bug and code without it.
3. In `<name>.go`, declare the `Analyzer` variable, and set its `Name`, `Doc`, `URL` and `Run` fields. Report problems only through `internal/report`, whose documentation explains when a fix may be attached.
4. Add tests with [`analysistest`](https://pkg.go.dev/golang.org/x/tools/go/analysis/analysistest), and put the example code in `passes/<name>/testdata`. Cover code that must be reported and similar code that must not.
5. Add it to `Experimental` in `registry.go`. It moves to `All` when it has proved reliable on real code.

## Dependencies

The only direct dependency is `golang.org/x/tools`. Please ask before adding another one.

## License

By contributing, you agree that your work is released under the project's [BSD-3-Clause license](LICENSE).
