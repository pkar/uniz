package uniz

import (
	"context"
	"errors"
	"io"

	"github.com/pkar/uniz/internal/fileops"
	"github.com/pkar/uniz/internal/pwd"
	"github.com/pkar/uniz/internal/text"
)

// Cat copies src unchanged to dst and returns the number of bytes written.
// If both are *os.File handles for the same regular file it returns ErrSameFile.
// Streams must be non-nil. Cancellation is cooperative between reads and writes;
// an already-blocked read or write cannot be interrupted.
func Cat(ctx context.Context, dst io.Writer, src io.Reader) (int64, error) {
	if err := fileops.CheckCatFiles(ctx, dst, src); err != nil {
		return 0, err
	}
	return text.Cat(ctx, dst, src)
}

// CatOptions controls numbering, blank line squeezing and byte display.
type CatOptions = text.CatOptions

// CatWithOptions formats src as a single stream and returns the number of bytes
// written, including partial output on error. Use io.MultiReader to continue
// numbering and squeezing across several readers. As with Cat, the same-file
// check applies only to direct *os.File inputs and outputs.
func CatWithOptions(ctx context.Context, dst io.Writer, src io.Reader, opts CatOptions) (int64, error) {
	if err := fileops.CheckCatFiles(ctx, dst, src); err != nil {
		return 0, err
	}
	stream := text.NewCatStream(ctx, dst, opts)
	err := stream.Copy(src)
	n, flushErr := stream.Finish()
	return n, errors.Join(err, flushErr)
}

// Counts contains Lines (newline count), Words, Bytes, and Chars (Unicode code
// points). Invalid UTF-8 bytes each count as one character.
type Counts = text.Counts

// Count reads src to EOF, using Unicode whitespace to separate words. It returns
// partial counts on failure. The reader must be non-nil. Cancellation cannot
// interrupt a blocked read.
func Count(ctx context.Context, src io.Reader) (Counts, error) { return text.Count(ctx, src) }

// DirectoryOptions controls whether WorkingDirectory resolves symlinks.
type DirectoryOptions = pwd.Options

// WorkingDirectory returns the process working directory without changing it.
// By default it preserves a valid logical PWD; Physical resolves symbolic links.
func WorkingDirectory(ctx context.Context, opts DirectoryOptions) (string, error) {
	return pwd.Directory(ctx, opts)
}
