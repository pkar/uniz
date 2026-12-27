# Go library

Import **only `github.com/pkar/uniz`** for command dispatch and typed operations. Commands run inside your binary. Process wrappers such as `timeout` can launch programs explicitly supplied by the caller. See [runner options](runner.md) for restricted runs and per-stage results.

```go
package main

import (
    "context"
    "log"
    "os"

    "github.com/pkar/uniz"
)

func main() {
    ctx := context.Background()
    runner := uniz.New(uniz.Config{Stdout: os.Stdout})
    if err := runner.Run(ctx, []string{"ls", "-A", "."}); err != nil {
        log.Fatal(err)
    }

    if err := runner.Pipeline(ctx,
        []string{"grep", "-h", "^func ", "uniz.go", "filters.go"},
        []string{"sort", "-u"},
        []string{"wc", "-l"},
    ); err != nil {
        log.Fatal(err)
    }

    entries, err := uniz.List(ctx, ".", uniz.ListOptions{SortTime: true})
    for _, entry := range entries {
        log.Printf("%s: %d bytes", entry.Name, entry.Info.Size())
    }
    // Partial results may accompany an error.
    if err != nil {
        log.Fatal(err)
    }
}
```

`Runner.Run` returns errors without printing diagnostics or exiting. Use `errors.Is`/`errors.As` to inspect filesystem errors, cancellation, or `*uniz.UsageError`. `uniz.ExitCode(err)` maps an error to a CLI exit code. The standalone executable prints the returned error once and exits with that code.

Nil streams mean empty input and discarded output, not implicit process-global streams. `cat` and `wc` use `Config.Stdin` when no files are given or an operand is `-`. `Config.Stderr` receives child stderr, `xargs -t` traces and `time` timings. A zero-value `Runner` is usable. Concurrent calls require concurrency-safe streams. Pass a non-nil context; cancellation is cooperative between operations and cannot interrupt an in-flight filesystem call or stream write.

`uniz.List` returns `[]uniz.Entry` with lstat-style `Info`, a `Path`, and a `LinkTarget` for symbolic links. `ListOptions{Recursive: true, SortSize: true}` lists each directory largest first, followed by its descendants in depth-first order. `Long`, `Human` and `SI` affect only CLI rendering.

Additional typed operations use the same import:

```go
n, err := uniz.Cat(ctx, destinationWriter, sourceReader)
n, err = uniz.CatWithOptions(ctx, destinationWriter, sourceReader, uniz.CatOptions{NumberNonblank: true})
counts, err := uniz.Count(ctx, sourceReader)
// counts.Lines, counts.Words, counts.Bytes, counts.Chars
path, err := uniz.WorkingDirectory(ctx, uniz.DirectoryOptions{Physical: true})
```

These snippets illustrate separate calls; each error should be handled. `Cat` and `Count` accept non-nil streams, leave them open, and return partial progress on failure. They check cancellation between reads/writes but cannot interrupt a blocked stream operation. Set `Config.Dir` to run commands relative to a specific directory without changing process state. Package-level typed functions use the process working directory for relative paths.

Path and creation APIs are also available through the root package:

```go
name := uniz.BaseName("/some/path/report.txt", ".txt") // report
parent := uniz.DirName("/some/path/report.txt")       // /some/path
err := uniz.MakeDirectory(ctx, "parent/child", uniz.MakeDirectoryOptions{
    Parents: true,
})
```

Every command also has a typed function in the root package. `Head`, `Tail`, `Sort`, `SortLines`, `ReadLines`, `Uniq`, `Seq`, `Sequence` (an `iter.Seq[int64]`), and `Yes` work on readers and writers. `Touch`, `Remove`, `RemoveDirectory`, `Copy`, `Move`, `Link`, `RealPath`, and `ReadLink` work on paths:

```go
err := uniz.Copy(ctx, "src", "dst", uniz.CopyOptions{Recursive: true, Preserve: true})
if errors.Is(err, uniz.ErrIntoItself) { /* ... */ }
sorted := uniz.SortLines(lines, uniz.SortOptions{Numeric: true, Reverse: true})
key, err := uniz.ParseSortKey("2,2nr")
pos, err := uniz.CheckSort(ctx, file, uniz.SortOptions{Separator: ",", Keys: []uniz.SortKey{key}})
err = uniz.Head(ctx, dst, src, uniz.SliceOptions{ExcludeLast: true, Count: 2})
for n := range uniz.Sequence(1, 2, 9) { fmt.Println(n) }
```

The typed file functions take an exact destination. Unlike the `cp`, `mv`, and `ln` commands, they never put a source inside an existing directory. A command that exits with a specific status returns `*uniz.ExitError`, and `uniz.ExitCode` maps it to that status. When its `Err` field is nil (`false`, `test`, `grep` without a match), there is nothing to print.

The newer commands have typed functions too: `Cut`, `Translate`, `Paste`, `NumberLines`, `ReverseLines`, `ReverseCharacters`, `Fold`, `Checksum`, `CRC`, `Base64Encode`, `Base64Decode`, `Printf`, `Strftime`, `ParseDate`, `Test`, `CompilePattern` with `Grep`, `FindPaths`, `ParseMode` with `Chmod`, `MakeTemp`, `ParseSize` with `Truncate`, `Unlink`, and `Uname`:

```go
sum, err := uniz.Checksum(ctx, uniz.SHA256, file)
m, err := uniz.CompilePattern([]string{`^func `}, uniz.PatternOptions{Syntax: uniz.ExtendedRegexp})
n, err := uniz.Grep(ctx, os.Stdout, file, m, uniz.GrepOptions{LineNumbers: true, BeforeContext: 2, AfterContext: 2})
paths, err := uniz.FindPaths(ctx, []string{"."}, []string{"-name", "*.go", "-type", "f"})
change, err := uniz.ParseMode("go-w")
err = uniz.Chmod(ctx, "dir", change, uniz.ChmodOptions{Recursive: true})
```

The root `uniz` package is the public API for the Unix command suite. Implementations live under `internal/` (for example `internal/text`, `internal/search`, and `internal/fileops`); argument handling lives in `internal/cli`. `cmd/uniz` uses the same public API as an embedding application. Future commands and typed operations will be added through this single import.
