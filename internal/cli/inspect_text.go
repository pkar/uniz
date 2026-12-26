package cli

import (
	"context"
	"io"
	"strconv"
	"strings"

	"github.com/pkar/uniz/internal/inspect"
	"github.com/pkar/uniz/internal/runenv"
)

const stringsHelp = `Usage: uniz strings [-af] [-n MIN] [-t d|o|x] [--] [files...]
  -a  scan the entire input (default)
  -f  prefix each run with the file name
  -n  minimum printable ASCII run length (default 4)
  -t  show decimal, octal or hex offsets; -o means -t o
`

func runStrings(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptions("strings", args, "afo", "nt")
	if err != nil {
		return err
	}
	var opt inspect.StringsOptions
	if v, ok := o.values['n']; ok {
		opt.Minimum, err = positiveInt("strings", "minimum length", v)
		if err != nil {
			return err
		}
	}
	if o.set['o'] {
		opt.Radix = 8
	}
	if v, ok := o.values['t']; ok {
		opt.Radix = map[string]int{"x": 16, "d": 10, "o": 8}[v]
		if opt.Radix == 0 {
			return usageErr("strings: invalid radix %q", v)
		}
	}
	out := &outputWriter{w: s.out}
	return eachInput(ctx, "strings", inputPaths(o.operands), s.in, out, func(name string, r io.Reader) error {
		if o.set['f'] {
			opt.Name = name
		}
		return inspect.Strings(ctx, out, r, opt)
	})
}

const hexdumpHelp = `Usage: uniz hexdump [-Cbcdovx] [-s SKIP] [-n COUNT] [--] [files...]
  -C  canonical hex with ASCII preview
  -b, -c  octal or character bytes
  -d, -o, -x  decimal, octal or hex (default) native 16-bit words
  -v  show repeated rows
`

func runHexdump(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptions("hexdump", args, "Cbcdovx", "sn")
	if err != nil {
		return err
	}
	opt := inspect.HexdumpOptions{All: o.set['v'], Limited: o.set['n']}
	for _, flag := range "Cbcdox" {
		if o.set[flag] {
			if opt.Format != 0 {
				return usageErr("hexdump: select one format")
			}
			opt.Format = byte(flag)
		}
	}
	if o.set['s'] {
		opt.Skip, err = inspectCount("hexdump", o.values['s'])
		if err != nil {
			return err
		}
	}
	if opt.Limited {
		opt.Limit, err = inspectCount("hexdump", o.values['n'])
		if err != nil {
			return err
		}
	}
	return inspectInputs(ctx, s, o.operands, func(r io.Reader) error { return inspect.Hexdump(ctx, s.out, r, opt) })
}

const xxdHelp = `Usage: uniz xxd [-pru] [-g GROUP] [-c COLS] [-s SKIP] [-l COUNT] [--] [file]
  -p  plain hexadecimal
  -r  reverse contiguous xxd rows or plain hex (-rp) to bytes
  -u  uppercase hex digits
  -g  bytes per group (default 2, 0 disables grouping)
  -c  bytes per row (default 16, plain 30, maximum 4096)
  -s, -l  encoding byte offset and limit, decimal or 0x-prefixed
`

func runXxd(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptions("xxd", args, "pru", "gcsl")
	if err != nil {
		return err
	}
	if len(o.operands) > 1 {
		return usageErr("xxd: expected at most one file")
	}
	opt := inspect.XxdOptions{Plain: o.set['p'], Reverse: o.set['r'], Upper: o.set['u'], Limited: o.set['l']}
	if opt.Reverse && (o.set['s'] || opt.Limited) {
		return usageErr("xxd: -s and -l require encoding mode")
	}
	if v, ok := o.values['c']; ok {
		opt.Columns, err = positiveInt("xxd", "columns", v)
		if err != nil || opt.Columns > 4096 {
			return usageErr("xxd: invalid columns %q", v)
		}
	}
	if v, ok := o.values['g']; ok {
		opt.Group, err = strconv.Atoi(v)
		if err != nil || opt.Group < 0 {
			return usageErr("xxd: invalid grouping %q", v)
		}
		opt.Ungrouped = opt.Group == 0
	}
	if o.set['s'] {
		opt.Skip, err = inspectCount("xxd", o.values['s'])
		if err != nil {
			return err
		}
	}
	if opt.Limited {
		opt.Limit, err = inspectCount("xxd", o.values['l'])
		if err != nil {
			return err
		}
	}
	return inspectInputs(ctx, s, o.operands, func(r io.Reader) error { return inspect.Xxd(ctx, s.out, r, opt) })
}

const columnHelp = `Usage: uniz column [-etx] [-c WIDTH] [-s SEP] [-o OUT] [--] [files...]
  -t  align fields as a table
  -s  literal input separator (implies -t, default whitespace)
  -o  output separator (default two spaces)
  -c  width of non-table listings (default 80)
  -x  fill rows across instead of down
  -e  keep empty lines
`

func runColumn(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptions("column", args, "etx", "cso")
	if err != nil {
		return err
	}
	opt := inspect.ColumnOptions{Table: o.set['t'] || o.set['s'], KeepEmpty: o.set['e'], Across: o.set['x'], Separator: o.values['s'], OutputSeparator: o.values['o']}
	if v, ok := o.values['c']; ok {
		opt.Width, err = positiveInt("column", "width", v)
		if err != nil {
			return err
		}
	}
	return inspectInputs(ctx, s, o.operands, func(r io.Reader) error { return inspect.Column(ctx, s.out, r, opt) })
}

const lookHelp = `Usage: uniz look [-df] [-t TERM] [--] PREFIX [files...]
  -d  ignore characters other than letters, digits and blanks
  -f  ignore case
  -t  truncate PREFIX after the first TERM
Search unsorted input (stdin by default). Exit 1 if no matches.
`

func runLook(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptions("look", args, "df", "t")
	if err != nil {
		return err
	}
	if len(o.operands) == 0 {
		return usageErr("look: missing prefix")
	}
	opt := inspect.LookOptions{Dictionary: o.set['d'], IgnoreCase: o.set['f'], Terminator: o.values['t']}
	out := &outputWriter{w: s.out}
	matched := false
	err = eachInput(ctx, "look", inputPaths(o.operands[1:]), s.in, out, func(_ string, r io.Reader) error {
		n, err := inspect.Look(ctx, out, r, o.operands[0], opt)
		matched = matched || n != 0
		return err
	})
	if err != nil {
		return &ExitError{Code: 2, Err: err}
	}
	if !matched {
		return &ExitError{Code: 1}
	}
	return nil
}

const sedHelp = `Usage: uniz sed [-nE] [-e SCRIPT]... [-f FILE]... [--] [SCRIPT] [files...]
  -n  suppress automatic printing
  -E, -r  extended regular expressions (default basic)
  -e  add a script; -f reads scripts from a file
Addresses: N, $, /pattern/, start,end and !. Commands: p d q = a i c and
s/pattern/replacement/[gipN]. Use & or backslash-digit captures in replacements.
Commands may be separated by semicolons or newlines. a/i/c take the rest of a line.
`

func runSed(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptions("sed", args, "nEr", "ef")
	if err != nil {
		return err
	}
	opt := inspect.SedOptions{Extended: o.set['E'] || o.set['r'], Quiet: o.set['n']}
	scripts := o.lists['e']
	for _, name := range o.lists['f'] {
		var body []byte
		if name == "-" {
			body, err = io.ReadAll(s.in)
		} else {
			body, err = runenv.ReadFile(ctx, name)
		}
		if err != nil {
			return err
		}
		scripts = append(scripts, string(body))
	}
	if len(scripts) == 0 {
		if len(o.operands) == 0 {
			return usageErr("sed: missing script")
		}
		scripts, o.operands = o.operands[:1], o.operands[1:]
	}
	return inspectInputs(ctx, s, o.operands, func(r io.Reader) error { return inspect.Sed(ctx, s.out, r, strings.Join(scripts, "\n"), opt) })
}
