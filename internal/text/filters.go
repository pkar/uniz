package text

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"math"
	"os"
	"strconv"
	"strings"
)

// ErrNegativeCount reports a negative Head, Tail or Uniq count.
var ErrNegativeCount = errors.New("count must not be negative")

// ErrZeroStep reports a zero sequence increment.
var ErrZeroStep = errors.New("step must not be zero")

const chunkSize = 32 * 1024

// SliceOptions selects lines (default) or bytes for Head and Tail.
type SliceOptions struct {
	Count          int64 // Number of lines or bytes.
	Bytes          bool  // Count bytes instead of lines.
	FromStart      bool  // Tail only: start at line/byte Count (1-based), like tail -n +N.
	ExcludeLast    bool  // Head only: omit the last Count lines or bytes, like head -n -N.
	ZeroTerminated bool  // Separate records with NUL instead of newline.
}

// Head copies the first Count lines or bytes of src, or all but the final
// Count when ExcludeLast is set.
func Head(ctx context.Context, dst io.Writer, src io.Reader, opts SliceOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if opts.Count < 0 {
		return ErrNegativeCount
	}
	w, r := writer{ctx, dst}, reader{ctx, src}
	if opts.ExcludeLast {
		if opts.Count == 0 {
			_, err := io.Copy(w, r)
			return err
		}
		return copySuffix(w, r, opts, true)
	}
	if opts.Bytes {
		_, err := io.CopyN(w, r, opts.Count)
		if err == io.EOF {
			return nil
		}
		return err
	}
	remaining := opts.Count
	buf := make([]byte, chunkSize)
	for remaining > 0 {
		n, err := r.Read(buf)
		chunk := buf[:n]
		end := len(chunk)
		for off := 0; remaining > 0; {
			i := bytes.IndexByte(chunk[off:], recordTerm(opts.ZeroTerminated))
			if i < 0 {
				break
			}
			off += i + 1
			if remaining--; remaining == 0 {
				end = off
			}
		}
		if end > 0 {
			if werr := writeSlice(w, chunk[:end]); werr != nil {
				return werr
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Tail copies the last Count lines or bytes of src, or everything from
// position Count when FromStart is set. Only FromStart streams output
// before EOF.
func Tail(ctx context.Context, dst io.Writer, src io.Reader, opts SliceOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if opts.Count < 0 {
		return ErrNegativeCount
	}
	w, r := writer{ctx, dst}, reader{ctx, src}
	if opts.FromStart {
		return skipThenCopy(w, r, opts)
	}
	if opts.Count == 0 {
		return nil
	}
	if f, ok := src.(*os.File); ok {
		if info, err := f.Stat(); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
			if off, err := f.Seek(0, io.SeekCurrent); err == nil && off >= 0 && off < info.Size() {
				return tailFile(ctx, w, f, off, info.Size(), opts)
			}
		}
	}
	return copySuffix(w, r, opts, false)
}

// copySuffix holds back count units, writing either the discarded prefix as
// it becomes available (head -n -N) or the retained suffix at EOF (tail).
// Grow buffers with the input so very large counts work on small streams.
func copySuffix(w io.Writer, r io.Reader, opts SliceOptions, exclude bool) error {
	count := opts.Count
	if opts.Bytes {
		var keep []byte
		buf := make([]byte, chunkSize)
		for {
			n, err := r.Read(buf)
			keep = append(keep, buf[:n]...)
			if excess := int64(len(keep)) - count; excess > 0 {
				if exclude {
					if err := writeSlice(w, keep[:excess]); err != nil {
						return err
					}
				}
				keep = keep[excess:]
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
		}
		if exclude {
			return nil
		}
		return writeSlice(w, keep)
	}
	br := bufio.NewReaderSize(r, chunkSize)
	bw := bufio.NewWriterSize(w, chunkSize)
	var lines [][]byte
	for {
		line, err := br.ReadBytes(recordTerm(opts.ZeroTerminated))
		if len(line) > 0 {
			lines = append(lines, line)
			if int64(len(lines)) > count {
				if exclude {
					if _, err := bw.Write(lines[0]); err != nil {
						return err
					}
				}
				lines[0] = nil
				lines = lines[1:]
			}
		}
		if exclude && br.Buffered() == 0 {
			if err := bw.Flush(); err != nil {
				return err
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if !exclude {
		for _, line := range lines {
			if _, err := bw.Write(line); err != nil {
				return err
			}
		}
	}
	return bw.Flush()
}

func writeSlice(w io.Writer, p []byte) error {
	if len(p) == 0 {
		return nil
	}
	n, err := w.Write(p)
	if err == nil && n != len(p) {
		return io.ErrShortWrite
	}
	return err
}

func skipThenCopy(w io.Writer, r io.Reader, opts SliceOptions) error {
	skip := max(opts.Count-1, 0)
	buf := make([]byte, chunkSize)
	for {
		n, err := r.Read(buf)
		chunk := buf[:n]
		for skip > 0 && len(chunk) > 0 {
			if opts.Bytes {
				k := min(int64(len(chunk)), skip)
				chunk, skip = chunk[k:], skip-k
				continue
			}
			i := bytes.IndexByte(chunk, recordTerm(opts.ZeroTerminated))
			if i < 0 {
				chunk = nil
				break
			}
			chunk, skip = chunk[i+1:], skip-1
		}
		if len(chunk) > 0 {
			if werr := writeSlice(w, chunk); werr != nil {
				return werr
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func recordTerm(zero bool) byte {
	if zero {
		return 0
	}
	return '\n'
}

// ReadLines reads lines without their trailing newline. A final unterminated
// line is included. Lines read before an error are returned with it.
func ReadLines(ctx context.Context, src io.Reader) ([]string, error) {
	return ReadRecords(ctx, src, false)
}

// ReadRecords reads newline- or NUL-delimited records.
func ReadRecords(ctx context.Context, src io.Reader, zero bool) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	br := bufio.NewReaderSize(reader{ctx, src}, chunkSize)
	var lines []string
	term := recordTerm(zero)
	for {
		line, err := br.ReadString(term)
		if len(line) > 0 {
			lines = append(lines, strings.TrimSuffix(line, string(term)))
		}
		if err == io.EOF {
			return lines, nil
		}
		if err != nil {
			return lines, err
		}
	}
}

// WriteLines writes each line followed by a newline.
func WriteLines(ctx context.Context, dst io.Writer, lines []string) error {
	return WriteRecords(ctx, dst, lines, false)
}

// WriteRecords writes each record with its newline or NUL terminator.
func WriteRecords(ctx context.Context, dst io.Writer, lines []string, zero bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	bw := bufio.NewWriterSize(writer{ctx, dst}, chunkSize)
	for _, line := range lines {
		if _, err := bw.WriteString(line); err != nil {
			return err
		}
		if err := bw.WriteByte(recordTerm(zero)); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// UniqOptions controls adjacent-duplicate filtering.
type UniqOptions struct {
	Count          bool // Prefix lines with their run length.
	Repeated       bool // Print only runs longer than one line.
	Unique         bool // Print only runs of exactly one line.
	IgnoreCase     bool // Compare with Unicode case folding.
	SkipFields     int  // Skip this many space/tab-separated fields first.
	SkipChars      int  // Skip this many additional Unicode characters.
	Width          int  // Compare at most this many characters; zero means unlimited unless LimitWidth is set.
	LimitWidth     bool // With Width zero, compare zero characters.
	ZeroTerminated bool // Use NUL instead of newline between records.
}

func (opts UniqOptions) key(line string) string {
	line = skipFields(line, opts.SkipFields)
	if opts.SkipChars > 0 {
		line = line[charOffset(line, opts.SkipChars):]
	}
	if opts.Width > 0 || opts.LimitWidth {
		line = line[:charOffset(line, opts.Width)]
	}
	return line
}

// Uniq collapses adjacent records with equal keys and terminates each result.
func Uniq(ctx context.Context, dst io.Writer, src io.Reader, opts UniqOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	br := bufio.NewReaderSize(reader{ctx, src}, chunkSize)
	bw := bufio.NewWriterSize(writer{ctx, dst}, chunkSize)
	if opts.SkipFields < 0 || opts.SkipChars < 0 || opts.Width < 0 {
		return ErrNegativeCount
	}
	term := recordTerm(opts.ZeroTerminated)
	var prev, prevKey string
	var count int64
	flush := func() error {
		if count == 0 || opts.Repeated && count < 2 || opts.Unique && count > 1 {
			return nil
		}
		if opts.Count {
			if _, err := fmt.Fprintf(bw, "%7d ", count); err != nil {
				return err
			}
		}
		if _, err := bw.WriteString(prev); err != nil {
			return err
		}
		return bw.WriteByte(term)
	}
	equal := func(a, b string) bool {
		if opts.IgnoreCase {
			return strings.EqualFold(a, b)
		}
		return a == b
	}
	for {
		line, err := br.ReadString(term)
		if len(line) > 0 {
			line = strings.TrimSuffix(line, string(term))
			key := opts.key(line)
			if count > 0 && equal(prevKey, key) {
				count++
			} else {
				if ferr := flush(); ferr != nil {
					return ferr
				}
				prev, prevKey, count = line, key, 1
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return errors.Join(err, flush(), bw.Flush())
		}
	}
	if err := flush(); err != nil {
		return err
	}
	return bw.Flush()
}

// SeqOptions describes an integer sequence. Separator is written verbatim
// between numbers; output always ends with a newline when non-empty.
type SeqOptions struct {
	First, Step, Last int64
	Separator         string
}

// Sequence yields first, first+step, ... while not past last. A zero step
// yields nothing. Iteration stops before int64 overflow.
func Sequence(first, step, last int64) iter.Seq[int64] {
	return func(yield func(int64) bool) {
		if step == 0 {
			return
		}
		for i := first; step > 0 && i <= last || step < 0 && i >= last; i += step {
			if !yield(i) {
				return
			}
			if step > 0 && i > math.MaxInt64-step || step < 0 && i < math.MinInt64-step {
				return
			}
		}
	}
}

// Seq writes a sequence in decimal.
func Seq(ctx context.Context, dst io.Writer, opts SeqOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if opts.Step == 0 {
		return ErrZeroStep
	}
	bw := bufio.NewWriterSize(writer{ctx, dst}, chunkSize)
	first := true
	for i := range Sequence(opts.First, opts.Step, opts.Last) {
		if !first {
			if _, err := bw.WriteString(opts.Separator); err != nil {
				return err
			}
		}
		first = false
		if _, err := bw.WriteString(strconv.FormatInt(i, 10)); err != nil {
			return err
		}
	}
	if !first {
		if err := bw.WriteByte('\n'); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// Yes writes line and a newline repeatedly until writing fails or ctx ends.
func Yes(ctx context.Context, dst io.Writer, line string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	unit := line + "\n"
	chunk := strings.Repeat(unit, max(1, chunkSize/len(unit)))
	w := writer{ctx, dst}
	for {
		if _, err := io.WriteString(w, chunk); err != nil {
			return err
		}
	}
}
