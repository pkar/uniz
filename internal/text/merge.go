package text

import (
	"bufio"
	"cmp"
	"container/heap"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func versionCompare(a, b string) int {
	for len(a) > 0 && len(b) > 0 {
		if a[0] == '~' || b[0] == '~' {
			if a[0] != b[0] {
				if a[0] == '~' {
					return -1
				}
				return 1
			}
		} else if a[0] >= '0' && a[0] <= '9' && b[0] >= '0' && b[0] <= '9' {
			var x, y string
			x, a = digits(a)
			y, b = digits(b)
			x, y = strings.TrimLeft(x, "0"), strings.TrimLeft(y, "0")
			if c := cmp.Or(cmp.Compare(len(x), len(y)), strings.Compare(x, y)); c != 0 {
				return c
			}
			continue
		}
		if a[0] != b[0] {
			return cmp.Compare(a[0], b[0])
		}
		a, b = a[1:], b[1:]
	}
	if strings.HasPrefix(a, "~") {
		return -1
	}
	if strings.HasPrefix(b, "~") {
		return 1
	}
	return cmp.Compare(len(a), len(b))
}

type runHead struct {
	line  string
	index int
}
type runHeap struct {
	heads   []runHead
	compare func(string, string) int
}

func (h runHeap) Len() int { return len(h.heads) }
func (h runHeap) Less(i, j int) bool {
	a, b := h.heads[i], h.heads[j]
	return cmp.Or(h.compare(a.line, b.line), cmp.Compare(a.index, b.index)) < 0
}
func (h runHeap) Swap(i, j int) { h.heads[i], h.heads[j] = h.heads[j], h.heads[i] }
func (h *runHeap) Push(v any)   { h.heads = append(h.heads, v.(runHead)) }
func (h *runHeap) Pop() any {
	i := h.Len() - 1
	v := h.heads[i]
	h.heads[i] = runHead{}
	h.heads = h.heads[:i]
	return v
}

func readRecord(r *bufio.Reader, term byte) (string, error) {
	line, err := r.ReadString(term)
	if err == io.EOF && len(line) > 0 {
		return line, nil
	}
	if err != nil {
		return "", err
	}
	return line[:len(line)-1], nil
}

// Merge combines already ordered inputs, breaking ties by input order.
func Merge(ctx context.Context, dst io.Writer, inputs []io.Reader, opts SortOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	h := &runHeap{compare: opts.comparator()}
	term := recordTerm(opts.ZeroTerminated)
	readers := make([]*bufio.Reader, len(inputs))
	advance := func(i int) error {
		line, err := readRecord(readers[i], term)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		heap.Push(h, runHead{line, i})
		return nil
	}
	for i, r := range inputs {
		readers[i] = bufio.NewReader(reader{ctx, r})
		if err := advance(i); err != nil {
			return err
		}
	}
	bw := bufio.NewWriter(writer{ctx, dst})
	first, prev := true, ""
	for h.Len() > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		next := heap.Pop(h).(runHead)
		if !opts.Unique || first || h.compare(prev, next.line) != 0 {
			if _, err := bw.WriteString(next.line); err != nil {
				return err
			}
			if err := bw.WriteByte(term); err != nil {
				return err
			}
			first, prev = false, next.line
		}
		if err := advance(next.index); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// SortFrom accepts inputs one at a time so the number of open input files
// does not scale with the number of operands. Sorted runs have bounded fan-in.
func SortFrom(ctx context.Context, dst io.Writer, opts SortOptions, read func(func(io.Reader) error) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var lines []string
	var size int64
	var dir string
	defer func() {
		if dir != "" {
			os.RemoveAll(dir)
		}
	}()
	serial := 0
	newRun := func(write func(io.Writer) error) (string, error) {
		if dir == "" {
			d, err := os.MkdirTemp(opts.TempDir, "uniz-sort-*")
			if err != nil {
				return "", err
			}
			dir = d
		}
		serial++
		name := filepath.Join(dir, strconv.Itoa(serial))
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return "", err
		}
		return name, errors.Join(write(f), f.Close())
	}
	const fanIn = 32
	type run struct {
		name  string
		level int
	}
	merge := func(dst io.Writer, batch []run) error {
		var inputs []io.Reader
		for _, r := range batch {
			f, err := os.Open(r.name)
			if err != nil {
				return err
			}
			defer f.Close()
			inputs = append(inputs, f)
		}
		return Merge(ctx, dst, inputs, opts)
	}
	// Compact adjacent runs as they arrive. Each level holds fewer than
	// fanIn names, so a small -S cannot build an unbounded list of files.
	// Keeping the runs in input order preserves -s and the first key in -u.
	var runs []run
	compact := func() error {
		i := len(runs) - fanIn
		batch := runs[i:]
		name, err := newRun(func(w io.Writer) error { return merge(w, batch) })
		if err != nil {
			return err
		}
		for _, r := range batch {
			if err := os.Remove(r.name); err != nil {
				return err
			}
		}
		runs = append(runs[:i], run{name, batch[0].level + 1})
		return nil
	}
	spill := func() error {
		name, err := newRun(func(w io.Writer) error { return WriteRecords(ctx, w, SortInPlace(lines, opts), opts.ZeroTerminated) })
		if err != nil {
			return err
		}
		runs = append(runs, run{name, 0})
		clear(lines)
		lines = lines[:0]
		size = 0
		for len(runs) >= fanIn && runs[len(runs)-fanIn].level == runs[len(runs)-1].level {
			if err := compact(); err != nil {
				return err
			}
		}
		return nil
	}
	var spillErr error
	err := read(func(r io.Reader) error {
		if spillErr != nil {
			return spillErr
		}
		br := bufio.NewReaderSize(reader{ctx, r}, chunkSize)
		for {
			line, err := readRecord(br, recordTerm(opts.ZeroTerminated))
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			lines = append(lines, line)
			size += int64(len(line)) + 24
			if opts.MemoryLimit > 0 && size >= opts.MemoryLimit {
				if spillErr = spill(); spillErr != nil {
					return spillErr
				}
			}
		}
	})
	if err != nil {
		return err
	}
	if len(runs) == 0 {
		return WriteRecords(ctx, dst, SortInPlace(lines, opts), opts.ZeroTerminated)
	}
	if len(lines) > 0 {
		if err := spill(); err != nil {
			return err
		}
	}
	for len(runs) > fanIn {
		if err := compact(); err != nil {
			return err
		}
	}
	return merge(dst, runs)
}
