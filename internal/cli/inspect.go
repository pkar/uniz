package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pkar/uniz/internal/inspect"
	"github.com/pkar/uniz/internal/runenv"
)

func registerInspect() {
	add := func(name, summary, usage string, run func(context.Context, stdio, []string) error) {
		registry[name] = command{summary, usage, false, run}
	}
	add("diff", "compare files by line", diffHelp, runDiff)
	add("cmp", "compare files byte by byte", cmpHelp, runCmp)
	add("tree", "print a directory hierarchy", treeHelp, runTree)
	add("file", "identify files by content", fileHelp, runFile)
	add("strings", "extract printable strings", stringsHelp, runStrings)
	add("hexdump", "show hexadecimal, octal, or decimal bytes", hexdumpHelp, runHexdump)
	add("xxd", "encode or decode hexadecimal dumps", xxdHelp, runXxd)
	add("sed", "edit lines with a script", sedHelp, runSed)
	add("column", "align text into columns", columnHelp, runColumn)
	add("look", "print lines matching a prefix", lookHelp, runLook)
}

const diffHelp = `Usage: uniz diff [-abiquw] [-U N] [-L LABEL]... [--] FILE1 FILE2
  -u, -U N   unified output with 3 or N context lines
  -L LABEL   replace an input name (repeat for both)
  -q         only report whether inputs differ
  -a         process binary data as text
  -i         ignore case
  -b, -w     collapse or remove whitespace
Use - for one input. Exit 0 if equal, 1 if different, 2 on error.
`
const cmpHelp = `Usage: uniz cmp [-ls] [-n COUNT] [-i SKIP[:SKIP2]] [--] FILE1 [FILE2 [SKIP1 [SKIP2]]]
  -s  silent comparison
  -l  print differing byte positions and octal values
  -n  compare up to COUNT bytes
  -i  skip leading bytes in both inputs
FILE2 defaults to stdin. Exit 0 if equal, 1 if different, 2 on error.
`

func inspectCount(name, s string) (int64, error) {
	base := 10
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		base = 0
	}
	n, err := strconv.ParseInt(s, base, 64)
	if err != nil || n < 0 {
		return 0, usageErr("%s: invalid count %q", name, s)
	}
	return n, nil
}

func comparison(different bool, err error) error {
	if err != nil {
		var usage *UsageError
		if errors.As(err, &usage) {
			return err
		}
		return &ExitError{Code: 2, Err: err}
	}
	if different {
		return &ExitError{Code: 1}
	}
	return nil
}
func runDiff(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptions("diff", args, "abiquw", "UL")
	if err != nil {
		return err
	}
	opt := inspect.DiffOptions{Unified: o.set['u'] || o.set['U'], Context: 3, Brief: o.set['q'], Text: o.set['a'], IgnoreSpace: o.set['w'], IgnoreSpaceChange: o.set['b'], IgnoreCase: o.set['i']}
	if v, ok := o.values['U']; ok {
		opt.Context, err = strconv.Atoi(v)
		if err != nil || opt.Context < 0 {
			return usageErr("diff: invalid context %q", v)
		}
	}
	if len(o.lists['L']) > 2 {
		return usageErr("diff: at most two labels")
	}
	a, b, closeAll, err := openTwo(ctx, "diff", o.operands, s.in)
	if err != nil {
		return comparison(false, err)
	}
	defer closeAll()
	copy(o.operands, o.lists['L'])
	opt.NameA, opt.NameB = o.operands[0], o.operands[1]
	return comparison(inspect.Diff(ctx, s.out, a, b, opt))
}

func runCmp(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptions("cmp", args, "ls", "ni")
	if err != nil {
		return err
	}
	if o.set['s'] && o.set['l'] {
		return usageErr("cmp: choose -s or -l")
	}
	if len(o.operands) == 1 {
		o.operands = append(o.operands, "-")
	}
	if len(o.operands) < 2 || len(o.operands) > 4 {
		return usageErr("cmp: expected one or two files with optional byte skips")
	}
	opt := inspect.CmpOptions{NameA: o.operands[0], NameB: o.operands[1], Quiet: o.set['s'], List: o.set['l'], Limited: o.set['n']}
	skips := o.operands[2:]
	if v, ok := o.values['i']; ok {
		if len(skips) > 0 {
			return usageErr("cmp: do not combine skip operands with -i")
		}
		x, y, both := strings.Cut(v, ":")
		if !both {
			y = x
		}
		skips = []string{x, y}
	}
	for i, v := range skips {
		n, err := inspectCount("cmp", v)
		if err != nil {
			return err
		}
		if i == 0 {
			opt.SkipA = n
		} else {
			opt.SkipB = n
		}
	}
	if opt.Limited {
		opt.Limit, err = inspectCount("cmp", o.values['n'])
		if err != nil {
			return err
		}
	}
	a, b, closeAll, err := openTwo(ctx, "cmp", o.operands[:2], s.in)
	if err != nil {
		return comparison(false, err)
	}
	defer closeAll()
	return comparison(inspect.Cmp(ctx, s.out, a, b, opt))
}

const treeHelp = `Usage: uniz tree [-adf] [-L DEPTH] [-I GLOB] [--dirsfirst] [--noreport] [--] [directories...]
  -a  include hidden names
  -d  directories only
  -f  prefix entries with their parent path
  -L  list at most DEPTH levels
  -I  skip matching names
Symbolic links are displayed without traversal. Default directory is ".".
`

func runTree(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptionsWithLong("tree", args, "adf", "LI", map[string]bool{"noreport": false, "dirsfirst": false})
	if err != nil {
		return err
	}
	opt := inspect.TreeOptions{All: o.set['a'], Directories: o.set['d'], FullPath: o.set['f'], Ignore: o.values['I'], NoReport: o.hasLong("noreport"), DirsFirst: o.hasLong("dirsfirst")}
	if v, ok := o.values['L']; ok {
		opt.Depth, err = positiveInt("tree", "depth", v)
		if err != nil {
			return err
		}
	}
	if _, err := filepath.Match(opt.Ignore, ""); err != nil {
		return usageErr("tree: invalid glob %q", opt.Ignore)
	}
	if len(o.operands) == 0 {
		o.operands = []string{"."}
	}
	out := &outputWriter{w: s.out}
	return forEach(ctx, "tree", o.operands, func(path string) error {
		if out.err != nil {
			return nil
		}
		return inspect.Tree(ctx, out, path, opt)
	})
}

const fileHelp = `Usage: uniz file [-bLi] [--mime-type | --mime-encoding] [--] files...
  -b  omit names
  -L  follow symlinks
  -i, --mime  print MIME type and encoding
Read up to 8 KiB per file. Use - to inspect stdin.
`

func runFile(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptionsWithLong("file", args, "biL", "", map[string]bool{"mime": false, "mime-type": false, "mime-encoding": false})
	if err != nil {
		return err
	}
	if len(o.operands) == 0 {
		return usageErr("file: missing file operand")
	}
	out := &outputWriter{w: s.out}
	return forEach(ctx, "file", o.operands, func(name string) error {
		if out.err != nil {
			return nil
		}
		var typ inspect.FileType
		var err error
		if name == "-" {
			typ, err = inspect.Identify(ctx, s.in)
		} else {
			typ, err = inspect.File(ctx, name, o.set['L'])
		}
		if err != nil {
			return err
		}
		value := typ.Description
		switch {
		case o.set['i'] || o.hasLong("mime") || o.hasLong("mime-type") && o.hasLong("mime-encoding"):
			value = typ.MIME + "; charset=" + typ.Encoding
		case o.hasLong("mime-type"):
			value = typ.MIME
		case o.hasLong("mime-encoding"):
			value = typ.Encoding
		}
		if !o.set['b'] {
			value = inspect.Display(name) + ": " + value
		}
		_, err = fmt.Fprintln(out, value)
		return err
	})
}

// inputsReader opens files lazily so a script that quits early does not
// open the rest, and binary rows can span multiple file operands.
type inputsReader struct {
	ctx     context.Context
	stdin   io.Reader
	paths   []string
	current io.Reader
	file    fs.File
}

func (r *inputsReader) close() error {
	if r.file == nil {
		return nil
	}
	err := r.file.Close()
	r.file = nil
	return err
}

func (r *inputsReader) Read(p []byte) (int, error) {
	for {
		if r.current == nil {
			if len(r.paths) == 0 {
				return 0, io.EOF
			}
			name := r.paths[0]
			r.paths = r.paths[1:]
			r.current = r.stdin
			if name != "-" {
				f, err := runenv.Open(r.ctx, name)
				if err != nil {
					return 0, err
				}
				r.file, r.current = f, f
			}
		}
		n, err := r.current.Read(p)
		if err != io.EOF {
			return n, err
		}
		r.current = nil
		if err := r.close(); err != nil {
			return n, err
		}
		if n > 0 {
			return n, nil
		}
	}
}
func inspectInputs(ctx context.Context, s stdio, paths []string, fn func(io.Reader) error) error {
	r := inputsReader{ctx: ctx, stdin: s.in, paths: inputPaths(paths)}
	return errors.Join(fn(&r), r.close())
}
