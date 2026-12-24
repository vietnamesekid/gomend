# gomend

gomend finds bugs in Go programs that the compiler and `go vet` do not report, and fixes them when the fix is known to be safe.

> [!WARNING]
> gomend is at an early stage, and there is no release. `chanleak`, its first analyzer for bugs, is not complete: it does not yet understand goroutines that are started in a loop and share a channel, or that send in a loop. It can still report correct code, for example when [two conditions always agree](passes/chanleak/doc.go). It does not suggest or apply any fixes yet.

## The problem

Some Go bugs compile, pass the tests and stay unnoticed until a program has been running for days. This function has one:

```go
func fetch(ctx context.Context) (string, error) {
	ch := make(chan string)
	go func() {
		ch <- slowCall()
	}()

	select {
	case v := <-ch:
		return v, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
```

If `ctx` is canceled first, `fetch` returns and nothing receives from `ch`. The goroutine then blocks on its send forever. Each canceled call leaks one more goroutine, along with the memory it refers to.

The fix is one small change, which gives the channel room for the value:

```go
ch := make(chan string, 1)
```

gomend reports this function. It does not make the change for you yet, but that is the aim.

## Principles

- **Few false positives.** When it is unclear whether code has a bug, gomend stays silent.
- **Safe fixes only.** `go fix` applies a change only when gomend can show that it is safe. Otherwise, gomend explains the problem and leaves the decision to you.
- **Standard tools.** gomend runs through `go vet` and `go fix`, and is built on the [Go analysis framework](https://pkg.go.dev/golang.org/x/tools/go/analysis).

## Analyzers

| Analyzer | Finds | Status |
|---|---|---|
| `chanleak` | Goroutines that may block forever sending on a channel | In development: does not analyze goroutines that send in a loop, or that a loop starts for the same channel |
| `badignore` | `gomend:ignore` comments that have no effect | Working |
| `atomicmix` | Variables accessed both through `sync/atomic` and directly | Planned |
| `subslice` | Small slices that keep a large array in memory | Idea to evaluate |

## Trying it

You need Go 1.26 or later. Build gomend from source:

```bash
git clone https://github.com/vietnamesekid/gomend.git
cd gomend
go install ./cmd/gomend
```

This installs `gomend` in `$(go env GOPATH)/bin`, unless `GOBIN` is set. That directory must be in your `PATH`.

Then, in the module you want to check:

```bash
# Print the problems found
gomend ./...

# Preview the safe fixes (there are none yet)
gomend fix -diff ./...

# Apply the safe fixes (there are none yet)
gomend fix ./...
```

`gomend help` lists the analyzers and flags.

gomend runs through `go vet` and `go fix`. You can also call them yourself, for example in CI:

```bash
go vet -vettool=$(which gomend) ./...
go fix -fixtool=$(which gomend) -diff ./...
```

Both forms run the gomend analyzers instead of the standard ones, so keep running plain `go vet` as well.

## Ignoring a problem

If gomend reports a problem that you do not want to fix, put a comment on the line above it. Name the analyzer and give a reason:

```go
//gomend:ignore chanleak the process exits right after this call
ch := make(chan int)
```

The comment applies to the next line only. You can also put it at the end of a line of code, and then it applies to that line only.

Do not put a space after `//`. The reason is required: without it, the comment has no effect, and `badignore` reports it.

## Contributing

Bug reports, ideas and pull requests are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[BSD-3-Clause](LICENSE)
