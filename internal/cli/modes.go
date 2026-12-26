package cli

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/pkar/uniz/internal/fileops"
	"github.com/pkar/uniz/internal/format"
	"github.com/pkar/uniz/internal/mkdir"
	"github.com/pkar/uniz/internal/runenv"
)

func runTouch(ctx context.Context, _ stdio, args []string) error {
	o, err := parseOptions("touch", args, "acm", "dtr")
	if err != nil {
		return err
	}
	if len(o.operands) == 0 {
		return usageErr("touch: missing file operand")
	}
	if len(o.values) > 1 {
		return usageErr("touch: specify at most one of -d, -t, -r")
	}
	now := time.Now()
	opts := fileops.TouchOptions{NoCreate: o.set['c'], AccessOnly: o.set['a'], ModifyOnly: o.set['m'], Time: now}
	switch {
	case o.set['r']:
		ref, err := fileops.Stat(runenv.Path(ctx, o.values['r']), true)
		if err != nil {
			return fmt.Errorf("touch: %w", err)
		}
		if !ref.HasSys && (!opts.ModifyOnly || opts.AccessOnly) {
			return fmt.Errorf("touch: access timestamps unavailable on this platform")
		}
		opts.AccessTime, opts.Time = ref.Atime, ref.Info.ModTime()
	case o.set['d']:
		opts.Time, err = format.ParseDate(o.values['d'], now, time.Local)
	case o.set['t']:
		opts.Time, err = parseTouchStamp(o.values['t'], now)
	}
	if err != nil {
		return usageErr("touch: %v", err)
	}
	return forEach(ctx, "touch", o.operands, func(p string) error {
		return fileops.Touch(ctx, runenv.Path(ctx, p), opts)
	})
}

func parseTouchStamp(s string, now time.Time) (time.Time, error) {
	main, sec, dot := strings.Cut(s, ".")
	if !dot {
		sec = "00"
	}
	switch len(main) {
	case 8:
		main = now.Format("2006") + main
	case 10:
		if main[:2] < "69" {
			main = "20" + main
		} else {
			main = "19" + main
		}
	}
	if len(main) != 12 || len(sec) != 2 || strings.Trim(main+sec, "0123456789") != "" {
		return time.Time{}, fmt.Errorf("invalid timestamp %q", s)
	}
	return time.ParseInLocation("20060102150405", main+sec, now.Location())
}

func runMkdir(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptions("mkdir", args, "pv", "m")
	if err != nil {
		return err
	}
	if len(o.operands) == 0 {
		return usageErr("mkdir: missing operand")
	}
	opts := mkdir.Options{Parents: o.set['p']}
	if spec, ok := o.values['m']; ok {
		change, err := fileops.ParseMode(spec)
		if err != nil {
			return usageErr("mkdir: %v", err)
		}
		mode := change(0777, true)
		opts.Mode = &mode
	}
	out := &outputWriter{w: s.out}
	return forEach(ctx, "mkdir", o.operands, func(name string) error {
		if out.err != nil {
			return nil
		}
		path := runenv.Path(ctx, name)
		if o.set['v'] {
			prefix := strings.TrimSuffix(path, name)
			opts.Report = func(p string) error {
				_, err := fmt.Fprintf(out, "mkdir: created directory '%s'\n", strings.TrimPrefix(p, prefix))
				return err
			}
		}
		return mkdir.Create(ctx, path, opts)
	})
}

func runChmod(ctx context.Context, s stdio, args []string) error {
	var change fileops.ModeChange
	var files []string
	var opts fileops.ChmodOptions
	literal, verbose, changed := false, false, false
	for i := 0; i < len(args); i++ {
		a := args[i]
		option := !literal && strings.HasPrefix(a, "-") && a != "-"
		if option {
			switch a {
			case "--recursive":
				a = "-R"
			case "--changes":
				a = "-c"
			case "--verbose":
				a = "-v"
			}
		}
		switch {
		case option && a == "--":
			literal = true
		case option && (a == "--reference" || strings.HasPrefix(a, "--reference=")):
			if change != nil {
				return usageErr("chmod: specify a mode or --reference")
			}
			name, attached := strings.CutPrefix(a, "--reference=")
			if !attached {
				i++
				if i == len(args) {
					return usageErr("chmod: missing reference")
				}
				name = args[i]
			}
			info, err := os.Stat(runenv.Path(ctx, name))
			if err != nil {
				return fmt.Errorf("chmod: %w", err)
			}
			change = func(fs.FileMode, bool) fs.FileMode { return info.Mode() }
		case option && strings.Trim(a[1:], "Rvc") == "":
			opts.Recursive = opts.Recursive || strings.Contains(a, "R")
			verbose = verbose || strings.Contains(a, "v")
			changed = changed || strings.Contains(a, "c")
		case change == nil:
			c, err := fileops.ParseMode(a)
			if err != nil {
				return usageErr("chmod: %v", err)
			}
			change = c
		case option:
			return usageErr("chmod: unknown option %q", a)
		default:
			files = append(files, a)
		}
	}
	if change == nil || len(files) == 0 {
		return usageErr("chmod: missing operand")
	}
	out := &outputWriter{w: s.out}
	return forEach(ctx, "chmod", files, func(name string) error {
		if out.err != nil {
			return nil
		}
		path := runenv.Path(ctx, name)
		if verbose || changed {
			prefix := strings.TrimSuffix(path, name)
			opts.Report = func(p string, before, after fs.FileMode) error {
				name := strings.TrimPrefix(p, prefix)
				mode := func(m fs.FileMode) string {
					return fmt.Sprintf("%04o (%s)", fileops.RawMode(m)&07777, fileops.ModeString(m)[1:])
				}
				if before != after {
					_, err := fmt.Fprintf(out, "mode of '%s' changed from %s to %s\n", name, mode(before), mode(after))
					return err
				}
				if !changed {
					_, err := fmt.Fprintf(out, "mode of '%s' retained as %s\n", name, mode(after))
					return err
				}
				return nil
			}
		}
		return fileops.Chmod(ctx, path, change, opts)
	})
}
