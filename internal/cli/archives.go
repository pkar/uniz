package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/pkar/uniz/internal/archiveutil"
	"github.com/pkar/uniz/internal/fileops"
	"github.com/pkar/uniz/internal/runenv"
)

func registerArchives() {
	registry["gzip"] = command{"compress files or stdin", gzipHelp, false, runGzip("gzip")}
	registry["gunzip"] = command{"decompress gzip files or stdin", gunzipHelp, false, runGzip("gunzip")}
	registry["zcat"] = command{"decompress gzip streams to stdout", zcatHelp, false, runGzip("zcat")}
	registry["tar"] = command{"create, list or extract tar archives", tarHelp, false, runTar}
	registry["zip"] = command{"create a ZIP archive", zipHelp, false, runZip}
	registry["unzip"] = command{"list, test or extract a ZIP archive", unzipHelp, false, runUnzip}
}

const gzipHelp = `Usage: uniz gzip [-cdfkt1-9] [--] [files...]
  -c   write stdout and keep inputs
  -d   decompress instead of compressing
  -f   replace existing regular output files
  -k   keep input files after successful conversion
  -t   validate gzip data without producing output
  -1 through -9  compression level (fastest to smallest)
No file or '-' reads stdin and writes stdout. Named files are replaced
by compressed .gz files or decompressed originals unless -c or -k is used.
`
const gunzipHelp = `Usage: uniz gunzip [-cfkt] [--] [files...]
Decompress .gz files. Use -c for stdout, -k to keep inputs, -f to
overwrite regular files or -t to test. No files or '-' reads stdin.
`
const zcatHelp = `Usage: uniz zcat [--] [files...]
Decompress all gzip members to stdout. No files or '-' reads stdin.
`

func runGzip(cmd string) func(context.Context, stdio, []string) error {
	return func(ctx context.Context, s stdio, args []string) error {
		flags := "cfkt"
		if cmd == "gzip" {
			flags += "d123456789"
		} else if cmd == "zcat" {
			flags = ""
		}
		o, err := parseOptions(cmd, args, flags, "")
		if err != nil {
			return err
		}
		decode := cmd != "gzip" || o.set['d'] || o.set['t']
		var opts archiveutil.GzipOptions
		for n := '1'; n <= '9'; n++ {
			if o.set[n] {
				if decode || opts.Level != 0 {
					return usageErr("%s: specify one compression level when compressing", cmd)
				}
				opts.Level = int(n - '0')
			}
		}
		convert := func(w io.Writer, r io.Reader) error {
			if decode {
				return archiveutil.Gunzip(ctx, w, r)
			}
			return archiveutil.Gzip(ctx, w, r, opts)
		}
		out := &outputWriter{w: s.out}
		if o.set['t'] {
			out.w = io.Discard
		}
		return eachInput(ctx, cmd, inputPaths(o.operands), s.in, out, func(name string, r io.Reader) error {
			if name == "-" || cmd == "zcat" || o.set['c'] || o.set['t'] {
				if err := fileops.CheckCatFiles(ctx, out.w, r); err != nil {
					return err
				}
				return convert(out, r)
			}
			if runenv.Get(ctx).FS != nil {
				return runenv.ErrRestricted
			}
			filename := runenv.Path(ctx, name)
			dest := filename + ".gz"
			if decode {
				switch {
				case strings.HasSuffix(filename, ".tgz"):
					dest = strings.TrimSuffix(filename, ".tgz") + ".tar"
				case strings.HasSuffix(filename, ".gz"):
					dest = strings.TrimSuffix(filename, ".gz")
				default:
					return errors.New("expected a .gz or .tgz suffix")
				}
			} else if strings.HasSuffix(filename, ".gz") {
				return errors.New("already has a .gz suffix")
			}
			return convertFile(ctx, r.(*os.File), dest, o.set['f'], o.set['k'], convert)
		})
	}
}

// Commit the output only after conversion and close succeed. Linking a
// staged file makes the default no-clobber behavior atomic.
func convertFile(ctx context.Context, src *os.File, dest string, force, keep bool, convert func(io.Writer, io.Reader) error) error {
	info, err := src.Stat()
	if err != nil {
		return err
	}
	checkInput := func() error {
		current, err := os.Lstat(src.Name())
		if err != nil {
			return err
		}
		if !current.Mode().IsRegular() || !os.SameFile(current, info) {
			return errors.New("input must remain a regular file")
		}
		if current.Size() != info.Size() || !current.ModTime().Equal(info.ModTime()) {
			return errors.New("input changed during conversion")
		}
		return nil
	}
	if err := checkInput(); err != nil {
		return err
	}
	if d, err := os.Lstat(dest); err == nil {
		if !force || !d.Mode().IsRegular() {
			return fmt.Errorf("%s: %w", dest, os.ErrExist)
		}
		if os.SameFile(d, info) {
			return fileops.ErrSameFile
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	dir, _ := filepath.Split(dest)
	if dir == "" {
		dir = "."
	}
	tmp, err := os.CreateTemp(dir, ".uniz-gzip-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = convert(tmp, src)
	if err == nil {
		err = tmp.Chmod(info.Mode().Perm())
	}
	if err := errors.Join(err, tmp.Close(), ctx.Err()); err != nil {
		return err
	}
	if err := checkInput(); err != nil {
		return err
	}
	if force {
		err = os.Rename(tmp.Name(), dest)
	} else {
		err = os.Link(tmp.Name(), dest)
	}
	if err != nil || keep {
		return err
	}
	if err := checkInput(); err != nil {
		return err
	}
	return os.Remove(src.Name())
}

const tarHelp = `Usage: uniz tar -c|-t|-x [-zvOk] [-f ARCHIVE] [-C DIR] [--strip-components=N] [--] [paths...]
  -c create recursively    -t list    -x extract
  -z create gzip-compressed tar (auto-detected on input)
  -f ARCHIVE  archive file, '-' or omitted uses stdin/stdout
  -C DIR      base directory for input paths or extraction
  -O          extract selected files to stdout
  -k          refuse to replace existing files
  -v          show names, or details when listing
  --strip-components=N  drop N leading components on extraction
`

func runTar(ctx context.Context, s stdio, args []string) error {
	if len(args) > 0 && args[0] != "" && !strings.HasPrefix(args[0], "-") {
		args = slices.Clone(args)
		args[0] = "-" + args[0]
	}
	o, err := parseOptionsWithLong("tar", args, "ctxzvOk", "fC", map[string]bool{"strip-components": true})
	if err != nil {
		return err
	}
	modes := 0
	for _, f := range "ctx" {
		if o.set[f] {
			modes++
		}
	}
	if modes != 1 {
		return usageErr("tar: specify exactly one of -c, -t, -x")
	}
	if !o.set['x'] && (o.set['k'] || o.set['O'] || len(o.long) > 0) {
		return usageErr("tar: extraction option requires -x")
	}
	archive := o.values['f']
	if !o.set['f'] {
		archive = "-"
	}
	dir := o.values['C']
	if dir == "" {
		dir = "."
	}
	dir = runenv.Path(ctx, dir)
	if o.set['c'] {
		if len(o.operands) == 0 {
			return usageErr("tar: missing input")
		}
		opts := archiveutil.CreateOptions{Directory: dir, Gzip: o.set['z']}
		if o.set['v'] {
			if archive == "-" {
				return usageErr("tar: verbose creation requires an archive file")
			}
			opts.Verbose = s.out
		}
		return makeArchive(ctx, s, archive, o.operands, opts, archiveutil.CreateTar)
	}
	opts := archiveutil.ExtractOptions{Directory: dir, Names: o.operands, NoOverwrite: o.set['k']}
	for _, l := range o.long {
		n, err := strconv.Atoi(l.value)
		if err != nil || n < 0 {
			return usageErr("tar: invalid strip count %q", l.value)
		}
		opts.StripComponents = n
	}
	switch {
	case o.set['t']:
		opts.List = listEntry(s.out, o.set['v'])
	case o.set['O']:
		opts.Stdout = s.out
	case o.set['v']:
		opts.Verbose = s.out
	}
	return eachInput(ctx, "tar", []string{archive}, s.in, &outputWriter{w: s.out}, func(_ string, r io.Reader) error {
		if f, ok := r.(*os.File); ok {
			if opts.ExcludeFile, err = f.Stat(); err != nil {
				return err
			}
		}
		return archiveutil.ExtractTar(ctx, r, opts)
	})
}

func listEntry(out io.Writer, verbose bool) func(archiveutil.Entry) error {
	return func(e archiveutil.Entry) error {
		if verbose {
			_, err := fmt.Fprintf(out, "%s %10d %s %s\n", e.Mode, e.Size, e.ModTime.Format("2006-01-02 15:04"), e.Name)
			return err
		}
		_, err := fmt.Fprintln(out, e.Name)
		return err
	}
}

type createArchive func(context.Context, io.Writer, []string, archiveutil.CreateOptions) error

func makeArchive(ctx context.Context, s stdio, name string, paths []string, opts archiveutil.CreateOptions, create createArchive) error {
	if name == "-" {
		return create(ctx, s.out, paths, opts)
	}
	opts.ExcludeFile, _ = os.Lstat(runenv.Path(ctx, name))
	return writeOutputFile(ctx, name, func(w io.Writer) error { return create(ctx, w, paths, opts) })
}

const zipHelp = `Usage: uniz zip [-0rq] [--force] [--] archive.zip paths...
Create a new ZIP file, or write to stdout with '-'. Use -r for directory
contents, -0 to store without compression, -q for quiet output, and --force
to replace a previous archive entirely. Existing archives are not updated.
`

func runZip(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptionsWithLong("zip", args, "0rq", "", map[string]bool{"force": false})
	if err != nil {
		return err
	}
	if len(o.operands) < 2 {
		return usageErr("zip: expected an archive and input paths")
	}
	name := o.operands[0]
	if name != "-" && filepath.Ext(name) == "" {
		name += ".zip"
	}
	opts := archiveutil.CreateOptions{Directory: runenv.Path(ctx, "."), Store: o.set['0'], NoRecurse: !o.set['r']}
	if name != "-" {
		if !o.hasLong("force") {
			if _, err := os.Lstat(runenv.Path(ctx, name)); err == nil {
				return fmt.Errorf("zip: %s: %w", name, os.ErrExist)
			} else if !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		if !o.set['q'] {
			opts.Verbose = s.out
		}
	}
	return makeArchive(ctx, s, name, o.operands[1:], opts, archiveutil.CreateZip)
}

const unzipHelp = `Usage: uniz unzip [-lZ1tponq] [-d DIR] [--] archive.zip [members...]
  -l list details   -Z1 list names only   -t verify checksums
  -p stream file contents to stdout       -d set extraction directory
  -o overwrite regular files              -n skip existing files
  -q suppress extracted names
Existing files cause an error unless -n or -o is given.
`

func runUnzip(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptions("unzip", args, "lZ1tponq", "d")
	if err != nil {
		return err
	}
	if len(o.operands) < 1 {
		return usageErr("unzip: missing archive")
	}
	if o.set['n'] && o.set['o'] {
		return usageErr("unzip: conflicting overwrite options")
	}
	if o.set['1'] && !o.set['Z'] {
		return usageErr("unzip: -1 requires -Z")
	}
	f, err := os.Open(runenv.Path(ctx, o.operands[0]))
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	opts := archiveutil.ExtractOptions{Names: o.operands[1:], Directory: runenv.Path(ctx, "."), NoOverwrite: !o.set['o'], KeepExisting: o.set['n'], ExcludeFile: info}
	switch {
	case o.set['l'] || o.set['Z']:
		opts.List = listEntry(s.out, !o.set['1'])
	case o.set['p']:
		opts.Stdout = s.out
	case o.set['t']:
		opts.Stdout = io.Discard
	default:
		if !o.set['q'] {
			opts.Verbose = s.out
		}
		if o.set['d'] {
			opts.Directory = runenv.Path(ctx, o.values['d'])
			if err := os.MkdirAll(opts.Directory, 0o755); err != nil {
				return err
			}
		}
	}
	return archiveutil.ExtractZip(ctx, f, info.Size(), opts)
}
