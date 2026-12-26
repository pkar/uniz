# File comparisons, inspection and text editing

These commands write to stdout and leave their inputs unchanged. Use
`uniz COMMAND --help` for the complete flag list. All ten work with the
runner's read-only filesystem. The Go functions below live in the root
`github.com/pkar/uniz` package.

## Compare files

```sh
uniz diff -u old.txt new.txt
uniz diff -U0 -L before -L after old.txt new.txt
uniz cmp -s original.bin copy.bin
uniz cmp -l -n 256 -i 16:32 original.bin copy.bin
```

Both commands exit 0 when equal, 1 when different and 2 on errors.
One operand may be `-` for stdin. The typed `Diff` and `Cmp` functions
return a boolean indicating a difference and a separate error.

- `diff` holds both files in memory and uses a linear-space longest
  common subsequence algorithm. Completely different inputs can take
  quadratic time. Normal and unified formats preserve missing-newline
  markers. Unified headers use names only. Use `-q` for a summary, `-i`
  for case folding, `-b` to normalize whitespace and `-w` to remove it.
  Inputs with NUL bytes get a binary summary unless `-a` is set.
  Directory comparison and patch application are outside this subset.
- `cmp` compares bytes as a stream, reporting positions starting at 1.
  `-l` lists unequal values in octal and `-s` suppresses output. The
  second file defaults to stdin. Offsets and limits accept decimal or
  `0x`-prefixed hexadecimal counts.

## Inspect paths and binary files

```sh
uniz tree -aL 2 --dirsfirst -I '.git' src
uniz file --mime-type report.pdf
uniz strings -n 8 -t x app.bin
uniz hexdump -C -s 0x20 -n 64 app.bin
uniz xxd -p app.bin | uniz xxd -rp
```

- `Tree` lists directory contents in name order. `-d` shows directories
  only, `-f` includes parent paths, and `--noreport` omits counts.
  Links appear with their targets. `-I` matches a basename glob.
- `File` inspects the path type. Use `-L` to follow a link or `-b` to
  omit names. `Identify` samples up to 8 KiB of a stream. Both return
  a `FileType` with description, MIME type and encoding. Detection uses
  common file signatures, UTF-8 checks and content sniffing. It is
  heuristic and does not use an external magic database.
- `Strings` prints runs of printable ASCII including tabs, at least
  four bytes by default. `-f` adds names and `-t` adds offsets.
- `Hexdump` prints 16-byte rows, collapsing repeated rows to a single
  asterisk unless `-v` is set. Select one of canonical hex with ASCII
  (`-C`), single bytes (`-b`, `-c`) or native-endian 16-bit words
  (`-d`, `-o`, `-x`). The default is `-x`.
- `Xxd` writes grouped or plain hex. `-c` sets row width (up to 4096)
  and `-g` sets group size. Reverse mode accepts contiguous addressed
  rows or, with `-p`, hex pairs and ASCII whitespace. The first
  address sets the base. Sparse and out-of-order writes are rejected.

## Process text

```sh
uniz sed -n '/BEGIN/,/END/p' notes
uniz sed -E 's/([a-z]+)=([0-9]+)/\2 \1/g' counters
uniz column -t -s , -o ' | ' table.txt
uniz look -df cli words
```

- `Sed` accepts basic regular expressions or extended RE2 expressions
  with `-E`. Use numeric addresses, `$`, `/pattern/`, address ranges,
  or `!` to invert a selection. Commands include `p`, `d`, `q`, `=`,
  `a`, `i`, `c` and substitutions. A replacement can use `&` for the
  match and `\1` through `\9` for captured groups. Substitution flags
  include `g`, `p`, `i` and a match number. Separate commands with
  semicolons or newlines. The text for `a`, `i` or `c` consumes the
  rest of the script line. Inline `-e` scripts precede `-f` script
  files. Input files form one stream. In-place editing, hold space,
  branches, execution and file-writing commands are unsupported.
- `Column` fills down or across (`-x`) in a configurable width
  (`-c`, default 80). Table mode splits on whitespace or a literal
  separator. Widths count Unicode code points. Input is held in memory.
- `Look` scans unsorted input for matching prefixes. `-d` ignores
  punctuation and `-f` ignores case. By default it reads stdin.
  The typed function returns the match count. The command exits 1
  when no lines match.
