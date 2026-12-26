# uniz

Unix-style utilities written in Go for the command line and a single library import. The 118 command names share the same implementation. The module uses only the Go standard library. Run `uniz --help` for the full list and `uniz COMMAND --help` for options, including supported long forms.

| Task | Examples | Guide |
| --- | --- | --- |
| Compare files, edit streams, inspect binaries | `diff -u`, `cmp`, `sed`, `tree`, `file`, `xxd` | [Comparison and inspection](docs/inspect.md) |
| Compress, list and extract | `gzip`, `gunzip`, `zcat`, `tar`, `zip`, `unzip` | [Archive formats and overwrite rules](docs/archives.md) |
| Follow logs, find files, batch jobs | `tail -F`, `find -printf`, `xargs -P`, `timeout -s` | [Files and processes](docs/advanced.md) |
| Query data and fetch resources | `json`, `csv`, `dig`, `http`, `wget`, `watch` | [Data, network and utilities](docs/extras.md) |
| Embed a pipeline | `PipelineResults`, `Config.Root`, `GrepMatches` | [Runner options and limits](docs/runner.md) |

See [COMMANDS.md](COMMANDS.md) for coverage and remaining differences from other implementations.

## Install a release

Each tagged release on [GitHub](https://github.com/pkar/uniz/releases) ships `uniz-linux-amd64`, `uniz-linux-arm64`, `uniz-darwin-arm64`, and `uniz-darwin-amd64` along with a `checksums.txt` of their SHA-256 sums. `install.sh` downloads the binary for your platform from the latest release, checks it against that release's `checksums.txt`, and installs it into `~/.local/bin` (set `UNIZ_INSTALL_DIR` to change this). If there is no prebuilt binary for your platform and Go is installed, it builds the same tag from source. It needs `curl`, not sudo. The checksums catch corrupted downloads, but they aren't a signature: they come from the same place as the binaries.

```sh
curl -fsSL -o install.sh https://raw.githubusercontent.com/pkar/uniz/main/install.sh
less install.sh
sh install.sh
```

Or use the Go toolchain: `go install github.com/pkar/uniz/cmd/uniz@latest` (this sets `uniz --version` to `dev`).

To cut a release, push a `v*` tag, e.g. `git tag v0.1.0 && git push origin v0.1.0`. The release workflow runs the tests on Linux and macOS, cross-builds the four binaries with `CGO_ENABLED=0`, and publishes them with generated notes.

## Build and run

Requires Go 1.26 or newer.

```sh
make build
./bin/uniz ls
./bin/uniz ls -al .
./bin/uniz ls -lRS --si internal
./bin/uniz ls -- -filename
make install                     # installs to ~/.local/bin
make install BINDIR=/your/bin    # choose a different directory
```

Add the installation directory to your `PATH`. `PREFIX` selects `PREFIX/bin`; `BINDIR` takes precedence. `DESTDIR` supports staged installation. Use `make build VERSION=0.1.0` to set `uniz --version` (default: `dev`). Run `make` for target help and `make check` for formatting checks, vet, and tests.

## `uniz ls`

```
uniz ls [-aACdFghilnoprRStx1] [-w WIDTH] [--si] [--full] [--color[=WHEN]] [--] [paths...]
```

| Flag | Behavior |
| --- | --- |
| `-a` | Include hidden entries, including `.` and `..` |
| `-A` | Include hidden entries, except `.` and `..` |
| `-l` | Show mode, byte size, local modification time, and symlink target |
| `--full`, `-n` | Add link count, owner and group to long listings. Use `-n` for numeric IDs. |
| `-g`, `-o` | Omit owner or group, respectively, in a full listing |
| `-i`, `-F`, `-p` | Show inode numbers, mark file types, or mark directories with a slash |
| `-C`, `-x`, `-w WIDTH` | Fill columns down or across using WIDTH, `COLUMNS` or 80 |
| `--color[=WHEN]` | Color names always, automatically on a terminal (`auto`), or never |
| `-h` | With `-l`, show sizes like `1.1K` and `15M` (powers of 1024, rounded up) |
| `--si` | With `-l`, use powers of 1000, e.g. `1.1k` |
| `-d` | List directories themselves rather than their contents |
| `-r` | Reverse the selected order |
| `-R` | List subdirectories depth first, with a header for each directory |
| `-S` | Sort largest first, breaking size ties by name |
| `-t` | Sort newest first, breaking timestamp ties by name |
| `-1` | One entry per line (already the default) |
| `--` | Treat all following arguments as paths |

Short flags can be combined and placed before or after paths. With no paths, `ls` lists the current directory. Explicit hidden files are always listed. `-a` takes precedence over `-A`. Multiple operands are handled in argument order; directory listings have headers. Filesystem errors are reported on stderr while remaining operands are processed.

`-d` disables recursion. The last of `-S` and `-t` wins, as does the last of `-h` and `--si`. Names sort lexically. Symlinks are listed without descending into their targets, even with a trailing slash. Plain `-l` keeps its compact layout. Use `--full` for owner, group and link count. Names containing control characters or invalid UTF-8 are Go-quoted for terminal safety. For machine-readable paths, use `find -print0`.

Exit codes: `0` success, `1` filesystem/output failure, `2` invalid usage. Use `uniz --help` or `uniz ls --help` for help.

## More commands

```sh
uniz cat file.txt another.txt    # concatenate files unchanged
uniz cat file.txt -              # then read stdin
uniz cat -bsET notes.txt         # number nonempty lines, squeeze blanks, show ends and tabs
uniz wc file.txt another.txt     # lines, words, bytes, and a total
uniz wc -lwcm file.txt           # include Unicode character count
uniz wc -c                      # count stdin bytes
uniz pwd                        # logical working-directory path
uniz pwd -P                     # resolve symbolic links
```

- **`cat [-nbsveEtTA] [--] [files...]`** streams bytes unchanged by default. No operands or `-` reads stdin. All operands form one continuous stream. `-n` numbers lines, `-b` numbers only nonempty lines and overrides `-n`, and `-s` collapses runs of empty lines before numbering. `-v` shows nonprinting bytes in caret and `M-` notation except tabs and newlines. `-T` shows tabs as `^I` and `-E` marks line endings with `$` (`^M$` for CRLF). `-A`, `-e`, and `-t` combine `-vET`, `-vE`, and `-vT` respectively.
- **`wc [-lwcm] [--] [files...]`** supports newline (`-l`), word (`-w`), byte (`-c`), and Unicode character (`-m`) counts. Default output is lines, words, bytes; selected fields always appear in lines/words/bytes/chars order, separated by single spaces rather than GNU/BSD column padding. Multiple operands add a total. Explicit operands get filename labels; implicit stdin does not. Lines count newline bytes, so an unterminated last line is not counted. Words use Unicode whitespace regardless of locale. Invalid UTF-8 bytes each count as one character. Maximum-line-length and other GNU extensions are not supported.
- **`pwd [-L|-P]`** prints the process working directory; `-L` is the default and preserves a valid logical `PWD`. `-P` resolves symlinks. The last flag wins. It never changes the caller's working directory.

Use `--help` with any command. `cat` and `wc` continue after input errors, return a joined error, and stop on output failure. `wc` includes partial counts from read failures in its output and totals; files that cannot be opened are skipped. Counts use bounded-memory streaming, with no line-size limit. Filenames in `wc` labels are emitted verbatim; do not use them as a machine-readable or terminal-safe format for untrusted names.

## Path commands and directory creation

```sh
uniz basename /some/path/report.txt .txt   # report
uniz basename -s .go src/a.go src/b.go    # a and b on separate lines
uniz dirname /some/path/report.txt        # /some/path
uniz dirname a/b c/d                     # one result per operand
uniz mkdir new-directory
uniz mkdir -p parent/child another/path
uniz mkdir -- -directory-name
```

- **`basename [-z] [--] name [suffix]`** strips trailing slashes and directory components, then an optional suffix unless it matches the whole basename. Use `-a` for multiple names or `-s SUFFIX` to strip a common suffix (implies `-a`).
- **`dirname [-z] [--] names...`** prints the directory portion of each name. A name without a directory component yields `.`.
- Both path commands use Unix `/` separators regardless of host platform, preserve `.` and `..` components, and do not access the filesystem. All-slash paths yield `/`. Empty input yields an empty basename and `.` for dirname. Use `-z` to terminate each result with NUL so embedded newlines remain unambiguous.
- **`mkdir [-pv] [-m MODE] [--] directories...`** creates directories with mode `0777` filtered by the process umask. `-p` creates missing ancestors and accepts existing directories without changing their permissions. Files in place of directories are errors. Failures do not prevent later operands from being attempted. `-m` sets octal or symbolic permissions on new leaf directories. `-v` prints each newly created directory. Cancellation cannot interrupt a filesystem operation; created directories are not rolled back on failure or cancellation.

## Text and stream commands

```sh
uniz echo -e 'a\tb'              # escapes with -e; -n omits the newline
uniz head -n 5 file              # also -5, -c BYTES; multiple files get headers
uniz head -n -2 file             # omit the final two lines (-c -2 for bytes)
uniz tail -n +20 file            # from line 20; -n N, -c N, -c +N
uniz sort -nru numbers.txt       # -f fold case, -n numeric, -r reverse, -u unique
uniz sort -t, -k2,2nr -k1,1 scores.csv  # descending score, then ascending name
uniz sort -V -S 32M -T scratch versions.txt  # spill runs to an existing directory
uniz sort -mu sorted1 sorted2           # merge ordered files, drop duplicates
uniz sort -o names.txt names.txt        # sort a file in place
uniz sort -cu names.txt                 # check ordering and reject duplicates
uniz sort words | uniz uniq -c   # uniq: -c count, -d repeated, -u unique, -i case
uniz uniq -f1 -s1 -w10 log.txt summary.txt
uniz find . -type f -print0 | uniz sort -z | uniz uniq -z
uniz seq -s , 1 2 9              # 1,3,5,7,9
uniz seq -w 0.5 0.5 12
uniz seq -f 'value=%.2f' 0 0.25 1
uniz date | uniz tee -a log.txt
uniz yes | uniz head -n 3
uniz sleep 1.5 2m                # sums durations; s, m, h, d suffixes
uniz printenv HOME; uniz whoami; uniz hostname; uniz true; uniz false
```

- Options are parsed before any work starts, so `uniz touch new -c other` applies `-c` to both names. Use `--` before operands that start with `-`.
- `echo`, `true`, `false`, and `yes` treat all arguments as text, apart from `echo`'s leading `-n`/`-e`/`-E` options. `--help` works only as the sole argument.
- `false`, and `printenv` with an unset name, exit with status 1 and print no message.
- `head -n -N` and `head -c -N` hold back the last N lines or bytes of each input. A bare `-N` still selects the first N lines. For regular files, `tail` seeks backward to locate the suffix. Its `+N` forms stream after skipping the prefix. Use `-f` to follow the file descriptor or `-F` to follow a name through rotation.
- `seq` uses exact decimal steps. Choose `-w` for zero-padding or `-f` for a format with one floating-point conversion.
- By default `sort` spills sorted runs to temporary storage at an estimated 64 MiB per run. Use `-S` for the target size and `-T` for the directory. A single long record can exceed the target. `-m` opens all presorted inputs and merges them without checking order. `-V` compares runs of digits by value. `-n` compares decimal prefixes exactly. `-h` compares sign, size suffix (`k`/`K`, `M`, `G`, etc.), then magnitude. `-s` preserves input order on ties and `-u` keeps the first record per key. Otherwise ties use whole-record byte order.
- Repeat `-k F[.C][,F[.C]]` for successive keys. Fields and Unicode character positions start at 1, end positions are inclusive, and an omitted end extends through the record. By default fields include preceding spaces and tabs. `-b` skips leading blanks. `-t` takes one literal separator character, without CSV quoting. Key-specific `b/f/h/n/r/V` flags override the global comparison flags.
- `sort -c` checks one input and reports the first out-of-order record. `-C` checks silently. Both return 0 for sorted input, 1 for disorder and 2 for errors. `-u` also rejects equal keys.
- `uniq` compares adjacent records after skipping `-f` fields and `-s` additional characters, optionally limiting the comparison to `-w` characters. It prints the first original record in each selected run. `head`, `tail`, `sort`, `uniq`, `cut`, `comm`, `shuf` and `grep` accept `-z` for NUL-delimited records. `grep -Z` terminates filename prefixes with NUL.
- `sort -o FILE` and `uniq INPUT OUTPUT` stage output in the destination directory and rename it on success. They refuse symlinks and special files. Existing regular files keep their permission bits, but other hard links retain the old contents. New files start with mode `0600` subject to umask.

## File commands

```sh
uniz touch notes.txt             # -c: don't create missing files
uniz touch -m -r reference notes.txt     # copy modification time
uniz touch -a -d @1700000000 notes.txt   # set access time only
uniz cp -r src backup            # -p keeps modes and times; symlinks copied as links
uniz cp -ru src backup/          # update older files in an existing backup directory
uniz cp a b existing-dir/        # several sources need an existing directory
uniz mv old new                  # falls back to copy+remove across filesystems
uniz ln -s target link           # -f replaces atomically, -n treats a dir symlink as a file
uniz rm -r build                 # -f ignores missing paths, -d removes empty dirs
uniz rmdir -p a/b/c              # removes c, then b, then a
uniz realpath link; uniz readlink link; uniz readlink -f link
```

Safety rules:

- `rm` never follows symlinks, even with a trailing slash: `rm -r link/` removes the link and leaves the target alone. It refuses `.`, `..`, and `/`. It never prompts, and `-i` isn't implemented.
- `cp` and `mv` refuse same-file copies (including hard links) and directory copies into themselves. `cp` overwrites regular files by default. `-n` skips existing files and takes precedence over `-u`, which overwrites regular files only when the source is newer. Both modes merge directories.
- `cp` without `-r` follows a symlinked source. `cp -r` and `mv` copy symlinks as links. Recursive copies refuse to write through symlink entries in the destination tree.
- If a cross-filesystem `mv` fails partway, the source is kept and partial output may remain at the destination.
- Only regular files, directories, and symlinks can be copied. Ownership, ACLs, and extended attributes are not copied.

## Text transforms, checksums, and formatting

```sh
uniz cut -d, -f1,3 data.csv      # also -b and -c (UTF-8) lists like 2-4,7-
uniz cut -d, -f2 --complement data.csv  # keep every field except the second
uniz tr -s 'a-z' 'A-Z'           # -d delete, -c complement, [:classes:]
uniz paste -d, names ages        # -s serial; paste - - pairs stdin lines
uniz nl -ba file; uniz tac file; uniz rev file; uniz fold -s -w 60 file
uniz sha256sum *.tar > SUMS && uniz sha256sum -c SUMS
uniz sha256sum --tag data.bin > SUMS
uniz sha256sum --quiet -c SUMS
uniz base64 -w0 file; uniz base64 -d encoded
uniz printf '%-10s %5.2f\n' apples 1.5 pears 2
uniz date -u '+%Y-%m-%dT%H:%M:%SZ'; uniz date -d @0; uniz date -r file
uniz test -f go.mod && echo yes; uniz [ 3 -lt 10 ]
```

- `tr` and `cut -c` work on Unicode characters, but `tr`'s character classes are ASCII only. `tr` does not support `[c*n]` or `[=c=]`.
- Digest commands escape backslashes, carriage returns and newlines in filenames. `--tag` writes BSD-style records. `-z` writes unescaped names and NUL terminators. Verification accepts ordinary or tagged lines. Use `--quiet` to hide successes and `--status` for exit status alone.
- `printf` reuses the format while arguments remain. Use `%q` to quote a shell argument, `%2$s` for a positional argument and `%2$*1$s` for a positional width. An invalid number prints as `0`, and the command fails after printing everything.
- `date` can't set the clock. Names are English and there are no locales.
- `test` and `[` exit 1 for false and 2 for a syntax error, and print nothing for false.

## Search, files, system, and processes

```sh
uniz grep -rn 'TODO' src         # -E, -F, -i, -v, -w, -x, -c, -l, -L, -o, -q, -m N
uniz grep -rnC2 --include='*.go' --exclude='*_test.go' --exclude-dir=vendor TODO src
uniz find . -name '*.go' -type f -newer go.mod
uniz find . -name .git -prune -o -type f -print0 | uniz xargs -0 uniz wc -l
uniz chmod -R go-w,a+rX dir; uniz chmod 0640 secret
uniz mktemp -d; uniz truncate -s 1M file; uniz link a b; uniz unlink b
uniz nproc; uniz uname -a; uniz id; uniz groups
uniz env -i PATH=/usr/bin:/bin sh -c 'env'
uniz timeout -k 5 30 long-job
```

- `grep` uses Go's RE2 engine with leftmost-longest matching. Back-references (`\1`) are rejected. `-f -` reads patterns from stdin. Exit status is 0 on a match, 1 for no match, and 2 on error.
- `-C N` includes N lines on each side of a match. `-B` and `-A` override the before and after counts independently. Full-line output merges overlapping groups and separates disjoint groups with `--`. Context uses `-` in place of `:` after names and line numbers.
- `--include` and `--exclude` match file basenames using shell globs. The last matching rule wins. An initial `--include` excludes unmatched files. `--exclude-dir` prunes matching directory names independently.
- `find` visits entries in name order. Use `-L` to follow symlinks, `-perm`, `-user`, `-group` or `-regex` to select entries, and `-printf` for custom output. Pipe `-print0` into `xargs -0` to pass paths as arguments.
- `chmod -R` skips symlinks below the operand, so a link can't redirect a change outside the tree. Symbolic modes ignore the umask. `--reference=FILE` copies permissions. `-v` reports successes and `-c` reports changes.
- `env`, `xargs`, and `timeout` run external programs. The child's stderr goes to `Config.Stderr`, and the exit statuses follow GNU (126, 127, 123–125, 124). `xargs` with no program uses the built-in `echo`. `xargs -P` limits concurrent jobs, `-L` limits logical lines and `-s` limits argument bytes. `timeout` sends SIGTERM by default, accepts `-s SIGNAL` and adds SIGKILL after `-k`. Use `--preserve-status` for the child status after a timeout.
- `id` and `groups` read the user database. They don't distinguish real from effective IDs.

## Paragraphs, tables, splitting, and dumps

```sh
uniz fmt -w 60 notes.txt; uniz expand -t 4 code.c; uniz unexpand -a file
uniz comm -12 <(uniz sort a) <(uniz sort b)    # lines in both
uniz join -t , -a 1 -o 0,1.2,2.3 -e NA left.csv right.csv
uniz split -b 10M -d big.iso part.; uniz csplit -f ch book.txt '/^Chapter/' '{*}'
uniz od -A x -t x1 -t c file | uniz head; uniz base32 file; uniz base32 -d enc
uniz shuf -n 3 names.txt; uniz shuf -i 1-100 -n 1; uniz tsort deps.txt
```

- `fmt` joins words with single spaces and treats an indentation change after the second line as a paragraph break. It doesn't do GNU's optimal line breaking or sentence spacing.
- `join` and `csplit` hold their inputs in memory. `comm` and `join` compare bytewise and don't check that inputs are sorted.
- `split` and `csplit` overwrite existing regular files but refuse to write through a symbolic link. `csplit` removes the pieces it wrote if a pattern fails, unless `-k` is given.
- `od` reads integers in the machine's byte order and prints `*` for repeated lines unless `-v` is given.
- `tsort` still prints every item when it finds a cycle, then reports the loop and exits 1.

## File metadata, space, and process control

```sh
uniz stat file; uniz stat -c '%n %s %a %U %y' *.go
uniz du -sh dir; uniz du -a -d 1 .; uniz df -h .
uniz install -m 0755 -D bin/tool ~/.local/bin/tool
uniz shred -u -z secret.txt; uniz sync; uniz mkfifo -m 600 pipe
uniz expr 3 '*' 7; uniz expr "$file" : '\(.*\)\.go'
uniz tty; uniz logname; uniz pathchk -p some/name
uniz nice -n 10 make; uniz nohup long-job &; uniz kill -TERM 1234; uniz kill -l
uniz time -p go build ./...
```

- `stat` follows GNU's `-c` directives (`%n %N %s %b %B %o %f %F %a %A %u %U %g %G %h %i %d`, the time letters `%x %y %z %w` and their epoch forms `%X %Y %Z %W`). Fields a platform lacks print `?`. There's no `--printf`, `-f`, or `-t`.
- `du` counts hard-linked files once by default. Use `-l` to count every link, `-L` to follow symlinks, `-x` to stay on one filesystem and `--exclude=GLOB` to skip matches. It reports 1024-byte blocks by default; `-h` and `-b` are the alternatives.
- `df -i` shows inode usage. Repeat `-t TYPE` or `-x TYPE` to include or exclude filesystem types. `df` reads `getfsstat` on macOS and `/proc/self/mounts` on Linux. It's unsupported on Windows, as are `mkfifo` and `sync` with no operands.
- `install` writes to a temporary file next to the destination and renames it into place, so a symlink at the destination is replaced rather than followed. It doesn't support `-o`, `-g`, or `-s`.
- `shred` refuses symbolic links, non-regular files, `.`, `..`, and `/`. On journaling or copy-on-write filesystems (APFS, btrfs, ZFS) and on SSDs, old copies of the data may survive.
- `expr` exits 0 for a non-null result, 1 for empty or `0`, and 2 on errors. Arithmetic is 64-bit and fails on overflow.
- `tty` works only when uniz runs with a real stdin file. Through the library, it reports "not a tty" unless `Config.Stdin` is an `*os.File` terminal. `logname` reads `$LOGNAME`.
- `nice` changes the child's niceness just after it starts. If lowering niceness isn't permitted, the program runs at the current niceness without a warning. `nohup` starts the program in a new session rather than ignoring SIGHUP, and redirects terminal output to `nohup.out`. `time` writes POSIX `real`/`user`/`sys` lines to `Config.Stderr`.
- `kill` on Windows supports only `KILL`/`TERM` (both terminate outright) and signal `0`.

## Library

Import **only `github.com/pkar/uniz`** for command dispatch and typed operations. Commands run inside your binary. Process wrappers such as `timeout` can launch programs explicitly supplied by the caller. See [runner options](docs/runner.md) for restricted runs and per-stage results.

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
