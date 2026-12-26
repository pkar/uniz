# Following files, finding entries and batching work

## Follow a log

```sh
uniz tail -n 20 -f log.txt
uniz tail -n 0 -F -s 0.25 app.log worker.log
```

For a named regular file, `-f` keeps the descriptor open even after a rename.
`-F` follows the name, drains the old descriptor before switching and retries
missing files. A replacement is read from the beginning. Both restart from byte
zero if the observed size drops below the read position. As with any polling
implementation, truncation followed by rapid regrowth between polls can go
unnoticed. The default poll interval is one second. Multiple files receive
headers when output switches sources. Stdin alone runs through EOF. Following
is disabled for restricted filesystems.

Both `head` and `tail` accept `-z` (`--zero-terminated`) to count NUL-delimited
records, including the initial selection when following a file. Set
`SliceOptions.ZeroTerminated` to use this behavior in Go.

`uniz.Tail` on a regular file locates the start of a suffix by seeking backward
in blocks. The reader's current offset is the lower bound. Other readers use a
buffer sized to the requested suffix. `uniz.FollowTail` accepts a slice of file
names and `uniz.FollowOptions{Initial: uniz.SliceOptions{Count: 20}, ByName: true}`.
Cancel its context to stop the follow session.

## Search by metadata

```sh
uniz find src -type f -perm -0400 -regex '.*[.]go' -printf '%m %s %P\n'
uniz find -L logs -type f -printf '%T@ %p\0'
uniz find . -user 1000 -group 1000 -perm /0022
```

The default `-P` inspects links themselves. `-L` follows links, retains
dangling links, reports directory cycles and continues with other entries.
`-regex` and `-iregex` match the entire displayed path using Go's regular
expression syntax. `-perm MODE` tests equality, `-perm -MODE` requires all
specified bits, and `-perm /MODE` requires any bit. Modes may be octal or
symbolic. `-user` and `-group` accept names or numeric IDs on Linux and macOS.

`-printf` adds no newline. Its format accepts backslash escapes such as `\n`,
`\t` and `\0`, literal `%%`, and the following directives without field widths.

| Directives | Values |
| --- | --- |
| `%p`, `%P`, `%H` | Displayed path, path relative to starting point, starting point |
| `%f`, `%h`, `%d` | Basename, parent, depth |
| `%s`, `%b`, `%i`, `%n` | Bytes, allocated 512-byte blocks, inode, link count |
| `%y`, `%l`, `%m`, `%M` | File type, symlink target, octal permissions, symbolic mode |
| `%u`, `%U`, `%g`, `%G` | Owner name, UID, group name, GID |
| `%T@`, `%TCHAR` | Modification time in epoch seconds, or one strftime directive |

`uniz.FindEntries` returns structured paths, depths and file metadata. For
streaming, use a compiled `FindExpression` with `WalkEntries` or `Write`.

## Create directories and change metadata

```sh
uniz mkdir -pvm 0750 build/reports
uniz touch -d @1700000000 reference
uniz touch -m -r reference report
uniz touch -a -t 202601011230.15 report
uniz chmod -c --reference=template report
uniz chmod -Rv u+rwX archive
```

`mkdir -m` sets an exact octal mode or a symbolic change applied to 0777
for new leaf directories. Missing parents use the ordinary umask and existing
directories keep their modes. `-v` prints each new directory.

`touch` sets both times by default. Use `-a` or `-m` to set only access or
modification time. Choose one source from `-d` (same grammar as `date -d`),
`-t` (local `[[CC]YY]MMDDhhmm[.ss]`) and `-r` (reference file). Reference
access times require Linux or macOS. `chmod --reference=FILE` copies permission
bits. `chmod -v` reports all successful operations and `-c` only changes.

## Parallel batches and timeouts

```sh
uniz find src -name '*.go' -print0 | uniz xargs -0 -P4 -n20 uniz wc -l
uniz xargs -L2 -s4096 < names.txt
uniz timeout --preserve-status -s INT -k 2 30 program
```

`xargs` dispatches batches during input. `-L` limits nonblank logical lines,
`-n` limits items and `-s` caps argument bytes including the command name and
one NUL per argument. A trailing blank continues a logical line. With `-0`,
each NUL terminates one item and one logical line. `-P` allows concurrent jobs.
`-P0` uses GOMAXPROCS. Output order can vary. Already dispatched jobs finish
before return. Omitting the program selects built-in echo.

`timeout -s` chooses a signal by name or number. `-k` adds a grace period
before KILL. The default status after timeout is 124. `--preserve-status`
uses the child's exit code or 128 plus its terminating signal. Cancellation
by the caller still kills the direct child. Windows terminates immediately.
The runner methods `Xargs` and `Timeout` accept typed options and respect
the runner's environment, execution limits and command restrictions.
