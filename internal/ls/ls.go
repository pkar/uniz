// Package ls lists filesystem entries without invoking an external command.
package ls

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	slashpath "path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pkar/uniz/internal/runenv"
)

// Options controls selection, ordering, and rendering. The zero value lists
// visible entries in name order, one per line.
type Options struct {
	All                  bool // Include hidden entries, including . and ...
	AlmostAll            bool // Include hidden entries, except . and ...
	Directory            bool // List a directory itself, overriding Recursive.
	Long                 bool // Print mode, byte size, modification time, and symlink target.
	Human                bool // With Long, print sizes like 1.1K, 15M (powers of 1024, rounded up).
	Reverse              bool // Reverse the selected ordering.
	SortTime             bool // Sort by modification time, newest first; break ties by name.
	Recursive            bool // List subdirectories depth first, in the selected order.
	SortSize             bool // Sort largest first, breaking ties by name. Overrides SortTime.
	SI                   bool // With Long, print sizes in powers of 1000, overriding Human.
	Inode                bool // Prefix each name or long listing with its inode.
	Full                 bool // Include link count and identities with Long.
	Numeric              bool // With Full, use numeric IDs.
	OmitOwner, OmitGroup bool // Hide a full listing's owner or group.
	Classify             bool // Suffix /, @, *, |, or = according to file type.
	Slash                bool // Suffix directories only.
	Color                bool // Add ANSI color to names.
	Columns, Across      bool // Multi-column output, optionally row-major.
	Width                int  // Column layout width. Zero uses 80.
}

// Entry describes an entry without following symbolic links.
type Entry struct {
	Name       string
	Path       string
	Info       fs.FileInfo
	LinkTarget string
}

// List returns entries for path (an empty path means "."). Explicit hidden
// operands are always included. Symlinks are listed, not traversed. On partial
// failure, it returns both the entries it could read and a joined error.
func List(path string, opts Options) ([]Entry, error) {
	return ListContext(context.Background(), path, opts)
}

// ListContext is List with cooperative cancellation between filesystem operations.
func ListContext(ctx context.Context, path string, opts Options) ([]Entry, error) {
	var result []Entry
	err := walk(ctx, []string{path}, opts, func(_ string, entries []Entry) error {
		if result == nil {
			result = entries
		} else {
			result = append(result, entries...)
		}
		return nil
	})
	return result, err
}

// walk emits one sorted directory at a time, using an empty directory name
// for individual operands. Only cancellation and output errors stop the walk.
func walk(ctx context.Context, paths []string, opts Options, emit func(string, []Entry) error) error {
	var errs []error
	var visit func(string, fs.FileInfo, []fs.FileInfo) error
	visit = func(path string, info fs.FileInfo, ancestors []fs.FileInfo) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		for _, parent := range ancestors {
			if os.SameFile(parent, info) {
				errs = append(errs, fmt.Errorf("%s: directory cycle", display(path)))
				return nil
			}
		}
		entries, err := listDir(ctx, path, info, opts)
		if err != nil {
			errs = append(errs, err)
		}
		if err := emit(path, entries); err != nil {
			return err
		}
		if opts.Recursive {
			ancestors = append(ancestors, info)
			for _, e := range entries {
				if e.Info.IsDir() && e.Name != "." && e.Name != ".." {
					if err := visit(e.Path, e.Info, ancestors); err != nil {
						return err
					}
				}
			}
		}
		return ctx.Err()
	}

	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(errs, err)...)
		}
		if path == "" {
			path = "."
		}
		// A trailing slash would cause Lstat to follow a directory symlink.
		target := strings.TrimRight(path, "/"+string(filepath.Separator))
		if target == filepath.VolumeName(path) {
			target = path
		}
		info, err := lstat(ctx, target)
		if err == nil && target != path && !info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
			// Preserve the OS error for a trailing slash on a regular file.
			target = path
			info, err = lstat(ctx, target)
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if info.IsDir() && !opts.Directory {
			err = visit(path, info, nil)
		} else {
			entry, readErr := makeEntry(ctx, path, target, info)
			if readErr != nil {
				errs = append(errs, readErr)
			}
			err = emit("", []Entry{entry})
		}
		if err != nil {
			return errors.Join(append(errs, err)...)
		}
	}
	return errors.Join(errs...)
}

func makeEntry(ctx context.Context, name, path string, info fs.FileInfo) (Entry, error) {
	entry := Entry{Name: name, Path: path, Info: info}
	var err error
	if info.Mode()&os.ModeSymlink != 0 {
		if f := runenv.Get(ctx).FS; f != nil {
			entry.LinkTarget, err = fs.ReadLink(f, strings.TrimPrefix(path, "./"))
		} else {
			entry.LinkTarget, err = os.Readlink(runenv.Path(ctx, path))
		}
	}
	return entry, err
}

func lstat(ctx context.Context, path string) (fs.FileInfo, error) {
	if f := runenv.Get(ctx).FS; f != nil {
		return fs.Lstat(f, strings.TrimPrefix(path, "./"))
	}
	return os.Lstat(runenv.Path(ctx, path))
}
func listDir(ctx context.Context, path string, info fs.FileInfo, opts Options) ([]Entry, error) {
	// Preserve symlink/.. components. The trailing separator also requires a
	// directory, avoiding a blocking open if it was replaced by a FIFO.
	prefix := path
	if !os.IsPathSeparator(path[len(path)-1]) {
		prefix += string(filepath.Separator)
	}
	if f := runenv.Get(ctx).FS; f != nil {
		children, err := fs.ReadDir(f, strings.TrimPrefix(strings.TrimRight(path, "/"), "./"))
		if err != nil {
			return nil, err
		}
		return collect(ctx, path, strings.TrimRight(path, "/")+"/", children, opts, nil)
	}
	dir, err := os.Open(runenv.Path(ctx, prefix))
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	// A subdirectory may have been replaced while listing its parent.
	current, err := dir.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(info, current) {
		return nil, fmt.Errorf("%s: directory changed during listing", display(path))
	}
	children, err := dir.ReadDir(-1)
	return collect(ctx, path, prefix, children, opts, err)
}
func collect(ctx context.Context, path, prefix string, children []fs.DirEntry, opts Options, readErr error) ([]Entry, error) {
	var entries []Entry
	var errs []error
	if readErr != nil {
		errs = append(errs, readErr)
	}
	if path == "." && !opts.Recursive {
		prefix = ""
	}
	add := func(name string, info fs.FileInfo, err error) {
		if err != nil {
			errs = append(errs, err)
			return
		}
		entry, err := makeEntry(ctx, name, prefix+name, info)
		if err != nil {
			errs = append(errs, err)
		}
		entries = append(entries, entry)
	}
	if opts.All {
		for _, name := range []string{".", ".."} {
			target := prefix + name
			if runenv.Get(ctx).FS != nil {
				// fs.FS paths cannot contain dot components. At the root,
				// the parent is the root itself.
				target = slashpath.Clean(path)
				if name == ".." {
					target = slashpath.Dir(target)
				}
			}
			i, err := lstat(ctx, target)
			add(name, i, err)
		}
	}

	for _, child := range children {
		if ctx.Err() != nil {
			break
		}
		if strings.HasPrefix(child.Name(), ".") && !opts.All && !opts.AlmostAll {
			continue
		}
		i, err := child.Info()
		add(child.Name(), i, err)
	}
	sort.Slice(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if opts.Reverse {
			a, b = b, a
		}
		if opts.SortSize {
			if a.Info.Size() != b.Info.Size() {
				return a.Info.Size() > b.Info.Size()
			}
		} else if opts.SortTime && !a.Info.ModTime().Equal(b.Info.ModTime()) {
			return a.Info.ModTime().After(b.Info.ModTime())
		}
		return a.Name < b.Name
	})
	return entries, errors.Join(errs...)
}

// Run writes listings to w. With no paths it lists the current directory.
// Multiple operands are processed in argument order with directory headers.
// Filesystem errors do not prevent later operands from being listed; output
// errors stop processing immediately. Errors are returned, never printed.
func Run(w io.Writer, paths []string, opts Options) error {
	return RunContext(context.Background(), w, paths, opts)
}

// RunContext is Run with cooperative cancellation between operands and writes.
func RunContext(ctx context.Context, w io.Writer, paths []string, opts Options) error {
	if len(paths) == 0 {
		paths = []string{"."}
	}
	prefix := ""
	var pending []Entry
	columns := opts.Columns && !opts.Long
	flush := func() error {
		if len(pending) == 0 {
			return nil
		}
		err := writeColumns(ctx, w, pending, opts)
		prefix = "\n"
		pending = nil
		return err
	}
	err := walk(ctx, paths, opts, func(dir string, entries []Entry) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if columns && dir == "" {
			pending = append(pending, entries...)
			return nil
		}
		if err := flush(); err != nil {
			return err
		}
		if dir != "" && (len(paths) > 1 || opts.Recursive) {
			if _, err := fmt.Fprintf(w, "%s%s:\n", prefix, display(dir)); err != nil {
				return err
			}
			prefix = "\n"
		}
		if columns {
			return writeColumns(ctx, w, entries, opts)
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			line, _ := render(entry, opts)
			if _, err := fmt.Fprintln(w, line); err != nil {
				return err
			}
			prefix = "\n"
		}
		return nil
	})
	return errors.Join(err, flush())
}

// Quote control characters to keep filenames from injecting terminal commands
// or splitting a one-entry-per-line listing. Ordinary names remain unchanged.
func display(s string) string {
	for _, r := range s {
		if r < 32 || r == 127 || (r >= 128 && r <= 159) || r == '\ufffd' {
			return fmt.Sprintf("%q", s)
		}
	}
	return s
}
