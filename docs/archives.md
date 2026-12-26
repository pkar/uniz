# Archives and compression

All six commands use the Go standard library. The typed APIs keep caller-supplied streams open.

## gzip, gunzip and zcat

```sh
uniz gzip -k9 report.txt
uniz gzip -t report.txt.gz
uniz zcat first.gz second.gz
uniz gunzip -c report.txt.gz
```

With no files or `-`, compression and decompression use stdin and stdout. `gzip -d` selects decompression. Levels range from `-1` (fast) to `-9` (small). `-t` checks all gzip members and their checksums. `-c` sends output to stdout and keeps inputs. `zcat` always decompresses to stdout.

By default, successful file conversion removes the input name after publishing the output. Use `-k` to keep the original and `-f` to replace a regular file. File conversions reject symbolic links. Compression appends `.gz` and decompression removes `.gz` or converts `.tgz` to `.tar`. The CLI ignores embedded names and dates.

Use `Gzip(ctx, dst, src, GzipOptions{Level: 9})`, `Gunzip(ctx, dst, src)` and `Zcat(ctx, dst, readers...)` for streams. `GzipOptions` also accepts optional Name and ModTime header fields.

## tar

```sh
uniz tar -czf project.tar.gz -C project .
uniz tar -tvf project.tar.gz
uniz mkdir -p restored
uniz tar -xf project.tar.gz -C restored
uniz tar -xOf project.tar.gz README.md
```

Choose one of `-c` to create, `-t` to list, or `-x` to extract. `-f -` or omitting `-f` uses standard streams. `-z` creates gzip output. Reading detects gzip automatically. `-C` selects one base directory for all input paths or extraction. It must exist. `-v` prints names or detailed listings. Verbose creation requires an output file.

Extraction replaces regular files by default. `-k` refuses existing files. `-O` writes regular file contents to stdout. Select exact names or directory prefixes after the options, and use `--strip-components=N` to drop leading path elements.

## zip and unzip

```sh
uniz zip -rq project.zip project
uniz unzip -l project.zip
uniz unzip -t project.zip
uniz unzip -q project.zip -d restored
uniz unzip -p project.zip 'project/*.md'
```

`zip` creates a new archive using deflate. `-r` visits directory contents, `-0` stores without compression, and `-q` suppresses the listing. Use `-` for stdout. Existing archives are refused unless `--force` is given, which replaces the entire archive.

`unzip` requires a seekable archive file. Use `-l` for details, `-Z1` for names, `-t` to verify checksums, and `-p` to stream regular file contents. Member selection accepts exact names, directory prefixes and shell globs. `-d` creates the target directory as needed. Existing regular files are refused by default. Use `-n` to skip them or `-o` to replace them. `-q` suppresses extracted names.

## Files and library usage

Creation accepts regular files, directories and relative symlinks. Absolute source paths are stored under their base names. Explicit inputs naming the output file or a hard link to it are refused before writing. The archive itself is omitted when walking a directory containing the output. The library can check file identity when the writer is a direct `*os.File`.

Filesystem extraction uses `os.Root` and rejects absolute paths, parent traversal, backslashes, colons, special files, tar hard-link entries and symlink parents. Symlink targets must be clean relative paths that stay within the tree after lexical resolution.

Each regular file is staged before publication. An error can leave previously extracted entries in place. Files use ordinary permission bits subject to umask. Directory permissions, ownership, extended attributes and modification times are not restored. There is no default expansion limit.

```go
err := uniz.CreateTar(ctx, dst, []string{"src"}, uniz.CreateArchiveOptions{Gzip: true})
err = uniz.ExtractTar(ctx, src, uniz.ExtractOptions{Directory: "out", MaxBytes: 1 << 30})
err = uniz.CreateZip(ctx, dst, []string{"src"}, uniz.CreateArchiveOptions{Store: true})
err = uniz.ExtractZip(ctx, readerAt, size, uniz.ExtractOptions{
    List: func(e uniz.ArchiveEntry) error {
        fmt.Println(e.Name, e.Size)
        return nil
    },
})
```

These examples show separate calls. Handle each error independently. The typed creation APIs recurse unless `NoRecurse` is set. Both extraction APIs replace regular files by default. Set `NoOverwrite` or `KeepExisting` to protect existing files, `MaxBytes` for the expanded size of selected files, or `Stdout` to stream regular contents. A `List` callback receives metadata without extracting.
