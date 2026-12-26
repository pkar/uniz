// Package archiveutil implements gzip streams and tar and ZIP archives.
package archiveutil

import (
	"compress/gzip"
	"context"
	"errors"
	"io"
	"time"
)

// Wrap both sides so cancellation is checked even for readers and writers
// with their own WriteTo or ReadFrom implementations.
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

type writer struct {
	ctx context.Context
	w   io.Writer
}

func (w writer) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := w.w.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	return n, err
}

// GzipOptions configures compression. Zero Level selects the default.
type GzipOptions struct {
	Level   int
	Name    string
	ModTime time.Time
}

// Gzip writes one gzip member, without closing the caller's streams.
func Gzip(ctx context.Context, dst io.Writer, src io.Reader, opts GzipOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if opts.Level == 0 {
		opts.Level = gzip.DefaultCompression
	}
	w, err := gzip.NewWriterLevel(writer{ctx, dst}, opts.Level)
	if err != nil {
		return err
	}
	w.Name, w.ModTime = opts.Name, opts.ModTime
	_, err = io.Copy(w, reader{ctx, src})
	return errors.Join(err, w.Close())
}

// Gunzip decompresses all concatenated gzip members, checking their trailers.
func Gunzip(ctx context.Context, dst io.Writer, src io.Reader) error {
	r, err := gzip.NewReader(reader{ctx, src})
	if err != nil {
		return err
	}
	_, err = io.Copy(writer{ctx, dst}, r)
	return errors.Join(err, r.Close())
}
