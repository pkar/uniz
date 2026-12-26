// Package inspect compares files and inspects binary and text streams.
package inspect

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

type reader struct {
	ctx context.Context
	r   io.Reader
}

func (r reader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

// CmpOptions controls byte-by-byte comparison.
type CmpOptions struct {
	NameA, NameB string
	Quiet, List  bool
	SkipA, SkipB int64
	Limit        int64 // Zero means unlimited unless Limited is set.
	Limited      bool
}

func labels(a, b string) (string, string) {
	if a == "" {
		a = "a"
	}
	if b == "" {
		b = "b"
	}
	return a, b
}

// Cmp reports whether the streams differ. List prints all differing byte
// positions in decimal and the values in octal. Quiet suppresses all output.
func Cmp(ctx context.Context, dst io.Writer, a, b io.Reader, o CmpOptions) (different bool, err error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if o.Limit < 0 || o.SkipA < 0 || o.SkipB < 0 {
		return false, errors.New("negative byte count")
	}
	nameA, nameB := labels(o.NameA, o.NameB)
	left, right := bufio.NewReader(reader{ctx, a}), bufio.NewReader(reader{ctx, b})
	for _, v := range []struct {
		r io.Reader
		n int64
	}{{left, o.SkipA}, {right, o.SkipB}} {
		if _, err := io.CopyN(io.Discard, v.r, v.n); err != nil && err != io.EOF {
			return false, err
		}
	}
	line := int64(1)
	for pos := int64(1); !o.Limited && o.Limit == 0 || pos <= o.Limit; pos++ {
		x, xe := left.ReadByte()
		if xe != nil && xe != io.EOF {
			return different, xe
		}
		y, ye := right.ReadByte()
		if ye != nil && ye != io.EOF {
			return different, ye
		}
		if xe == io.EOF || ye == io.EOF {
			if xe == ye {
				return different, nil
			}
			if !o.Quiet {
				shorter := nameA
				if ye == io.EOF {
					shorter = nameB
				}
				_, err = fmt.Fprintf(dst, "cmp: EOF on %s after byte %d, line %d\n", shorter, pos-1, line)
			}
			return true, err
		}
		if x != y {
			different = true
			if o.Quiet {
				return true, nil
			}
			if !o.List {
				_, err = fmt.Fprintf(dst, "%s %s differ: byte %d, line %d\n", nameA, nameB, pos, line)
				return true, err
			}
			if _, err = fmt.Fprintf(dst, "%6d %3o %3o\n", pos, x, y); err != nil {
				return true, err
			}
		}
		if x == '\n' {
			line++
		}
	}
	return different, nil
}

// DiffOptions controls line-by-line comparison. Use Unified with Context
// set to 3 for the usual -u output.
type DiffOptions struct {
	NameA, NameB                                            string
	Brief, Text, IgnoreCase, IgnoreSpace, IgnoreSpaceChange bool
	Unified                                                 bool
	Context                                                 int
}

type diffLine struct{ raw, key string }

func readDiff(ctx context.Context, r io.Reader, o DiffOptions) ([]diffLine, bool, error) {
	br := bufio.NewReader(reader{ctx, r})
	var lines []diffLine
	binary := false
	for {
		s, err := br.ReadString('\n')
		if len(s) > 0 {
			binary = binary || strings.Contains(s, "\x00")
			key := s
			if o.IgnoreSpace || o.IgnoreSpaceChange {
				sep := " "
				if o.IgnoreSpace {
					sep = ""
				}
				key = strings.Join(strings.Fields(s), sep)
				if strings.HasSuffix(s, "\n") {
					key += "\n"
				}
			}
			if o.IgnoreCase {
				key = strings.ToUpper(key)
			}
			lines = append(lines, diffLine{s, key})
		}
		if err == io.EOF {
			return lines, binary, nil
		}
		if err != nil {
			return nil, false, err
		}
	}
}

// lcsRow computes all prefix LCS lengths using a single row of storage.
// In reverse, prefixes are measured from the ends of both slices.
func lcsRow(ctx context.Context, a, b []diffLine, reverse bool) ([]int, error) {
	row := make([]int, len(b)+1)
	for i := range a {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		x := i
		if reverse {
			x = len(a) - 1 - i
		}
		diag := 0
		for j := range b {
			y := j
			if reverse {
				y = len(b) - 1 - j
			}
			prev := row[j+1]
			if a[x].key == b[y].key {
				row[j+1] = diag + 1
			} else {
				row[j+1] = max(prev, row[j])
			}
			diag = prev
		}
	}
	return row, nil
}

type change struct{ a0, a1, b0, b1 int }

// Hirschberg's algorithm splits the longest common subsequence at the
// midpoint of a. Emit unmatched ranges directly, coalescing adjacent edits.
func changes(ctx context.Context, a, b []diffLine) ([]change, error) {
	var out []change
	var visit func(int, int, int, int) error
	visit = func(i, j, k, l int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		for i < j && k < l && a[i].key == b[k].key {
			i++
			k++
		}
		for i < j && k < l && a[j-1].key == b[l-1].key {
			j--
			l--
		}
		if i == j && k == l {
			return nil
		}
		if j-i == 1 {
			for n := k; n < l; n++ {
				if a[i].key == b[n].key {
					if err := visit(i, i, k, n); err != nil {
						return err
					}
					return visit(j, j, n+1, l)
				}
			}
		} else if j-i > 1 && k < l {
			mid := i + (j-i)/2
			u, err := lcsRow(ctx, a[i:mid], b[k:l], false)
			if err != nil {
				return err
			}
			v, err := lcsRow(ctx, a[mid:j], b[k:l], true)
			if err != nil {
				return err
			}
			n, best := k, 0
			for p, x := range u {
				if total := x + v[l-k-p]; total > best {
					n, best = k+p, total
				}
			}
			if best > 0 {
				if err := visit(i, mid, k, n); err != nil {
					return err
				}
				return visit(mid, j, n, l)
			}
		}
		if len(out) > 0 {
			last := &out[len(out)-1]
			if last.a1 == i && last.b1 == k {
				last.a1, last.b1 = j, l
				return nil
			}
		}
		out = append(out, change{i, j, k, l})
		return nil
	}
	err := visit(0, len(a), 0, len(b))
	return out, err
}

func diffRange(first, last int, unified bool) string {
	if last == first {
		if unified {
			return fmt.Sprintf("%d,0", first)
		}
		return strconv.Itoa(first)
	}
	if last == first+1 {
		return strconv.Itoa(last)
	}
	if unified {
		return fmt.Sprintf("%d,%d", first+1, last-first)
	}
	return fmt.Sprintf("%d,%d", first+1, last)
}

// Diff writes normal or unified output and reports whether the streams differ.
func Diff(ctx context.Context, dst io.Writer, left, right io.Reader, o DiffOptions) (bool, error) {
	if o.Context < 0 {
		return false, errors.New("negative context")
	}
	a, binA, err := readDiff(ctx, left, o)
	if err != nil {
		return false, err
	}
	b, binB, err := readDiff(ctx, right, o)
	if err != nil {
		return false, err
	}
	if slices.EqualFunc(a, b, func(x, y diffLine) bool { return x.key == y.key }) {
		return false, nil
	}
	nameA, nameB := labels(o.NameA, o.NameB)
	if o.Brief || !o.Text && (binA || binB) {
		label := "Files"
		if !o.Brief {
			label = "Binary files"
		}
		_, err := fmt.Fprintf(dst, "%s %s and %s differ\n", label, nameA, nameB)
		return true, err
	}
	edits, err := changes(ctx, a, b)
	if err != nil {
		return true, err
	}
	w := bufio.NewWriter(dst)
	lines := func(prefix string, seq []diffLine) error {
		for _, line := range seq {
			if err := ctx.Err(); err != nil {
				return err
			}
			w.WriteString(prefix)
			if _, err := w.WriteString(line.raw); err != nil {
				return err
			}
			if !strings.HasSuffix(line.raw, "\n") {
				w.WriteString("\n\\ No newline at end of file\n")
			}
		}
		return nil
	}
	if !o.Unified {
		for _, e := range edits {
			op := "c"
			if e.a0 == e.a1 {
				op = "a"
			} else if e.b0 == e.b1 {
				op = "d"
			}
			fmt.Fprintf(w, "%s%s%s\n", diffRange(e.a0, e.a1, false), op, diffRange(e.b0, e.b1, false))
			if err := lines("< ", a[e.a0:e.a1]); err != nil {
				return true, err
			}
			if op == "c" {
				w.WriteString("---\n")
			}
			if err := lines("> ", b[e.b0:e.b1]); err != nil {
				return true, err
			}
		}
		return true, w.Flush()
	}
	fmt.Fprintf(w, "--- %s\n+++ %s\n", nameA, nameB)
	for len(edits) > 0 {
		count := 1
		for count < len(edits) && (edits[count].a0-edits[count-1].a1+1)/2 <= o.Context {
			count++
		}
		first, last := edits[0], edits[count-1]
		start := min(first.a0, o.Context)
		end := min(len(a)-last.a1, o.Context)
		fmt.Fprintf(w, "@@ -%s +%s @@\n", diffRange(first.a0-start, last.a1+end, true), diffRange(first.b0-start, last.b1+end, true))
		pos := first.a0 - start
		for _, e := range edits[:count] {
			if err := lines(" ", a[pos:e.a0]); err != nil {
				return true, err
			}
			if err := lines("-", a[e.a0:e.a1]); err != nil {
				return true, err
			}
			if err := lines("+", b[e.b0:e.b1]); err != nil {
				return true, err
			}
			pos = e.a1
		}
		if err := lines(" ", a[pos:last.a1+end]); err != nil {
			return true, err
		}
		edits = edits[count:]
	}
	return true, w.Flush()
}
