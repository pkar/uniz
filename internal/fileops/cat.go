package fileops

import (
	"context"
	"io"
	"os"
)

// CheckCatFiles prevents cat from reading its own output indefinitely when
// appending to an input file. Compare open files to catch links and aliases,
// and allow a terminal to serve as both input and output.
func CheckCatFiles(ctx context.Context, dst io.Writer, src io.Reader) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if w, ok := dst.(interface{ UnwrapWriter() io.Writer }); ok {
		dst = w.UnwrapWriter()
	}
	out, outFile := dst.(*os.File)
	in, inFile := src.(*os.File)
	if !outFile || !inFile {
		return nil
	}
	dest, err := out.Stat()
	if err != nil || !dest.Mode().IsRegular() {
		return err
	}
	source, err := in.Stat()
	if err != nil {
		return err
	}
	if os.SameFile(source, dest) {
		return ErrSameFile
	}
	return nil
}
