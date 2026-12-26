package uniz

import (
	"context"
	"io"

	"github.com/pkar/uniz/internal/archiveutil"
)

// GzipOptions controls gzip compression level and optional header metadata.
type GzipOptions = archiveutil.GzipOptions

// Gzip writes one gzip member, leaving both streams open.
func Gzip(ctx context.Context, dst io.Writer, src io.Reader, opts GzipOptions) error {
	return archiveutil.Gzip(ctx, dst, src, opts)
}

// Gunzip writes all decompressed members to dst, checking each trailer.
func Gunzip(ctx context.Context, dst io.Writer, src io.Reader) error {
	return archiveutil.Gunzip(ctx, dst, src)
}

// Zcat concatenates the decompressed contents of one or more gzip streams.
func Zcat(ctx context.Context, dst io.Writer, srcs ...io.Reader) error {
	for _, src := range srcs {
		if err := Gunzip(ctx, dst, src); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// CreateArchiveOptions selects the source directory, compression and recursion.
type CreateArchiveOptions = archiveutil.CreateOptions

// ArchiveEntry describes one archive member.
type ArchiveEntry = archiveutil.Entry

// ExtractOptions controls extraction. List reports entries without writing
// files. Stdout streams selected file contents instead of extracting them.
// Directory defaults to the current directory and must already exist.
type ExtractOptions = archiveutil.ExtractOptions

// CreateTar writes a tar stream, optionally compressed with gzip.
func CreateTar(ctx context.Context, dst io.Writer, paths []string, opts CreateArchiveOptions) error {
	return archiveutil.CreateTar(ctx, dst, paths, opts)
}

// ExtractTar extracts or lists a plain or gzip-compressed tar stream.
func ExtractTar(ctx context.Context, src io.Reader, opts ExtractOptions) error {
	return archiveutil.ExtractTar(ctx, src, opts)
}

// CreateZip writes a new ZIP archive to dst.
func CreateZip(ctx context.Context, dst io.Writer, paths []string, opts CreateArchiveOptions) error {
	return archiveutil.CreateZip(ctx, dst, paths, opts)
}

// ExtractZip extracts or lists a ZIP archive from a random-access reader.
func ExtractZip(ctx context.Context, src io.ReaderAt, size int64, opts ExtractOptions) error {
	return archiveutil.ExtractZip(ctx, src, size, opts)
}
