package cli

import (
	"context"
	"io"

	"github.com/pkar/uniz/internal/pathutil"
)

const basenameHelp = `Usage: uniz basename [-z] [--] name [suffix]
       uniz basename [-az] [-s suffix] [--] names...
  -a       treat each operand as a separate path
  -s TEXT  remove TEXT from the end of each basename (implies -a)
  -z       terminate results with NUL instead of newline
A suffix equal to the entire basename is not removed.
`
const dirnameHelp = `Usage: uniz dirname [-z] [--] names...
Print the directory portion of each Unix path, one per line.
  -z  terminate results with NUL instead of newline
No filesystem access or dot-component normalization is performed.
`
const mkdirHelp = `Usage: uniz mkdir [-pv] [-m MODE] [--] directories...
  -p       create missing parents and accept existing directories
  -v       print each newly created directory
  -m MODE  set octal or symbolic permissions on new leaf directories
Existing directories keep their permissions. The default is 0777 filtered by umask.
`

func runPathCommand(ctx context.Context, command string, args []string, stdout io.Writer) error {
	flags, values := "z", ""
	if command == "basename" {
		flags, values = "az", "s"
	}
	o, err := parseOptions(command, args, flags, values)
	if err != nil {
		return err
	}
	if len(o.operands) == 0 {
		return usageErr("%s: missing operand", command)
	}
	transform := pathutil.DirName
	if command == "basename" {
		suffix := o.values['s']
		if !o.set['a'] && !o.set['s'] {
			if len(o.operands) > 2 {
				return usageErr("basename: too many operands")
			}
			if len(o.operands) == 2 {
				suffix, o.operands = o.operands[1], o.operands[:1]
			}
		}
		transform = func(path string) string { return pathutil.BaseName(path, suffix) }
	}
	term := "\n"
	if o.set['z'] {
		term = "\x00"
	}
	out := &outputWriter{w: stdout}
	for _, path := range o.operands {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := io.WriteString(out, transform(path)+term); err != nil {
			return err
		}
	}
	return nil
}
