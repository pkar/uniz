package inspect

import (
	"bufio"
	"context"
	"errors"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pkar/uniz/internal/text"
)

// LookOptions controls prefix comparison.
type LookOptions struct {
	Dictionary bool // Ignore characters other than letters, digits, or blanks.
	IgnoreCase bool
	Terminator string // Truncate the search prefix after the first terminator.
}

// Look writes matching lines in input order and returns the number of matches.
// Input may be unsorted.
func Look(ctx context.Context, dst io.Writer, src io.Reader, prefix string, o LookOptions) (int64, error) {
	key := func(s string) string {
		if o.Dictionary {
			s = strings.Map(func(r rune) rune {
				if unicode.IsLetter(r) || unicode.IsNumber(r) || r == ' ' || r == '\t' {
					return r
				}
				return -1
			}, s)
		}
		if o.IgnoreCase {
			s = strings.ToLower(s)
		}
		return s
	}
	if o.Terminator != "" {
		if i := strings.Index(prefix, o.Terminator); i >= 0 {
			prefix = prefix[:i+len(o.Terminator)]
		}
	}
	prefix = key(prefix)
	br := bufio.NewReader(reader{ctx, src})
	var n int64
	for {
		s, err := br.ReadString('\n')
		if len(s) > 0 && strings.HasPrefix(key(strings.TrimSuffix(s, "\n")), prefix) {
			if _, e := io.WriteString(dst, s); e != nil {
				return n, e
			}
			n++
		}
		if err == io.EOF {
			return n, nil
		}
		if err != nil {
			return n, err
		}
	}
}

// ColumnOptions controls the column layout.
type ColumnOptions struct {
	Table           bool // Align fields in each line rather than laying out whole lines.
	Across          bool // Fill across each row instead of down each column.
	KeepEmpty       bool
	Separator       string // Literal field separator for Table. Empty means whitespace.
	OutputSeparator string // Default two spaces.
	Width           int    // Maximum line width for a non-table listing. Default 80.
}

// Column formats text into columns. Widths count Unicode code points.
func Column(ctx context.Context, dst io.Writer, src io.Reader, o ColumnOptions) error {
	if o.Width < 0 {
		return errors.New("negative column width")
	}
	if o.Width == 0 {
		o.Width = 80
	}
	sep := o.OutputSeparator
	if sep == "" {
		sep = "  "
	}
	lines, err := text.ReadLines(ctx, src)
	if err != nil {
		return err
	}
	var rows [][]string
	var widths []int
	maxWidth := 0
	for _, s := range lines {
		if !o.KeepEmpty && strings.TrimSpace(s) == "" {
			continue
		}
		fields := []string{s}
		if o.Table {
			if o.Separator == "" {
				fields = strings.Fields(s)
			} else {
				fields = strings.Split(s, o.Separator)
			}
		}
		for i, f := range fields {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], utf8.RuneCountInString(f))
			maxWidth = max(maxWidth, widths[i])
		}
		rows = append(rows, fields)
	}
	if !o.Table && len(rows) > 0 {
		cols := max(1, min(len(rows), o.Width/(maxWidth+utf8.RuneCountInString(sep))))
		height := (len(rows) + cols - 1) / cols
		grid := make([][]string, height)
		for i, row := range rows {
			r := i % height
			if o.Across {
				r = i / cols
			}
			grid[r] = append(grid[r], row[0])
		}
		rows = grid
		widths = make([]int, cols)
		for i := range widths {
			widths[i] = maxWidth
		}
	}
	w := bufio.NewWriter(dst)
	for _, fields := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		for j, s := range fields {
			if _, err := w.WriteString(s); err != nil {
				return err
			}
			if j < len(fields)-1 {
				w.WriteString(strings.Repeat(" ", widths[j]-utf8.RuneCountInString(s)))
				w.WriteString(sep)
			}
		}
		if err := w.WriteByte('\n'); err != nil {
			return err
		}
	}
	return w.Flush()
}
