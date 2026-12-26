// Package search implements grep-style matching and find-style walking.
package search

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"regexp/syntax"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Syntax selects how grep patterns are read.
type Syntax int

// Pattern syntaxes.
const (
	Basic    Syntax = iota // POSIX basic regular expressions (grep default)
	Extended               // POSIX extended regular expressions (grep -E)
	Fixed                  // literal strings (grep -F)
)

// PatternOptions controls Compile.
type PatternOptions struct {
	Syntax     Syntax
	IgnoreCase bool
	Word       bool // Match only whole words (letters, digits, underscore).
	Line       bool // Match only whole lines.
}

// Matcher matches lines against one or more patterns.
type Matcher struct {
	re   *regexp.Regexp
	word bool
}

// Compile builds a Matcher that matches when any pattern matches. An empty
// pattern matches every line; no patterns match nothing. Back-references are not supported because Go's
// RE2 engine has none. Matching is leftmost-longest, as in POSIX.
func Compile(patterns []string, opts PatternOptions) (*Matcher, error) {
	if len(patterns) == 0 { // e.g. grep -f with an empty file: match nothing
		return &Matcher{re: regexp.MustCompile(`[^\x00-\x{10FFFF}]`)}, nil
	}
	alts := make([]string, len(patterns))
	for i, p := range patterns {
		var expr string
		var err error
		switch opts.Syntax {
		case Fixed:
			expr = regexp.QuoteMeta(p)
		case Extended:
			expr, err = translate(p, true)
		default:
			expr, err = translate(p, false)
		}
		if err == nil {
			_, err = regexp.Compile(expr)
		}
		if err != nil {
			var syntaxErr *syntax.Error
			if errors.As(err, &syntaxErr) {
				err = fmt.Errorf("invalid pattern %q: %s", p, syntaxErr.Code)
			}
			return nil, err
		}
		alts[i] = "(?:" + expr + ")"
	}
	expr := strings.Join(alts, "|")
	if opts.Line {
		expr = "^(?:" + expr + ")$"
	}
	if opts.IgnoreCase {
		expr = "(?i)" + expr
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return nil, err
	}
	re.Longest()
	return &Matcher{re: re, word: opts.Word && !opts.Line}, nil
}

// CompileBRE compiles one POSIX basic regular expression to a leftmost-longest
// RE2 regexp, as used by expr and csplit.
func CompileBRE(p string) (*regexp.Regexp, error) {
	expr, err := translate(p, false)
	if err == nil {
		var re *regexp.Regexp
		if re, err = regexp.Compile(expr); err == nil {
			re.Longest()
			return re, nil
		}
	}
	var syntaxErr *syntax.Error
	if errors.As(err, &syntaxErr) {
		err = fmt.Errorf("invalid pattern %q: %s", p, syntaxErr.Code)
	}
	return nil, err
}

// translate converts a POSIX basic or extended expression to RE2 syntax,
// supporting the GNU extensions \< \> \b \B \w \W \s \S.
func translate(p string, extended bool) (string, error) {
	var b strings.Builder
	atStart := true // where '*' is literal (BRE) and '^' is an anchor
	for i := 0; i < len(p); i++ {
		c := p[i]
		start := atStart
		atStart = false
		switch {
		case c == '[':
			j := bracketEnd(p, i)
			if j < 0 {
				return "", fmt.Errorf("unmatched [ in %q", p)
			}
			b.WriteString(bracket(p[i : j+1]))
			i = j
		case c == '\\':
			if i+1 >= len(p) {
				return "", fmt.Errorf("trailing backslash in %q", p)
			}
			i++
			e := p[i]
			switch {
			case e >= '1' && e <= '9':
				return "", fmt.Errorf("back-references are not supported: \\%c", e)
			case e == '<' || e == '>':
				b.WriteString(`\b`)
			case strings.IndexByte("bBwWsS", e) >= 0:
				b.WriteByte('\\')
				b.WriteByte(e)
			case !extended && strings.IndexByte("(){}|+?", e) >= 0:
				b.WriteByte(e)
				atStart = e == '(' || e == '|'
			default:
				b.WriteString(regexp.QuoteMeta(string(e)))
			}
		case c == '^':
			if start || extended {
				b.WriteByte('^')
				atStart = true
			} else {
				b.WriteString(`\^`)
			}
		case c == '$':
			end := i+1 == len(p) || !extended && (strings.HasPrefix(p[i+1:], `\)`) || strings.HasPrefix(p[i+1:], `\|`))
			if end || extended {
				b.WriteByte('$')
			} else {
				b.WriteString(`\$`)
			}
		case c == '*' && start:
			b.WriteString(`\*`)
		case strings.IndexByte("(){}|+?", c) >= 0:
			if extended {
				if c == '{' && !validInterval(p[i:]) {
					b.WriteString(`\{`)
					continue
				}
				b.WriteByte(c)
				atStart = c == '(' || c == '|'
			} else {
				b.WriteString(regexp.QuoteMeta(string(c)))
			}
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), nil
}

func validInterval(s string) bool {
	end := strings.IndexByte(s, '}')
	if end < 0 {
		return false
	}
	lo, hi, comma := strings.Cut(s[1:end], ",")
	if _, err := strconv.Atoi(lo); err != nil {
		return false
	}
	if comma && hi != "" {
		_, err := strconv.Atoi(hi)
		return err == nil
	}
	return true
}

// bracketEnd returns the index of the ']' closing the bracket expression at i.
func bracketEnd(p string, i int) int {
	j := i + 1
	if j < len(p) && p[j] == '^' {
		j++
	}
	if j < len(p) && p[j] == ']' {
		j++
	}
	for ; j < len(p); j++ {
		if p[j] == '[' && j+1 < len(p) && strings.IndexByte(":.=", p[j+1]) >= 0 {
			if k := strings.Index(p[j+2:], string(p[j+1])+"]"); k >= 0 {
				j += k + 3
				continue
			}
		}
		if p[j] == ']' {
			return j
		}
	}
	return -1
}

// bracket rewrites a POSIX bracket expression for RE2, where backslash is an
// escape inside brackets but literal in POSIX.
func bracket(s string) string {
	return strings.ReplaceAll(s, `\`, `\\`)
}

func isWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// Find returns the [start, end) byte ranges of the matches in line.
func (m *Matcher) Find(line []byte) [][]int {
	all := m.re.FindAllIndex(line, -1)
	if !m.word {
		return all
	}
	var kept [][]int
	for _, loc := range all {
		before, _ := utf8.DecodeLastRune(line[:loc[0]])
		after, _ := utf8.DecodeRune(line[loc[1]:])
		if (loc[0] == 0 || !isWord(before)) && (loc[1] == len(line) || !isWord(after)) {
			kept = append(kept, loc)
		}
	}
	return kept
}

// Match reports whether line contains a match.
func (m *Matcher) Match(line []byte) bool {
	if !m.word {
		return m.re.Match(line)
	}
	return len(m.Find(line)) > 0
}

// GrepOptions controls Grep output.
type GrepOptions struct {
	Invert         bool   // Select non-matching lines.
	Count          bool   // Print only the number of selected lines.
	ListMatches    bool   // Print only Name, once, if a line is selected (-l).
	ListMissing    bool   // Print only Name if no line is selected (-L).
	LineNumbers    bool   // Prefix lines with their 1-based number.
	OnlyMatching   bool   // Print each match on its own line (ignored with Invert).
	Quiet          bool   // Print nothing; stop at the first selected line.
	Name           string // Prefix for output lines when WithName is set.
	WithName       bool
	MaxCount       int64 // Stop after this many selected lines; 0 means no limit.
	Binary         bool  // Report "Binary file NAME matches" instead of lines when src has a NUL byte.
	ZeroTerminated bool  // Read and emit NUL-delimited records.
	NullFilename   bool  // Follow printed file names with NUL.
	BeforeContext  int   // Include up to this many preceding lines in full-line output.
	AfterContext   int   // Include up to this many following lines in full-line output.
}

// Match is one selected input record with half-open byte offsets.
type Match struct {
	Number int64
	Text   string
	Ranges [][]int
}

// GrepOutput keeps track of context group boundaries across successive files.
type GrepOutput struct {
	Writer  io.Writer
	OnMatch func(Match) error
	Group   bool // Separate disjoint groups even for explicit zero context (-C0).
	started bool
}

// Grep writes selected lines and their context, returning just the selected count.
func (out *GrepOutput) Grep(ctx context.Context, src io.Reader, m *Matcher, opts GrepOptions) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if opts.BeforeContext < 0 || opts.AfterContext < 0 || opts.MaxCount < 0 {
		return 0, errors.New("grep: counts must be nonnegative")
	}
	br := bufio.NewReaderSize(src, 64*1024)
	bw := bufio.NewWriter(out.Writer)
	var readErr error
	binary := false
	term := byte('\n')
	if opts.ZeroTerminated {
		term = 0
	}
	nameSep := func(sep byte) byte {
		if opts.NullFilename {
			return 0
		}
		return sep
	}
	if opts.Binary && !opts.ZeroTerminated {
		peek, err := br.Peek(8 * 1024)
		if err != nil && err != io.EOF {
			// Peek consumes the error. Process just the bytes obtained
			// before the failure, without retrying the underlying reader.
			readErr = err
			br = bufio.NewReader(bytes.NewReader(peek))
		}
		binary = bytes.IndexByte(peek, 0) >= 0
	}
	quietOutput := opts.Quiet || opts.Count || opts.ListMatches || opts.ListMissing || binary
	onlyMatching := opts.OnlyMatching && !opts.Invert
	group := !quietOutput && !onlyMatching && (out.Group || opts.BeforeContext > 0 || opts.AfterContext > 0)
	writeLine := func(n int64, sep byte, line []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if opts.WithName {
			bw.WriteString(opts.Name)
			bw.WriteByte(nameSep(sep))
		}
		if opts.LineNumbers {
			bw.WriteString(strconv.FormatInt(n, 10))
			bw.WriteByte(sep)
		}
		bw.Write(line)
		// bufio.Writer retains any earlier write failure.
		return bw.WriteByte(term)
	}

	// Keep only unprinted lines in a ring. Grow it as input arrives so a
	// large -B value on a short input costs only the size of that input.
	var before [][]byte
	var next, after int
	var selected, lineNo, lastPrinted int64
	for opts.MaxCount == 0 || selected < opts.MaxCount || after > 0 {
		if err := ctx.Err(); err != nil {
			return selected, errors.Join(err, bw.Flush())
		}
		line, err := br.ReadBytes(term)
		if err != nil && err != io.EOF {
			readErr = err
		}
		if len(line) == 0 {
			break
		}
		lineNo++
		line = bytes.TrimSuffix(line, []byte{term})
		limit := opts.MaxCount > 0 && selected == opts.MaxCount
		match := !limit && m.Match(line) != opts.Invert
		if match {
			selected++
			if out.OnMatch != nil {
				item := Match{Number: lineNo, Text: string(line)}
				if !opts.Invert {
					item.Ranges = m.Find(line)
				}
				if err := out.OnMatch(item); err != nil {
					return selected, err
				}
			}
			if opts.Quiet || opts.ListMatches || opts.ListMissing {
				break
			}
		}
		switch {
		case quietOutput:
		case match && onlyMatching:
			for _, loc := range m.Find(line) {
				if loc[0] != loc[1] {
					if err := writeLine(lineNo, ':', line[loc[0]:loc[1]]); err != nil {
						return selected, err
					}
				}
			}
		case match:
			first := lineNo - int64(len(before))
			if group && out.started && (lastPrinted == 0 || first > lastPrinted+1) {
				bw.WriteString("--")
				bw.WriteByte(term)
			}
			for i := range before {
				index := (next + i) % len(before)
				if err := writeLine(first+int64(i), '-', before[index]); err != nil {
					return selected, err
				}
				before[index] = nil
			}
			before, next = before[:0], 0
			if err := writeLine(lineNo, ':', line); err != nil {
				return selected, err
			}
			out.started, lastPrinted, after = true, lineNo, opts.AfterContext
		case after > 0:
			if err := writeLine(lineNo, '-', line); err != nil {
				return selected, err
			}
			lastPrinted = lineNo
			after--
		case group && opts.BeforeContext > 0:
			if len(before) < opts.BeforeContext {
				before = append(before, line)
			} else {
				before[next] = line
				next = (next + 1) % len(before)
			}
		}
		if err != nil {
			break
		}
	}
	switch {
	case opts.Quiet:
	case opts.ListMatches || opts.ListMissing:
		if opts.ListMatches && selected > 0 || opts.ListMissing && selected == 0 {
			bw.WriteString(opts.Name)
			bw.WriteByte(nameSep('\n'))
		}
	case opts.Count:
		if opts.WithName {
			bw.WriteString(opts.Name)
			bw.WriteByte(nameSep(':'))
		}
		fmt.Fprintf(bw, "%d\n", selected)
	case binary && selected > 0:
		fmt.Fprintf(bw, "Binary file %s matches\n", opts.Name)
	}
	return selected, errors.Join(readErr, bw.Flush())
}
