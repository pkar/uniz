package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

type xargsOptions struct {
	nul, noEmpty, trace            bool
	maxArgs, maxLines, limit, jobs int
	replace                        string
}

func parseXargs(args []string) (xargsOptions, []string, error) {
	opts := xargsOptions{limit: 128 * 1024, jobs: 1}
	for len(args) > 0 && strings.HasPrefix(args[0], "-") && args[0] != "-" {
		a := args[0]
		args = args[1:]
		if a == "--" {
			break
		}
		if strings.HasPrefix(a, "--") {
			name, value, attached := strings.Cut(a[2:], "=")
			flag, ok := map[string]string{
				"null": "0", "max-args": "n", "max-lines": "L", "max-procs": "P",
				"max-chars": "s", "replace": "I", "no-run-if-empty": "r", "verbose": "t",
			}[name]
			if !ok || attached && (strings.Contains("0rt", flag) || value == "") {
				return opts, nil, usageErr("xargs: invalid option %q", a)
			}
			a = "-" + flag + value
		}
		for i := 1; i < len(a); i++ {
			flag := a[i]
			switch flag {
			case '0':
				opts.nul = true
			case 'r':
				opts.noEmpty = true
			case 't':
				opts.trace = true
			case 'I', 'n', 's', 'P', 'L':
				v := a[i+1:]
				i = len(a)
				if v == "" && len(args) > 0 {
					v, args = args[0], args[1:]
				}
				if v == "" {
					return opts, nil, usageErr("xargs: -%c requires a value", flag)
				}
				if flag == 'I' {
					opts.replace = v
					continue
				}
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 || n == 0 && flag != 'P' {
					return opts, nil, usageErr("xargs: invalid number %q for -%c", v, flag)
				}
				switch flag {
				case 'n':
					opts.maxArgs = n
				case 'L':
					opts.maxLines = n
				case 's':
					opts.limit = n
				case 'P':
					opts.jobs = n
				}
			default:
				return opts, nil, usageErr("xargs: unknown option -%c", flag)
			}
		}
	}
	if opts.jobs == 0 {
		opts.jobs = runtime.GOMAXPROCS(0)
	}
	return opts, args, nil
}

// xargsRead emits words and logical line boundaries separately. This lets
// -n and -s dispatch a batch without waiting for a newline or EOF.
func xargsRead(ctx context.Context, r io.Reader, o xargsOptions, word func(string) error, endLine func() error) error {
	in := bufio.NewReader(r)
	var b strings.Builder
	var quote byte
	started, escape, trailing := false, false, false
	flush := func() error {
		if !started {
			return nil
		}
		item := b.String()
		b.Reset()
		started = false
		return word(item)
	}
	for {
		if b.Len() > o.limit {
			return errors.New("xargs: input item too long")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		c, err := in.ReadByte()
		if err == io.EOF {
			if quote != 0 {
				return errors.New("xargs: unmatched quote")
			}
			if err := flush(); err != nil {
				return err
			}
			return endLine()
		}
		if err != nil {
			return fmt.Errorf("xargs: %w", err)
		}
		switch {
		case o.nul:
			started = true
			if c != 0 {
				b.WriteByte(c)
				continue
			}
			if err := flush(); err != nil {
				return err
			}
			if err := endLine(); err != nil {
				return err
			}
		case escape:
			escape, trailing = false, false
			b.WriteByte(c)
		case quote != 0:
			switch c {
			case quote:
				quote = 0
			case '\n':
				return errors.New("xargs: unmatched quote")
			default:
				b.WriteByte(c)
			}
		case c == '\n':
			if err := flush(); err != nil {
				return err
			}
			if !trailing || o.replace != "" {
				if err := endLine(); err != nil {
					return err
				}
			}
			trailing = false
		case c == ' ' || c == '\t':
			if o.replace != "" {
				if started {
					b.WriteByte(c)
				}
				continue
			}
			trailing = true
			if err := flush(); err != nil {
				return err
			}
		default:
			started, trailing = true, false
			switch c {
			case 0:
				return errors.New("xargs: NUL in input (use -0)")
			case '\\':
				escape = true
			case '\'', '"':
				quote = c
			default:
				b.WriteByte(c)
			}
		}
	}
}

func xargsBatch(ctx context.Context, r io.Reader, program []string, o xargsOptions, send func([]string) error) error {
	base := 0
	for _, arg := range program {
		base += len(arg) + 1
	}
	if base > o.limit && o.replace == "" {
		return errors.New("xargs: command exceeds size limit")
	}
	size, lines := base, 0
	sawItem, inLine := false, false
	var items []string
	flush := func() error {
		if len(items) == 0 {
			return nil
		}
		batch := append(append([]string(nil), program...), items...)
		items, size, lines, inLine = nil, base, 0, false
		return send(batch)
	}
	word := func(item string) error {
		sawItem = true
		if o.replace != "" {
			batch := make([]string, len(program))
			remaining := o.limit
			for i, arg := range program {
				// Check the expanded length before allocating the result.
				n := strings.Count(arg, o.replace)
				remaining -= len(arg) - n*len(o.replace) + 1
				if remaining < 0 || n > 0 && len(item) > remaining/n {
					return errors.New("xargs: replacement exceeds size limit")
				}
				remaining -= n * len(item)
				batch[i] = strings.ReplaceAll(arg, o.replace, item)
			}
			return send(batch)
		}
		length := len(item) + 1
		if length > o.limit-base {
			return errors.New("xargs: argument exceeds size limit")
		}
		if length > o.limit-size {
			if err := flush(); err != nil {
				return err
			}
		}
		items = append(items, item)
		inLine = true
		size += length
		if len(items) == o.maxArgs || size == o.limit {
			return flush()
		}
		return nil
	}
	endLine := func() error {
		if inLine {
			lines++
			inLine = false
		}
		if o.maxLines > 0 && lines == o.maxLines {
			return flush()
		}
		return nil
	}
	if err := xargsRead(ctx, r, o, word, endLine); err != nil {
		return err
	}
	if !sawItem && !o.noEmpty && o.replace == "" {
		return send(program)
	}
	return flush()
}

// All child output shares a lock. Config streams may refer to the same
// non-thread-safe buffer, including for stdout and stderr.
type xargsWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (w xargsWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.w.Write(p)
}

func runXargs(ctx context.Context, s stdio, args []string) error {
	o, program, err := parseXargs(args)
	if err != nil {
		return err
	}
	builtin := len(program) == 0
	if builtin {
		program = []string{"echo"}
	}
	if o.jobs > 1 {
		mu := new(sync.Mutex)
		s.out, s.err = &xargsWriter{mu, s.out}, &xargsWriter{mu, s.err}
	}
	run := func(argv []string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if o.trace {
			if _, err := fmt.Fprintln(s.err, strings.Join(argv, " ")); err != nil {
				return err
			}
		}
		if builtin {
			return runEcho(ctx, s, argv[1:])
		}
		var signal int
		p := process{argv: argv, done: func(cmd *exec.Cmd) { signal, _ = childSignal(cmd.ProcessState) }}
		err := p.run(ctx, s, "xargs")
		var exit *ExitError
		if !errors.As(err, &exit) || exit.Err != nil {
			return err
		}
		switch {
		case signal != 0:
			return &ExitError{Code: 125, Err: fmt.Errorf("xargs: %s: terminated by signal %d", argv[0], signal)}
		case exit.Code == 255:
			return &ExitError{Code: 124, Err: fmt.Errorf("xargs: %s: exited with status 255, aborting", argv[0])}
		default:
			return &ExitError{Code: 123}
		}
	}
	var failed bool
	collect := func(err error) error {
		if e, ok := err.(*ExitError); ok && e.Code == 123 {
			failed = true
			return nil
		}
		return err
	}
	// Limit live commands without allocating based on the user's -P value.
	done := make(chan error)
	active := 0
	send := func(batch []string) error {
		if o.jobs == 1 {
			return collect(run(batch))
		}
		for active > 0 {
			select {
			case err := <-done:
				active--
				if err := collect(err); err != nil {
					return err
				}
				continue
			default:
			}
			if active == o.jobs {
				active--
				if err := collect(<-done); err != nil {
					return err
				}
			}
			break
		}
		active++
		go func() { done <- run(batch) }()
		return nil
	}
	err = xargsBatch(ctx, s.in, program, o, send)
	for ; active > 0; active-- {
		if e := collect(<-done); err == nil {
			err = e
		}
	}
	if err == nil && failed {
		return &ExitError{Code: 123}
	}
	return err
}
