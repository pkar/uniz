package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"unicode/utf8"

	"github.com/pkar/uniz/internal/runenv"
	"github.com/pkar/uniz/internal/text"
)

const sortHelp = `Usage: uniz sort [-bcCfhmnrsuVz] [-S SIZE] [-T DIR] [-k KEY]... [-t SEP] [-o FILE] [--] [files...]
  -b      ignore leading spaces and tabs
  -f      fold lower case to upper case
  -V      compare digit runs by value (version order)
  -m      merge already sorted inputs
  -S SIZE target bytes per run (default 64M, supports K, M, G)
  -T DIR  directory for temporary sorted runs
  -n      compare leading decimals exactly (missing numbers count as zero)
  -h      compare sign, unit (k/K, M, G, ...), then decimal magnitude
  -r      reverse the order
  -s      keep input order for equal keys instead of breaking ties by bytes
  -u      keep only the first record of each equal key
  -t SEP  separate fields with one character instead of runs of blanks
  -k KEY  compare fields F[.C][,F[.C]] (1-based, inclusive, default to end)
          e.g. -k2,2nr -k1,1. Key flags b/f/h/n/r/V override global flags.
  -c, -C  check one input, exit 1 on disorder (-C suppresses the diagnostic)
  -o FILE write to FILE after reading all inputs, including FILE itself
  -z      use NUL instead of newline between records
Large inputs spill sorted runs to temporary files. Check mode retains adjacent records only.
`

func runSort(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptions("sort", args, "bcCfhmnrsuVz", "ktoST")
	if err != nil {
		return err
	}
	opts := text.SortOptions{
		Version: o.set['V'], Reverse: o.set['r'], Numeric: o.set['n'], HumanNumeric: o.set['h'],
		Unique: o.set['u'], IgnoreCase: o.set['f'], Stable: o.set['s'],
		IgnoreLeadingBlanks: o.set['b'], Separator: o.values['t'], ZeroTerminated: o.set['z'],
	}
	if runenv.Get(ctx).FS == nil {
		opts.MemoryLimit = 64 << 20
		if o.set['S'] {
			opts.MemoryLimit, err = parseByteCount("sort", o.values['S'])
			if err != nil {
				return err
			}
		}
		temp, ok := o.values['T']
		if !ok {
			temp, _ = runenv.Lookup(ctx, "TMPDIR")
		}
		opts.TempDir = runenv.Path(ctx, temp)
	} else if o.set['S'] || o.set['T'] || o.set['o'] {
		return runenv.ErrRestricted
	}
	if opts.Version && (opts.Numeric || opts.HumanNumeric) {
		return usageErr("sort: -V is incompatible with -h and -n")
	}
	if opts.Numeric && opts.HumanNumeric {
		return usageErr("sort: -h and -n cannot be combined")
	}
	if o.set['t'] && utf8.RuneCountInString(opts.Separator) != 1 {
		return usageErr("sort: separator must be one character")
	}
	for _, spec := range o.lists['k'] {
		key, err := text.ParseSortKey(spec)
		if err != nil {
			return usageErr("sort: %v", err)
		}
		opts.Keys = append(opts.Keys, key)
	}
	paths := inputPaths(o.operands)
	if o.set['c'] || o.set['C'] {
		if len(paths) != 1 || o.set['m'] || o.set['o'] || o.set['c'] && o.set['C'] {
			return usageErr("sort: use one check flag with a single input and no output file")
		}
		var pos int64
		err := eachInput(ctx, "sort", paths, s.in, &outputWriter{w: io.Discard}, func(_ string, r io.Reader) error {
			var err error
			pos, err = text.CheckSort(ctx, r, opts)
			return err
		})
		if err != nil {
			return &ExitError{Code: 2, Err: err}
		}
		if pos != 0 {
			exit := &ExitError{Code: 1}
			if o.set['c'] {
				exit.Err = fmt.Errorf("sort: %s: disorder at record %d", paths[0], pos)
			}
			return exit
		}
		return nil
	}
	write := func(dst io.Writer) error {
		if o.set['m'] {
			var inputs []io.Reader
			for _, p := range paths {
				if p == "-" {
					inputs = append(inputs, s.in)
					continue
				}
				f, err := runenv.Open(ctx, p)
				if err != nil {
					return err
				}
				defer f.Close()
				inputs = append(inputs, f)
			}
			return text.Merge(ctx, dst, inputs, opts)
		}
		return text.SortFrom(ctx, dst, opts, func(add func(io.Reader) error) error {
			return eachInput(ctx, "sort", paths, s.in, &outputWriter{w: io.Discard}, func(_ string, r io.Reader) error { return add(r) })
		})
	}
	if o.set['o'] {
		return writeOutputFile(ctx, o.values['o'], write)
	}
	return write(s.out)
}

const uniqHelp = `Usage: uniz uniq [-cdiuz] [-f N] [-s N] [-w N] [--] [input [output]]
  -c    prefix records with their repeat count
  -d    print only repeated records
  -i    ignore case when comparing
  -u    print only records that are not repeated
  -f N  skip N fields (leading spaces/tabs plus a word)
  -s N  skip N additional Unicode characters
  -w N  compare at most N characters after skipping
  -z    use NUL instead of newline between records
Only adjacent records are compared. Use '-' as input for stdin.
`

func runUniq(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptions("uniq", args, "cdiuz", "fsw")
	if err != nil {
		return err
	}
	if len(o.operands) > 2 {
		return usageErr("uniq: too many operands")
	}
	opts := text.UniqOptions{
		Count: o.set['c'], Repeated: o.set['d'], Unique: o.set['u'], IgnoreCase: o.set['i'],
		LimitWidth: o.set['w'], ZeroTerminated: o.set['z'],
	}
	for _, opt := range []struct {
		flag  rune
		count *int
	}{{'f', &opts.SkipFields}, {'s', &opts.SkipChars}, {'w', &opts.Width}} {
		if v, ok := o.values[opt.flag]; ok {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return usageErr("uniq: invalid count %q for -%c", v, opt.flag)
			}
			*opt.count = n
		}
	}
	paths := inputPaths(o.operands)
	write := func(dst io.Writer) error {
		out := &outputWriter{w: dst}
		return eachInput(ctx, "uniq", paths[:1], s.in, out, func(_ string, r io.Reader) error {
			return text.Uniq(ctx, out, r, opts)
		})
	}
	if len(paths) == 2 {
		return writeOutputFile(ctx, paths[1], write)
	}
	return write(s.out)
}

// Stage in the same directory so read/write failures leave the original
// intact, even when the input and output refer to the same file.
func writeOutputFile(ctx context.Context, path string, write func(io.Writer) error) error {
	if runenv.Get(ctx).FS != nil {
		return runenv.ErrRestricted
	}
	path = runenv.Path(ctx, path)
	info, err := os.Lstat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if info != nil && !info.Mode().IsRegular() {
		return fmt.Errorf("%s: output must be a regular file", path)
	}
	dir, _ := filepath.Split(path)
	if dir == "" {
		dir = "."
	}
	f, err := os.CreateTemp(dir, ".uniz-output-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = write(f)
	if err == nil && info != nil {
		err = f.Chmod(info.Mode().Perm())
	}
	if err := errors.Join(err, f.Close(), ctx.Err()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
