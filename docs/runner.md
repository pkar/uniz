# Embedding uniz

Use `Runner.Run` for one command and `Pipeline` for several. Each stage takes
a command name and its arguments. Pass patterns and filenames literally.
There is no shell expansion, redirection or quoting step.

```go
var out bytes.Buffer
r := uniz.New(uniz.Config{
    FS: fstest.MapFS{
        "events": {Data: []byte("ok\nerror B\nerror A\nerror B\n")},
    },
    Env:            []string{},
    Stdout:         &out,
    AllowCommands:  []string{"grep", "sort", "uniq"},
    Timeout:        5 * time.Second,
    MaxOutputBytes: 1 << 20,
    Pipefail:       true,
})
results, err := r.PipelineResults(ctx,
    []string{"grep", "^error", "events"},
    []string{"sort"},
    []string{"uniq", "-c"},
)
for i, stage := range results {
    log.Printf("stage %d exited %d", i, stage.Code)
}
if err != nil {
    return err
}
fmt.Print(out.String())
```

This prints one occurrence of `error A` and two of `error B`. Import
`testing/fstest` for the in-memory filesystem in this example.

## Status, streaming and cancellation

- `Pipeline` returns the overall error. `PipelineResults` also returns a
  `StageResult{Code, Err}` for each stage in argument order. Invalid runner
  settings, unknown stage names and denied top-level commands fail before
  dispatch. Options are parsed within each stage. Commands can have side
  effects before another stage fails.
- By default the last stage determines the status. `Pipefail` selects the
  rightmost failing stage, including a no-match status from `grep` or a
  closed pipe when an early reader such as `head` stops. Use
  `uniz.ExitCode(err)` for the CLI status.
- Stages run concurrently. An `io.Pipe` between neighbors applies backpressure.
  Each stage retains its own buffering behavior. For example, `diff` and
  `join` hold inputs in memory. `sort` reads all inputs before producing
  output unless merging. A single long record may still require substantial
  memory.
- When a reader finishes early, outstanding stages upstream are canceled.
  For example, `head -1` can stop an idle `tail -f` after receiving one
  line. With `Pipefail`, a canceled producer can determine the overall error.
- A positive `Timeout` sets a deadline for the whole call. Cancellation
  closes internal pipes. Caller-owned streams stay open. A blocked read or
  write on a supplied stream, a filesystem call or work between context
  checks may delay return.
- A positive `MaxOutputBytes` caps final stdout and all stderr combined.
  A write past the limit emits the remaining prefix and cancels the call
  with `uniz.ErrOutputLimit`. Intermediate pipes, files written by commands
  and memory allocations are outside this budget.

## File access and execution

Choose at most one of the following settings.

| Setting | Effect |
| --- | --- |
| `Dir` | Resolve relative host paths and start child processes in this directory without changing the application's working directory. Absolute paths and parent components still work. |
| `Root` | Supply an open `*os.Root` to confine supported file reads, including symlink resolution, to its tree. Keep the root open until all calls finish. |
| `FS` | Supply a trusted read-only `fs.FS` implementation, such as `embed.FS` or `fstest.MapFS`. The filesystem implementation controls symlink behavior. |

With `Root` or `FS`, use slash-separated relative names and `.` for the
root. Supported commands include `ls`, `find`, `stat`, `du`, stream filters,
comparisons, inspection tools, checksums and gzip streams. Unsupported
commands return `uniz.ErrRestrictedFS`. File mutations, external programs,
network commands, following files and disk-backed sorting are disabled.
Use `gzip -c`, `gunzip -c` or `zcat` for named inputs. Sorting stays in
memory and rejects `-o`, `-S` and `-T`.

`AllowCommands` is a list of exact built-in names. Nil allows all commands
available for the chosen filesystem. An empty list allows only help and
version information. Any non-nil list also blocks external program launches,
including through process wrappers. `watch` checks its nested command too.
Use `errors.Is(err, uniz.ErrCommandDenied)` to detect a denial.

`Env` holds `NAME=value` strings for command environment lookups and child
processes. Nil inherits the process environment. Set an empty slice to avoid
exposing inherited values through `env` and `printenv`. The runner copies
both slices at construction. Standard library services such as time zones,
user lookups and the default HTTP transport can use host configuration.
These controls apply to runner calls and do not provide OS process isolation.
Limit commands explicitly when accepting untrusted arguments.

## Structured results and large inputs

Use `List`, `Stat`, `FindEntries`, `DiskUsage`, `DiskFree` and `Mounts` for
file and filesystem metadata. `GrepMatches` calls a visitor with a one-based
record number, text and half-open byte ranges. Returning an error stops
iteration. Package-level functions take their own streams or host paths
and run independently of a runner's settings.

`SortOptions.MemoryLimit` is the approximate byte target for each sorted
run. The typed `Sort` defaults to in-memory sorting. A positive target
enables private temporary files in `TempDir` or the system temporary
directory. The CLI defaults to 64 MiB. Intermediate merges open at most
32 input runs at a time. The target excludes merge buffers and other Go
allocations. For presorted sources, `Merge` keeps a current record from
each input. The CLI equivalent is `sort -m`.
