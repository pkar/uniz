package inspect

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pkar/uniz/internal/search"
)

// SedOptions configures the stream editor.
type SedOptions struct {
	Quiet    bool // Suppress automatic printing.
	Extended bool // Use extended (Go RE2) regular expressions.
}

type address struct {
	n    int64
	last bool
	re   *regexp.Regexp
}

func (a address) match(n int64, last bool, line string) bool {
	switch {
	case a.last:
		return last
	case a.re != nil:
		return a.re.MatchString(line)
	default:
		return a.n == 0 || a.n == n
	}
}

type edit struct {
	from, to               address
	ranged, active, invert bool
	op                     byte
	re                     *regexp.Regexp
	value                  string
	global, print          bool
	nth                    int
}

func (o SedOptions) compile(pattern string, ignoreCase bool) (*regexp.Regexp, error) {
	if !o.Extended {
		bre, err := search.CompileBRE(pattern)
		if !ignoreCase || err != nil {
			return bre, err
		}
		pattern = bre.String()
	}
	if ignoreCase {
		pattern = "(?i)" + pattern
	}
	re, err := regexp.Compile(pattern)
	if err == nil {
		re.Longest()
	}
	return re, err
}

// delimited consumes a regexp or replacement including its closing delimiter.
// Preserve escapes except those protecting the delimiter itself.
func delimited(s *string, delim byte) (string, error) {
	var b strings.Builder
	for len(*s) > 0 {
		c := (*s)[0]
		*s = (*s)[1:]
		if c == delim {
			return b.String(), nil
		}
		if c == '\\' && len(*s) > 0 {
			if (*s)[0] != delim {
				b.WriteByte(c)
			}
			c = (*s)[0]
			*s = (*s)[1:]
		}
		b.WriteByte(c)
	}
	return "", errors.New("unterminated expression")
}

func (o SedOptions) address(s *string) (address, error) {
	*s = strings.TrimLeft(*s, " \t")
	if len(*s) == 0 {
		return address{}, nil
	}
	switch (*s)[0] {
	case '$':
		*s = (*s)[1:]
		return address{last: true}, nil
	case '/':
		*s = (*s)[1:]
		p, err := delimited(s, '/')
		if err != nil {
			return address{}, err
		}
		re, err := o.compile(p, false)
		return address{re: re}, err
	}
	rest := strings.TrimLeft(*s, "0123456789")
	if rest == *s {
		return address{}, nil
	}
	n, err := strconv.ParseInt((*s)[:len(*s)-len(rest)], 10, 64)
	if err != nil || n < 1 {
		return address{}, errors.New("invalid line number")
	}
	*s = rest
	return address{n: n}, nil
}

// substitution consumes the delimiter, pattern, replacement, and flags.
func (e *edit) substitution(s *string, o SedOptions) error {
	if len(*s) == 0 || (*s)[0] == '\\' || (*s)[0] == '\n' || (*s)[0] >= utf8.RuneSelf {
		return errors.New("missing or invalid substitution delimiter")
	}
	delim := (*s)[0]
	*s = (*s)[1:]
	pattern, err := delimited(s, delim)
	if err != nil {
		return err
	}
	e.value, err = delimited(s, delim)
	if err != nil {
		return err
	}
	ignoreCase := false
	for len(*s) > 0 {
		c := (*s)[0]
		switch c {
		case 'g':
			e.global = true
		case 'i', 'I':
			ignoreCase = true
		case 'p':
			e.print = true
		default:
			if c < '0' || c > '9' {
				goto done
			}
			rest := strings.TrimLeft(*s, "0123456789")
			n, err := strconv.Atoi((*s)[:len(*s)-len(rest)])
			if err != nil || n < 1 || e.nth > 0 {
				return errors.New("invalid substitution count")
			}
			e.nth = n
			*s = rest
			continue
		}
		*s = (*s)[1:]
	}
done:
	e.re, err = o.compile(pattern, ignoreCase)
	if err != nil {
		return err
	}
	// Translate sed replacement references into Go's unambiguous ${n}
	// syntax. A literal dollar must never introduce a Go capture.
	var repl strings.Builder
	for i := 0; i < len(e.value); i++ {
		c := e.value[i]
		if c == '&' {
			repl.WriteString("${0}")
			continue
		}
		if c == '\\' && i+1 < len(e.value) {
			i++
			c = e.value[i]
			switch c {
			case 'n':
				c = '\n'
			case 't':
				c = '\t'
			case 'r':
				c = '\r'
			default:
				if c >= '1' && c <= '9' {
					if int(c-'0') > e.re.NumSubexp() {
						return errors.New("invalid replacement capture")
					}
					fmt.Fprintf(&repl, "${%c}", c)
					continue
				}
			}
		}
		if c == '$' {
			repl.WriteByte('$')
		}
		repl.WriteByte(c)
	}
	e.value = repl.String()
	return nil
}

func parseSed(script string, o SedOptions) ([]edit, bool, error) {
	var edits []edit
	var needLast bool
	for {
		script = strings.TrimLeft(script, ";\n \t")
		if len(script) == 0 {
			return edits, needLast, nil
		}
		if script[0] == '#' {
			_, script, _ = strings.Cut(script, "\n")
			continue
		}
		var e edit
		var err error
		e.from, err = o.address(&script)
		if err != nil {
			return nil, false, err
		}
		script = strings.TrimLeft(script, " \t")
		if strings.HasPrefix(script, ",") {
			e.ranged = true
			script = script[1:]
			e.to, err = o.address(&script)
			if err != nil {
				return nil, false, err
			}
			if e.from == (address{}) || e.to == (address{}) {
				return nil, false, errors.New("missing range address")
			}
		}
		needLast = needLast || e.from.last || e.to.last
		script = strings.TrimLeft(script, " \t")
		if strings.HasPrefix(script, "!") {
			e.invert = true
			script = strings.TrimLeft(script[1:], " \t")
		}
		if len(script) == 0 {
			return nil, false, errors.New("missing command")
		}
		e.op = script[0]
		script = script[1:]
		switch e.op {
		case 's':
			if err := e.substitution(&script, o); err != nil {
				return nil, false, err
			}
		case 'd', 'p', 'q', '=':
		case 'a', 'i', 'c':
			e.value, script, _ = strings.Cut(script, "\n")
			e.value = strings.TrimPrefix(strings.TrimLeft(e.value, " \t"), "\\")
			edits = append(edits, e)
			continue
		default:
			return nil, false, fmt.Errorf("unsupported command %q", e.op)
		}
		script = strings.TrimLeft(script, " \t")
		if len(script) > 0 && script[0] != ';' && script[0] != '\n' {
			return nil, false, fmt.Errorf("unexpected character %q", script[0])
		}
		edits = append(edits, e)
	}
}

func (e *edit) selected(n int64, last bool, s string) bool {
	ok := e.active || e.from.match(n, last, s)
	if ok && e.ranged {
		switch {
		case e.to.n > 0:
			e.active = n < e.to.n
		case e.to.last:
			e.active = !last
		default:
			e.active = !e.active || !e.to.match(n, last, s)
		}
	}
	return ok != e.invert
}

func (e *edit) replace(s string) (string, bool) {
	n := max(1, e.nth)
	limit := n
	if e.global {
		limit = -1
	}
	all := e.re.FindAllStringSubmatchIndex(s, limit)
	if len(all) < n {
		return s, false
	}
	var buf []byte
	pos := 0
	for _, m := range all[n-1:] {
		buf = append(buf, s[pos:m[0]]...)
		buf = e.re.ExpandString(buf, e.value, s, m)
		pos = m[1]
	}
	return string(append(buf, s[pos:]...)), true
}

// Sed applies a script to a stream, buffering one line at a time. A final
// unterminated line stays unterminated. Scripts are parsed before reading.
func Sed(ctx context.Context, dst io.Writer, src io.Reader, script string, o SedOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	edits, needLast, err := parseSed(script, o)
	if err != nil {
		return fmt.Errorf("sed: %w", err)
	}
	br := bufio.NewReader(reader{ctx, src})
	w := bufio.NewWriter(dst)
	for n := int64(1); ; n++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		raw, err := br.ReadString('\n')
		if err != nil && err != io.EOF {
			return errors.Join(err, w.Flush())
		}
		if len(raw) == 0 {
			return w.Flush()
		}
		s, nl := strings.CutSuffix(raw, "\n")
		last := err == io.EOF
		if needLast && !last {
			_, err = br.Peek(1)
			if err != nil && err != io.EOF {
				return errors.Join(err, w.Flush())
			}
			last = err == io.EOF
		}
		printLine := func() {
			w.WriteString(s)
			if nl {
				w.WriteByte('\n')
			}
		}
		var appendLines []string
		deleted, quit := false, false
		for i := range edits {
			e := &edits[i]
			if !e.selected(n, last, s) {
				continue
			}
			switch e.op {
			case 's':
				var changed bool
				s, changed = e.replace(s)
				if changed && e.print {
					printLine()
				}
			case 'p':
				printLine()
			case 'd':
				deleted = true
			case 'q':
				quit = true
			case '=':
				fmt.Fprintln(w, n)
			case 'i':
				fmt.Fprintln(w, e.value)
			case 'a':
				appendLines = append(appendLines, e.value)
			case 'c':
				if !e.active || last || e.invert {
					fmt.Fprintln(w, e.value)
				}
				deleted = true
			}
			if deleted || quit {
				break
			}
		}
		if !deleted && !o.Quiet {
			printLine()
		}
		for _, line := range appendLines {
			fmt.Fprintln(w, line)
		}
		if br.Buffered() == 0 || quit || last {
			if err := w.Flush(); err != nil {
				return err
			}
		}
		if quit || last {
			return nil
		}
	}
}
