// Package mkdir creates directories using the host filesystem.
package mkdir

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Options controls directory creation. By default mode 0777 is filtered by umask.
type Options struct {
	Parents bool                    // Create missing parents and accept existing directories.
	Mode    *fs.FileMode            // Explicit final mode for new leaf directories only, including zero.
	Report  func(path string) error // Called once for each created directory.
}

// Create creates path. Existing directories are never chmodded, and new
// directories are not rolled back on cancellation or failure.
func Create(ctx context.Context, path string, opts Options) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	mode := fs.FileMode(0777)
	if opts.Mode != nil {
		mode = *opts.Mode
	}
	err := os.Mkdir(path, mode)
	if opts.Parents && errors.Is(err, fs.ErrNotExist) {
		// Split instead of cleaning the path: symlink/.. must resolve on disk.
		cutset := "/" + string(filepath.Separator)
		dir, _ := filepath.Split(strings.TrimRight(path, cutset))
		parent := strings.TrimRight(dir, cutset)
		if parent != "" && parent != path {
			if err := Create(ctx, parent, Options{Parents: true, Report: opts.Report}); err != nil {
				return err
			}
			err = os.Mkdir(path, mode)
		}
	}
	if err != nil {
		if opts.Parents && errors.Is(err, fs.ErrExist) {
			if info, serr := os.Stat(path); serr == nil && info.IsDir() {
				return nil
			}
		}
		return err
	}
	if opts.Mode != nil {
		if err := os.Chmod(path, mode); err != nil {
			return err
		}
	}
	if opts.Report != nil {
		if err := opts.Report(path); err != nil {
			return err
		}
	}
	return ctx.Err()
}
