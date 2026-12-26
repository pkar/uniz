package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pkar/uniz/internal/extras"
	"github.com/pkar/uniz/internal/runenv"
)

func registerExtras() {
	add := func(name, summary, usage string, fn func(context.Context, stdio, []string) error) {
		registry[name] = command{summary, "Usage: uniz " + name + " " + usage + "\n", name == "watch", fn}
	}
	add("json", "format or query JSON", "[-cr] [-p dotted.path] [files...]\n  -c compact output, -r unquoted strings, -p field or zero-based array path", runJSON)
	add("csv", "read and project CSV records", "[-Hj] [-d DELIM] [-o DELIM] [-f LIST] [files...]\n  -H names in first row, -j JSON lines, -f comma-separated names or 1-based columns", runCSV)
	for _, name := range []string{"urlencode", "urldecode"} {
		add(name, "transform URL values", "[-p] [values...]\n  -p path segment instead of query. Without arguments read one value from stdin.", runURL(name))
	}
	for _, name := range []string{"which", "whereis"} {
		add(name, "locate programs on PATH", "[-a] names...\n  -a show every match. whereis also checks source and manual directories.", runLocate(name))
	}
	add("uuidgen", "generate random UUIDs", "[-u] [-n COUNT]\n  -u uppercase, -n number of UUIDs", runUUID)
	add("cal", "print Gregorian calendars", "[-m] [[month] year]\n  -m start weeks on Monday. Default is the current month.", runCal)
	add("factor", "print prime factors", "[nonnegative integers...]\nRead decimal unsigned 64-bit integers from operands or stdin.", runFactor)
	add("watch", "repeat a built-in command", "[-n SECONDS] [-c COUNT] command [arguments...]\nRepeat every 2 seconds by default. Stop on first failure or cancellation.", runWatch)
	for _, name := range []string{"host", "dig"} {
		add(name, "look up DNS records", "[-t TYPE] [+short] name [TYPE]\nSystem resolver. Types A, AAAA, IP, MX, NS, PTR, CNAME, TXT.", runLookup(name))
	}
	add("http", "fetch an HTTP response", "[-iI] [-H 'Name: value'] [-T SECONDS] URL\n  -i include response headers, -I headers only, -T timeout (default 30)", runHTTP("http"))
	add("wget", "download an HTTP resource", "[-q] [-O FILE] [-H 'Name: value'] [-T SECONDS] URL\n  -O - writes to stdout. By default replace the URL basename on success.", runHTTP("wget"))
}

func runJSON(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptions("json", args, "cr", "p")
	if err != nil {
		return err
	}
	out := &outputWriter{w: s.out}
	return eachInput(ctx, "json", inputPaths(o.operands), s.in, out, func(_ string, r io.Reader) error {
		return extras.JSON(ctx, out, r, extras.JSONOptions{Raw: o.set['r'], Compact: o.set['c'], Path: o.values['p']})
	})
}
func runCSV(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptions("csv", args, "Hj", "dof")
	if err != nil {
		return err
	}
	opts := extras.CSVOptions{Header: o.set['H'], JSON: o.set['j']}
	if o.set['f'] {
		opts.Columns = strings.Split(o.values['f'], ",")
	}
	for _, k := range "do" {
		if v, ok := o.values[k]; ok {
			d, n := utf8.DecodeRuneInString(v)
			if n != len(v) || d == utf8.RuneError || strings.ContainsRune("\r\n\"\x00", d) {
				return usageErr("csv: invalid delimiter")
			}
			if k == 'd' {
				opts.Delimiter = d
			} else {
				opts.OutputDelimiter = d
			}
		}
	}
	out := &outputWriter{w: s.out}
	return eachInput(ctx, "csv", inputPaths(o.operands), s.in, out, func(_ string, r io.Reader) error { return extras.CSV(ctx, out, r, opts) })
}
func runURL(name string) func(context.Context, stdio, []string) error {
	return func(ctx context.Context, s stdio, args []string) error {
		o, err := parseOptions(name, args, "p", "")
		if err != nil {
			return err
		}
		if len(o.operands) == 0 {
			v, err := extras.ReadValue(ctx, s.in)
			if err != nil {
				return err
			}
			o.operands = []string{v}
		}
		for _, v := range o.operands {
			val, err := extras.URL(v, name == "urldecode", o.set['p'])
			if err != nil {
				return err
			}
			if _, err = fmt.Fprintln(s.out, val); err != nil {
				return err
			}
		}
		return nil
	}
}
func runLocate(name string) func(context.Context, stdio, []string) error {
	return func(ctx context.Context, s stdio, args []string) error {
		o, err := parseOptions(name, args, "a", "")
		if err != nil {
			return err
		}
		if len(o.operands) == 0 {
			return usageErr("%s: missing program", name)
		}
		missing := false
		for _, arg := range o.operands {
			matches, err := extras.Locate(ctx, arg, name == "whereis")
			if err != nil && !errors.Is(err, extras.ErrMissing) {
				return err
			}
			if name == "whereis" {
				if _, err = fmt.Fprintln(s.out, strings.TrimSpace(arg+": "+strings.Join(matches, " "))); err != nil {
					return err
				}
				continue
			}
			if len(matches) == 0 {
				missing = true
				continue
			}
			for _, p := range matches {
				if _, err = fmt.Fprintln(s.out, p); err != nil {
					return err
				}
				if !o.set['a'] {
					break
				}
			}
		}
		if missing {
			return &ExitError{Code: 1}
		}
		return nil
	}
}
func runUUID(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptions("uuidgen", args, "u", "n")
	if err != nil {
		return err
	}
	if len(o.operands) > 0 {
		return usageErr("uuidgen: unexpected operand")
	}
	n := 1
	if o.set['n'] {
		n, err = positiveInt("uuidgen", "count", o.values['n'])
		if err != nil {
			return err
		}
	}
	for range n {
		if err := ctx.Err(); err != nil {
			return err
		}
		v := extras.UUID()
		if o.set['u'] {
			v = strings.ToUpper(v)
		}
		if _, err = fmt.Fprintln(s.out, v); err != nil {
			return err
		}
	}
	return nil
}
func runCal(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptions("cal", args, "m", "")
	if err != nil {
		return err
	}
	year, m, _ := time.Now().Date()
	last := m
	a := o.operands
	if len(a) > 2 {
		return usageErr("cal: expected [[month] year]")
	}
	if len(a) > 0 {
		year, err = strconv.Atoi(a[len(a)-1])
		if err != nil {
			return usageErr("cal: invalid year")
		}
		m, last = 1, 12
	}
	if len(a) == 2 {
		month, err := strconv.Atoi(a[0])
		if err != nil {
			return usageErr("cal: invalid month")
		}
		m, last = time.Month(month), time.Month(month)
	}
	for ; m <= last; m++ {
		v, err := extras.Calendar(year, m, o.set['m'])
		if err != nil {
			return usageErr("cal: %v", err)
		}
		if m != last {
			v += "\n"
		}
		if _, err = io.WriteString(s.out, v); err != nil {
			return err
		}
	}
	return nil
}
func runFactor(ctx context.Context, s stdio, args []string) error {
	o, err := parseOptions("factor", args, "", "")
	if err != nil {
		return err
	}
	emit := func(v string) error {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			return fmt.Errorf("factor: invalid number %q", v)
		}
		return extras.PrintFactors(ctx, s.out, n)
	}
	if len(o.operands) == 0 {
		sc := bufio.NewScanner(s.in)
		sc.Split(bufio.ScanWords)
		for sc.Scan() {
			if err := emit(sc.Text()); err != nil {
				return err
			}
		}
		return sc.Err()
	}
	for _, v := range o.operands {
		if err := emit(v); err != nil {
			return err
		}
	}
	return nil
}
func runWatch(ctx context.Context, s stdio, args []string) error {
	interval, count := 2*time.Second, 0
	for len(args) > 0 && strings.HasPrefix(args[0], "-") && args[0] != "--version" {
		flag := args[0]
		args = args[1:]
		if flag == "--" {
			break
		}
		if len(flag) < 2 || !strings.ContainsAny(flag[1:2], "nc") {
			return usageErr("watch: invalid option %q", flag)
		}
		v := flag[2:]
		if v == "" {
			if len(args) == 0 {
				return usageErr("watch: missing value")
			}
			v, args = args[0], args[1:]
		}
		var err error
		if flag[1] == 'n' {
			interval, err = parseInterval("watch", v)
			if err != nil || interval <= 0 {
				return usageErr("watch: invalid interval")
			}
		} else {
			count, err = positiveInt("watch", "count", v)
			if err != nil {
				return err
			}
		}
	}
	if len(args) == 0 || args[0] == "watch" {
		return usageErr("watch: expected a built-in command")
	}
	// Restrict nested execution to a built-in, even when the parent
	// allows process wrappers such as env to launch external programs.
	cfg := runenv.Get(ctx)
	if cfg.Allow == nil {
		cfg.Allow = []string{args[0]}
	}
	ctx = runenv.With(ctx, cfg)
	return extras.Watch(ctx, interval, count, func(ctx context.Context) error {
		return Run(ctx, args, s.in, s.out, s.err, s.version)
	})
}
func runLookup(name string) func(context.Context, stdio, []string) error {
	return func(ctx context.Context, s stdio, args []string) error {
		o, err := parseOptions(name, args, "", "t")
		if err != nil {
			return err
		}
		short := false
		var a []string
		for _, arg := range o.operands {
			if arg == "+short" {
				short = true
			} else {
				a = append(a, arg)
			}
		}
		if len(a) == 0 || len(a) > 2 {
			return usageErr("%s: expected name and optional record type", name)
		}
		kind := strings.ToUpper(o.values['t'])
		if len(a) == 2 {
			kind = strings.ToUpper(a[1])
		}
		if kind == "" {
			kind = "A"
			if name == "host" {
				kind = "IP"
				if net.ParseIP(a[0]) != nil {
					kind = "PTR"
				}
			}
		}
		rows, err := extras.Lookup(ctx, a[0], kind)
		if err != nil {
			return err
		}
		for _, v := range rows {
			if !short {
				v = a[0] + "\t" + kind + "\t" + v
			}
			if _, err = fmt.Fprintln(s.out, v); err != nil {
				return err
			}
		}
		return nil
	}
}
func runHTTP(name string) func(context.Context, stdio, []string) error {
	return func(ctx context.Context, s stdio, args []string) error {
		flags, values := "iI", "HT"
		if name == "wget" {
			flags, values = "q", "HOT"
		}
		o, err := parseOptions(name, args, flags, values)
		if err != nil {
			return err
		}
		if len(o.operands) != 1 {
			return usageErr("%s: expected one URL", name)
		}
		opts := extras.HTTPOptions{Head: o.set['I'], IncludeHeaders: o.set['i'], Headers: make(http.Header)}
		for _, h := range o.lists['H'] {
			k, v, ok := strings.Cut(h, ":")
			if !ok || k == "" {
				return usageErr("invalid header")
			}
			opts.Headers.Add(k, strings.TrimSpace(v))
		}
		if o.set['T'] {
			opts.Timeout, err = parseInterval(name, o.values['T'])
			if err != nil {
				return err
			}
		}
		address := o.operands[0]
		fetch := func(w io.Writer) error { return extras.Fetch(ctx, w, address, opts) }
		if name == "http" || o.values['O'] == "-" {
			return fetch(s.out)
		}
		dest := o.values['O']
		if !o.set['O'] {
			u, err := url.Parse(address)
			if err != nil {
				return err
			}
			dest = path.Base(u.Path)
			if strings.HasSuffix(u.Path, "/") || dest == "." || dest == ".." {
				dest = "index.html"
			}
			if strings.ContainsAny(dest, "\\:") {
				return usageErr("wget: use -O for this URL")
			}
		}
		return writeOutputFile(ctx, dest, fetch)
	}
}
