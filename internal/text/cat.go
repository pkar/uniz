package text

import (
	"context"
	"fmt"
	"io"
)

// CatOptions controls cat's byte-oriented output. The zero value copies unchanged.
type CatOptions struct {
	Number          bool // Prefix all lines with a number and a tab.
	NumberNonblank  bool // Number only nonempty lines, overriding Number.
	SqueezeBlank    bool // Keep at most one consecutive empty line.
	ShowNonprinting bool // Use ^ and M- notation, except for tabs and newlines.
	ShowEnds        bool // Show $ before each newline and ^M$ for CRLF.
	ShowTabs        bool // Display tabs as ^I.
}

// CatStream retains line state across files, even when an input ends mid-line.
type CatStream struct {
	dst     writer
	opts    CatOptions
	in, out []byte
	written int64

	number    uint64
	inLine    bool
	lastBlank bool
	pendingCR bool // -E needs one byte of lookahead to recognize CRLF.
}

func NewCatStream(ctx context.Context, dst io.Writer, opts CatOptions) *CatStream {
	if opts.NumberNonblank {
		opts.Number = false
	}
	return &CatStream{dst: writer{ctx, dst}, opts: opts}
}

// Copy processes one input in bounded chunks, independent of line length.
func (c *CatStream) Copy(src io.Reader) error {
	if c.opts == (CatOptions{}) {
		n, err := Cat(c.dst.ctx, c.dst.w, src)
		c.written += n
		return err
	}
	if c.in == nil {
		c.in = make([]byte, 32*1024)
		c.out = make([]byte, 0, len(c.in))
	}
	r := reader{c.dst.ctx, src}
	for {
		n, err := r.Read(c.in)
		if n > 0 {
			c.render(c.in[:n])
			if err := c.write(c.out); err != nil {
				c.pendingCR = false
				return err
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

func (c *CatStream) write(p []byte) error {
	if len(p) == 0 {
		return nil
	}
	n, err := c.dst.Write(p)
	c.written += int64(n)
	if err == nil && n != len(p) {
		return io.ErrShortWrite
	}
	return err
}

// Finish flushes a trailing carriage return and reports total output bytes.
func (c *CatStream) Finish() (int64, error) {
	var err error
	if c.pendingCR {
		c.pendingCR = false
		err = c.write([]byte{'\r'})
	}
	return c.written, err
}

func (c *CatStream) render(p []byte) {
	out := c.out[:0]
	for _, b := range p {
		if c.pendingCR {
			if b == '\n' {
				out = append(out, '^', 'M')
			} else {
				out = append(out, '\r')
			}
			c.pendingCR = false
		}
		if !c.inLine {
			blank := b == '\n'
			if blank && c.lastBlank && c.opts.SqueezeBlank {
				continue
			}
			c.lastBlank = blank
			if c.opts.Number || c.opts.NumberNonblank && !blank {
				c.number++
				out = fmt.Appendf(out, "%6d\t", c.number)
			}
		}
		c.inLine = b != '\n'
		switch {
		case b == '\n':
			if c.opts.ShowEnds {
				out = append(out, '$')
			}
			out = append(out, b)
		case b == '\t' && c.opts.ShowTabs:
			out = append(out, '^', 'I')
		case b != '\t' && c.opts.ShowNonprinting:
			out = appendVisibleByte(out, b)
		case b == '\r' && c.opts.ShowEnds:
			c.pendingCR = true
		default:
			out = append(out, b)
		}
	}
	c.out = out
}

func appendVisibleByte(out []byte, b byte) []byte {
	if b >= 128 {
		out = append(out, 'M', '-')
		b -= 128
	}
	switch {
	case b < 32:
		return append(out, '^', b+'@')
	case b == 127:
		return append(out, '^', '?')
	default:
		return append(out, b)
	}
}
