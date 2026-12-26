// Package cli implements argument handling independently of process globals.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/pkar/uniz/internal/ls"
	"github.com/pkar/uniz/internal/runenv"
	"github.com/pkar/uniz/internal/sysinfo"
)

const lsHelp = `Usage: uniz ls [-aACdFghilnoprRStx1] [-w WIDTH] [--si] [--full] [--color[=WHEN]] [--] [paths...]

  -a  include hidden entries, including . and ..
  -A  include hidden entries, except . and ..
  -l  show mode, byte size, modification time, and symlink target
  --full, --author  long listing with link count, owner and group
  -n  long listing with numeric owner and group
  -g  long listing without owner
  -o  long listing without group
  -i  print the inode number
  -F  mark directories /, links @, executables *, pipes |, sockets =
  -p  append / only to directories
  -C  list in columns down the page
  -x  list in columns across the page
  -w WIDTH  width in characters (default COLUMNS or 80)
  --color[=WHEN]  use ANSI colors (always, auto on a terminal, never)
  -d  list directories themselves, even with -R
  -h  with -l, show sizes like 1.1K and 15M (powers of 1024)
  --si  with -l, show sizes like 1.1k and 15M (powers of 1000)
  -r  reverse the sort order
  -R  recursively list subdirectories
  -S  sort by size, largest first
  -t  sort by modification time, newest first
  -1  one entry per line (the default)
  --  treat remaining arguments as paths

Short options may be combined and may appear after paths.
The last of -S and -t wins, as does the last of -h and --si.
Symlinks are listed without following them. Default path: current directory.
`

// UsageError indicates invalid command arguments.
type UsageError struct{ Message string }

func (e *UsageError) Error() string { return e.Message }

// CheckCommand validates policy before a pipeline starts and on nested dispatch.
func CheckCommand(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return nil
	}
	name := args[0]
	switch name {
	case "help", "--help", "-h", "--version":
		return nil
	}
	cfg := runenv.Get(ctx)
	if cfg.Allow != nil && !slices.Contains(cfg.Allow, name) {
		return fmt.Errorf("%s: %w", name, runenv.ErrDenied)
	}
	if _, ok := registry[name]; !ok {
		return usageErr("unknown command %q", name)
	}
	if cfg.FS != nil {
		switch name {
		case "pwd", "find", "stat", "du", "gzip", "gunzip", "zcat", "ls", "basename", "dirname", "echo", "printf", "true", "false", "yes", "seq", "sleep", "printenv", "env",
			"wc", "cat", "head", "tail", "grep", "sort", "uniq", "cut", "tr", "paste", "nl", "tac", "rev", "fold", "base64", "base32", "fmt", "expand", "unexpand", "comm", "join", "od", "shuf", "tsort", "cksum", "md5sum", "sha1sum", "sha224sum", "sha256sum", "sha384sum", "sha512sum",
			"diff", "cmp", "tree", "file", "strings", "hexdump", "xxd", "sed", "column", "look", "json", "csv", "urlencode", "urldecode", "uuidgen", "factor", "cal", "watch":
		default:
			return fmt.Errorf("%s: %w", name, runenv.ErrRestricted)
		}
	}
	return nil
}

// Run dispatches a command without exiting or printing errors.
func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, version string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := CheckCommand(ctx, args); err != nil {
		return err
	}
	print := func(s string) error {
		_, err := io.WriteString(stdout, s)
		return err
	}
	if len(args) == 0 {
		return print(mainHelp())
	}
	switch args[0] {
	case "help", "-h", "--help":
		return print(mainHelp())
	case "--version":
		return print("uniz " + version + "\n")
	}
	cmd, ok := registry[args[0]]
	if !ok {
		return &UsageError{Message: fmt.Sprintf("unknown command %q", args[0])}
	}
	if wantsHelp(args[1:], cmd.literal) {
		return print(cmd.usage + aliasHelp(args[0]))
	}
	return cmd.run(ctx, stdio{in: stdin, out: stdout, err: stderr, version: version}, args[1:])
}

func runLs(ctx context.Context, s stdio, args []string) error {
	var opts ls.Options
	if v, ok := runenv.Lookup(ctx, "COLUMNS"); ok {
		opts.Width, _ = strconv.Atoi(v)
	}
	var paths []string
	literal := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if literal || arg == "-" || !strings.HasPrefix(arg, "-") {
			paths = append(paths, arg)
			continue
		}
		if arg == "--" {
			literal = true
			continue
		}
		switch arg {
		case "--si":
			opts.SI, opts.Human = true, false
			continue
		case "--full", "--author":
			opts.Full, opts.Long, opts.Columns = true, true, false
			continue
		case "--color", "--color=always":
			opts.Color = true
			continue
		case "--color=never":
			opts.Color = false
			continue
		case "--color=auto":
			opts.Color = false
			if f, ok := s.out.(*os.File); ok {
				_, err := sysinfo.TerminalName(f)
				opts.Color = err == nil
			}
			continue
		}
		if strings.HasPrefix(arg, "--") {
			name, v, attached := strings.Cut(arg[2:], "=")
			f, ok := aliases["ls"][name]
			if !ok || attached && (f != 'w' || v == "") {
				return usageErr("ls: unknown option %q", arg)
			}
			arg = "-" + string(f) + v
		}
	flags:
		for j, flag := range arg[1:] {
			switch flag {
			case 'a':
				opts.All = true
			case 'A':
				opts.AlmostAll = true
			case 'l':
				opts.Long, opts.Columns = true, false
			case 'n', 'g', 'o':
				opts.Long, opts.Full, opts.Columns = true, true, false
				opts.Numeric = opts.Numeric || flag == 'n'
				opts.OmitOwner = opts.OmitOwner || flag == 'g'
				opts.OmitGroup = opts.OmitGroup || flag == 'o'
			case 'i':
				opts.Inode = true
			case 'F', 'p':
				opts.Classify, opts.Slash = flag == 'F', flag == 'p'
			case 'C', 'x':
				opts.Columns, opts.Across, opts.Long = true, flag == 'x', false
			case 'w':
				v := arg[j+2:]
				if v == "" && i+1 < len(args) {
					i++
					v = args[i]
				}
				width, err := strconv.Atoi(v)
				if err != nil || width < 1 {
					return usageErr("ls: invalid width %q", v)
				}
				opts.Width = width
				break flags
			case 'h':
				opts.Human, opts.SI = true, false
			case 'd':
				opts.Directory = true
			case 'r':
				opts.Reverse = true
			case 'R':
				opts.Recursive = true
			case 'S':
				opts.SortSize, opts.SortTime = true, false
			case 't':
				opts.SortTime, opts.SortSize = true, false
			case '1':
				opts.Columns = false
			default:
				return &UsageError{Message: fmt.Sprintf("ls: unknown option %q", arg)}
			}
		}
	}
	if err := ls.RunContext(ctx, &outputWriter{w: s.out}, paths, opts); err != nil {
		return fmt.Errorf("ls: %w", err)
	}
	return nil
}
