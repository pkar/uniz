package inspect

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// StringsOptions controls the printable ASCII runs printed by Strings.
type StringsOptions struct {
	Minimum int    // Default 4.
	Radix   int    // 8, 10 or 16 for byte offsets; 0 omits offsets.
	Name    string // Non-empty prefixes each run with "Name: ".
}

// Strings scans for printable ASCII runs (including tabs). Only the first
// Minimum bytes of each run need to be held back.
func Strings(ctx context.Context, dst io.Writer, src io.Reader, o StringsOptions) error {
	if o.Minimum == 0 {
		o.Minimum = 4
	}
	if o.Minimum < 0 || (o.Radix != 0 && o.Radix != 8 && o.Radix != 10 && o.Radix != 16) {
		return errors.New("invalid minimum length or radix")
	}
	br := bufio.NewReader(reader{ctx, src})
	w := bufio.NewWriter(dst)
	var prefix []byte
	active := false
	for pos := int64(0); ; pos++ {
		c, err := br.ReadByte()
		if err != nil || (c != '\t' && (c < 32 || c > 126)) {
			if active {
				if e := w.WriteByte('\n'); e != nil {
					return e
				}
			}
			active = false
			prefix = prefix[:0]
			if err == io.EOF {
				return w.Flush()
			}
			if err != nil {
				return errors.Join(err, w.Flush())
			}
			continue
		}
		if active {
			if err := w.WriteByte(c); err != nil {
				return err
			}
			continue
		}
		prefix = append(prefix, c)
		if len(prefix) == o.Minimum {
			if o.Name != "" {
				fmt.Fprintf(w, "%s: ", o.Name)
			}
			if o.Radix != 0 {
				fmt.Fprintf(w, "%7s ", strconv.FormatInt(pos-int64(len(prefix))+1, o.Radix))
			}
			if _, err := w.Write(prefix); err != nil {
				return err
			}
			active = true
		}
	}
}

// HexdumpOptions controls the hexdump representation.
type HexdumpOptions struct {
	Format      byte  // C for canonical, b/c for bytes, d/o/x for native words. Default x.
	All         bool  // Print repeated blocks.
	Skip, Limit int64 // Nonnegative byte counts.
	Limited     bool  // Honor Limit even when zero.
}

// XxdOptions controls grouped and plain hexadecimal encoding or decoding.
type XxdOptions struct {
	Reverse, Plain, Upper bool
	Columns, Group        int   // Zero selects 16 columns (30 plain), groups of two.
	Ungrouped             bool  // Omit group spaces.
	Skip, Limit           int64 // Nonnegative byte counts when encoding.
	Limited               bool  // Honor Limit even when zero.
}

func ascii(p []byte) string {
	var b strings.Builder
	for _, c := range p {
		if c < ' ' || c > '~' {
			c = '.'
		}
		b.WriteByte(c)
	}
	return b.String()
}

// blocks sends complete blocks followed by an optional partial block to fn.
func blocks(ctx context.Context, src io.Reader, width int, skip, limit int64, limited bool, fn func(int64, []byte) error) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if skip < 0 || limit < 0 {
		return 0, errors.New("negative byte count")
	}
	var r io.Reader = reader{ctx, src}
	offset, err := io.CopyN(io.Discard, r, skip)
	if err == io.EOF {
		return offset, nil
	}
	if err != nil {
		return offset, err
	}
	if limited || limit > 0 {
		r = io.LimitReader(r, limit)
	}
	in := bufio.NewReaderSize(r, max(4096, width))
	for {
		block, err := in.Peek(width)
		if len(block) > 0 {
			if werr := fn(offset, block); werr != nil {
				return offset, werr
			}
			offset += int64(len(block))
			in.Discard(len(block))
		}
		if err == io.EOF {
			return offset, nil
		}
		if err != nil {
			return offset, err
		}
	}
}

// Hexdump writes 16-byte rows, eliding runs of identical full rows unless All.
func Hexdump(ctx context.Context, dst io.Writer, src io.Reader, o HexdumpOptions) error {
	if o.Format == 0 {
		o.Format = 'x'
	}
	if strings.IndexByte("Cbcodx", o.Format) < 0 {
		return errors.New("invalid hexdump format")
	}
	w := bufio.NewWriter(dst)
	var prev []byte
	starred := false
	width := 7
	if o.Format == 'C' {
		width = 8
	}
	n, err := blocks(ctx, src, 16, o.Skip, o.Limit, o.Limited, func(pos int64, line []byte) error {
		if !o.All && bytes.Equal(prev, line) {
			if !starred {
				starred = true
				_, err := w.WriteString("*\n")
				return err
			}
			return nil
		}
		prev = append(prev[:0], line...)
		starred = false
		fmt.Fprintf(w, "%0*x", width, pos)
		switch o.Format {
		case 'C':
			for i := 0; i < 16; i++ {
				if i%8 == 0 {
					w.WriteByte(' ')
				}
				if i < len(line) {
					fmt.Fprintf(w, " %02x", line[i])
				} else {
					w.WriteString("   ")
				}
			}
			fmt.Fprintf(w, "  |%s|", ascii(line))
		case 'b', 'c':
			for _, c := range line {
				switch {
				case o.Format == 'b':
					fmt.Fprintf(w, " %03o", c)
				case c == 0:
					w.WriteString("  \\0")
				case c >= 7 && c <= 13:
					fmt.Fprintf(w, "  \\%c", "abtnvfr"[c-7])
				case c >= 32 && c < 127:
					fmt.Fprintf(w, "   %c", c)
				default:
					fmt.Fprintf(w, " %03o", c)
				}
			}
		default:
			format := " %04x"
			if o.Format == 'd' {
				format = "   %05d"
			} else if o.Format == 'o' {
				format = "  %06o"
			}
			if len(line)%2 != 0 {
				line = append(line[:len(line):len(line)], 0)
			}
			for i := 0; i < len(line); i += 2 {
				fmt.Fprintf(w, format, binary.NativeEndian.Uint16(line[i:]))
			}
		}
		return w.WriteByte('\n')
	})
	if err == nil {
		fmt.Fprintf(w, "%0*x\n", width, n)
	}
	return errors.Join(err, w.Flush())
}

// Xxd encodes bytes as grouped hexadecimal with an ASCII column, or as
// plain hex. Reverse mode accepts plain hex or contiguous xxd rows.
func Xxd(ctx context.Context, dst io.Writer, src io.Reader, o XxdOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if o.Columns == 0 {
		o.Columns = 16
		if o.Plain {
			o.Columns = 30
		}
	}
	if o.Group == 0 {
		o.Group = 2
	}
	if o.Columns < 1 || o.Columns > 4096 || o.Group < 1 {
		return errors.New("invalid xxd width or group size")
	}
	if o.Ungrouped {
		o.Group = o.Columns
	}
	w := bufio.NewWriter(dst)
	if o.Reverse {
		if o.Skip != 0 || o.Limit != 0 || o.Limited {
			return errors.New("reverse mode does not accept skip or limit")
		}
		err := reverseHex(w, reader{ctx, src}, o.Plain)
		return errors.Join(err, w.Flush())
	}
	_, err := blocks(ctx, src, o.Columns, o.Skip, o.Limit, o.Limited, func(pos int64, line []byte) error {
		enc := hex.EncodeToString(line)
		if o.Upper {
			enc = strings.ToUpper(enc)
		}
		if o.Plain {
			w.WriteString(enc)
			return w.WriteByte('\n')
		}
		fmt.Fprintf(w, "%08x: ", pos)
		for i := 0; i < o.Columns; i++ {
			if i > 0 && i%o.Group == 0 {
				w.WriteByte(' ')
			}
			if i < len(line) {
				w.WriteString(enc[2*i : 2*i+2])
			} else {
				w.WriteString("  ")
			}
		}
		_, err := fmt.Fprintf(w, "  %s\n", ascii(line))
		return err
	})
	return errors.Join(err, w.Flush())
}

func reverseHex(w *bufio.Writer, r io.Reader, plain bool) error {
	br := bufio.NewReader(r)
	if plain {
		var pair [2]byte
		n := 0
		for {
			c, err := br.ReadByte()
			if err == io.EOF {
				if n != 0 {
					return hex.ErrLength
				}
				return nil
			}
			if err != nil {
				return err
			}
			if c == ' ' || c == '\n' || c == '\r' || c == '\t' {
				continue
			}
			pair[n] = c
			n++
			if n == 2 {
				if _, err := hex.Decode(pair[:1], pair[:]); err != nil {
					return err
				}
				if err := w.WriteByte(pair[0]); err != nil {
					return err
				}
				n = 0
			}
		}
	}
	var next uint64
	first := true
	for {
		line, err := br.ReadString('\n')
		if line != "" {
			pos, body, ok := strings.Cut(strings.TrimSpace(line), ":")
			offset, e := strconv.ParseUint(pos, 16, 64)
			if !ok || e != nil || (!first && offset != next) {
				return errors.New("invalid or noncontiguous xxd address")
			}
			payload, _, _ := strings.Cut(strings.TrimSpace(body), "  ")
			b, e := hex.DecodeString(strings.ReplaceAll(payload, " ", ""))
			if e != nil {
				return e
			}
			if len(b) == 0 {
				return errors.New("missing hexadecimal bytes")
			}
			if _, e = w.Write(b); e != nil {
				return e
			}
			next = offset + uint64(len(b))
			first = false
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
