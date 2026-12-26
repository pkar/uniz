# Command roadmap

The CLI implements 118 command names. Each command uses the Go standard
library and has a corresponding operation in the root package. Use
`uniz COMMAND --help` for the exact options. See also the guides for
[files and processes](docs/advanced.md), [archives](docs/archives.md),
[comparison and inspection](docs/inspect.md), [data and network tools](docs/extras.md)
and [running pipelines](docs/runner.md).

## Implemented

| Area | Commands |
| --- | --- |
| Listing and paths | `ls`, `pwd`, `basename`, `dirname`, `realpath`, `readlink` |
| Files and directories | `mkdir`, `rmdir`, `touch`, `rm`, `cp`, `mv`, `ln` |
| Text and streams | `cat`, `wc`, `head`, `tail`, `sort`, `uniq`, `tee`, `echo`, `seq`, `yes`, `cut`, `tr`, `paste`, `nl`, `tac`, `rev`, `fold`, `base64`, `base32`, `fmt`, `expand`, `unexpand`, `comm`, `join`, `split`, `csplit`, `od`, `shuf`, `tsort` |
| Search | `grep`, `find`, `xargs` |
| Comparison and inspection | `diff`, `cmp`, `tree`, `file`, `strings`, `hexdump`, `xxd` |
| Editing and tables | `sed`, `column`, `look` |
| Archives and compression | `gzip`, `gunzip`, `zcat`, `tar`, `zip`, `unzip` |
| Data and URLs | `json`, `csv`, `urlencode`, `urldecode` |
| Network | `host`, `dig`, `http`, `wget` |
| Lookup and utilities | `which`, `whereis`, `watch`, `uuidgen`, `cal`, `factor` |
| Checksums | `cksum`, `md5sum`, `sha1sum`, `sha224sum`, `sha256sum`, `sha384sum`, `sha512sum` |
| Files | `chmod`, `mktemp`, `truncate`, `link`, `unlink`, `stat`, `du`, `df`, `install`, `shred`, `sync`, `mkfifo` |
| Environment and control | `printenv`, `whoami`, `hostname`, `sleep`, `true`, `false`, `env`, `id`, `groups`, `uname`, `nproc`, `date`, `printf`, `test`/`[`, `timeout`, `expr`, `tty`, `logname`, `pathchk` |
| Process control | `nice`, `nohup`, `kill`, `time` |

## Remaining differences and gaps

- `ls` counts code points for column widths. Combining characters and wide glyphs can affect alignment.
- `sort -V` compares digit runs and handles `~`. GNU filename suffix and punctuation rules differ.
- `uniq` lacks `-D` for all members of repeated groups.
- `tail` polls regular files. Rapid truncation and regrowth between polls can go undetected.
- `cp` lacks `-i`, `-v`, ownership and extended attributes. `rm` lacks `-i` and `-v`.
- `grep` lacks back-references and color. `find` lacks `-exec`, `-delete` and `-H`.
- `tr` lacks `[c*n]`, `[=c=]` and non-ASCII classes. `cut` lacks `--output-delimiter`.
- `date` lacks clock setting and locales. `printf %q` uses portable single-quote escaping.
- `truncate` lacks `-r`, `mktemp` lacks `-u`, `xargs` lacks `-p` and `cksum` lacks `-a`.
- `diff` compares file pairs only. `sed` omits in-place editing, hold space and branching.
- `tar` omits hard-link entries and special files. `zip` creates whole archives. `unzip` needs a seekable file.
- `dig` and `host` use the system resolver. `wget` downloads one URL at a time.
- `fmt`: optimal line breaking, `-p` prefixes, `-t`, `-c`, two spaces after sentences
- `join`: `--check-order`, `--header`, `-o auto`; `comm`: order checking
- `split`: `-C`, `-l`/`-n` modes such as `l/N` and `r/N`, `--additional-suffix`, `--filter`
- `od`: `-t ...z`, `-S` strings, `--endian`, traditional offset syntax
- `shuf`: `-o`, `--random-source`; `base32`: `-i`
- `stat`: `--printf`, `-f` (filesystem status), `-t`
- `df` is unavailable on Windows.
- `install`: `-o`, `-g`, `-s`, `-b`, `-C`; `shred`: `-s`, `-x`, `-v`, devices
- `mkfifo`, `sync` without files, and `nice` aren't available on Windows
- `nohup` moves the program to a new session rather than ignoring SIGHUP
- `kill`: Windows supports only `KILL`/`TERM`/`0`; `time`: `-f`/`-v` formats
- `tty` and `logname` don't consult utmp (`getlogin`), since that needs cgo

## Scope

`b2sum` needs BLAKE2, which isn't in the Go standard library, so it stays out
of scope while the project has no third-party dependencies.

Some commands are deliberately out of scope because they depend on platform
services or privileges that a portable standard-library build can't cover well:
`chown`/`chgrp`, `chroot`, `stty`, `who`/`users`/`pinky`, `runcon`/`chcon`, and `stdbuf`.
