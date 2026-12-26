package archiveutil

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Entry describes an archive member. Names use slash separators.
type Entry struct {
	Name    string
	Size    int64
	Mode    fs.FileMode
	ModTime time.Time
}

// ExtractOptions configures tar and ZIP reading. The default extracts all
// entries into the current directory, replacing regular files atomically.
type ExtractOptions struct {
	Directory       string
	Names           []string // Exact names or directory prefixes. ZIP also accepts shell globs.
	StripComponents int
	KeepExisting    bool              // Skip existing regular files.
	NoOverwrite     bool              // Fail on existing regular files.
	MaxBytes        int64             // Maximum total expanded size of selected files (0 means unlimited).
	Stdout          io.Writer         // Send regular file contents here instead of extracting.
	List            func(Entry) error // Report entries instead of extracting.
	Verbose         io.Writer         // Optional listing of extracted names.
	ExcludeFile     fs.FileInfo       // Reject replacement of the input archive.
}

// ExtractTar reads an uncompressed or gzip-compressed tar stream.
func ExtractTar(ctx context.Context, src io.Reader, opts ExtractOptions) error {
	return extract(ctx, opts, false, func(visit visitor) error {
		br := bufio.NewReader(reader{ctx, src})
		var input io.Reader = br
		var gz *gzip.Reader
		magic, err := br.Peek(2)
		if err != nil && err != io.EOF {
			return err
		}
		if string(magic) == "\x1f\x8b" {
			var err error
			gz, err = gzip.NewReader(br)
			if err != nil {
				return err
			}
			defer gz.Close()
			input = gz
		}
		tr := tar.NewReader(input)
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			h, err := tr.Next()
			if err == io.EOF {
				if gz != nil {
					// Consume the gzip trailer to validate the checksum.
					_, err = io.Copy(io.Discard, reader{ctx, gz})
					return err
				}
				return nil
			}
			if err != nil {
				return err
			}
			e := Entry{Name: h.Name, Mode: h.FileInfo().Mode(), Size: h.Size, ModTime: h.ModTime}
			var data io.Reader = tr
			switch h.Typeflag {
			case tar.TypeReg, tar.TypeRegA, tar.TypeDir:
			case tar.TypeSymlink:
				data = strings.NewReader(h.Linkname)
			default:
				e.Mode = fs.ModeIrregular
			}
			if err := visit(e, data); err != nil {
				return err
			}
		}
	})
}

// ExtractZip reads a ZIP archive. The caller supplies its exact byte length.
func ExtractZip(ctx context.Context, src io.ReaderAt, size int64, opts ExtractOptions) error {
	return extract(ctx, opts, true, func(visit visitor) error {
		z, err := zip.NewReader(src, size)
		if err != nil {
			return err
		}
		for _, f := range z.File {
			if err := ctx.Err(); err != nil {
				return err
			}
			e := Entry{Name: f.Name, Mode: f.Mode(), Size: int64(f.UncompressedSize64), ModTime: f.Modified}
			if opts.List != nil {
				if err := visit(e, nil); err != nil {
					return err
				}
				continue
			}
			r, err := f.Open()
			if err != nil {
				return err
			}
			if err = errors.Join(visit(e, r), r.Close()); err != nil {
				return err
			}
		}
		return nil
	})
}

type visitor func(Entry, io.Reader) error

func extract(ctx context.Context, opts ExtractOptions, globs bool, walk func(visitor) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if opts.StripComponents < 0 || opts.MaxBytes < 0 {
		return errors.New("negative archive limit")
	}
	var root *os.Root
	if opts.List == nil && opts.Stdout == nil {
		if opts.Directory == "" {
			opts.Directory = "."
		}
		var err error
		root, err = os.OpenRoot(opts.Directory)
		if err != nil {
			return err
		}
		defer root.Close()
	}
	matched := make([]bool, len(opts.Names))
	remaining := opts.MaxBytes
	err := walk(func(e Entry, src io.Reader) error {
		name := path.Clean(e.Name)
		selected := len(opts.Names) == 0
		for i, pattern := range opts.Names {
			p := path.Clean(pattern)
			ok := p == name || strings.HasPrefix(name, p+"/") || p == "."
			if !ok && globs {
				var err error
				ok, err = path.Match(p, name)
				if err != nil {
					return err
				}
			}
			if ok {
				selected, matched[i] = true, true
			}
		}
		if !selected {
			return nil
		}
		if e.Size < 0 {
			return fmt.Errorf("%q: invalid entry size", e.Name)
		}
		if opts.List != nil {
			return opts.List(e)
		}
		name, err := cleanMember(e.Name)
		if err != nil {
			return err
		}
		for range opts.StripComponents {
			_, rest, ok := strings.Cut(name, "/")
			if !ok {
				return nil
			}
			name = rest
		}
		if opts.MaxBytes > 0 {
			if e.Size > remaining {
				return fmt.Errorf("%q: archive size limit exceeded", e.Name)
			}
			remaining -= e.Size
		}
		if opts.Stdout != nil {
			if e.Mode.IsRegular() || opts.Stdout == io.Discard {
				_, err = io.Copy(writer{ctx, opts.Stdout}, reader{ctx, src})
			}
			return err
		}
		if err := extractMember(ctx, root, name, e, src, opts); err != nil {
			return fmt.Errorf("%q: %w", e.Name, err)
		}
		if opts.Verbose != nil {
			_, err = fmt.Fprintln(opts.Verbose, e.Name)
		}
		return err
	})
	if err != nil {
		return err
	}
	for i, ok := range matched {
		if !ok {
			return fmt.Errorf("%q: member not found", opts.Names[i])
		}
	}
	return nil
}

// Do not normalize away parent traversal. Reject ambiguous Windows paths
// even when running on a Unix host.
func cleanMember(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, "\\:\x00") || path.IsAbs(name) ||
		strings.Contains("/"+name+"/", "/../") || !filepath.IsLocal(filepath.FromSlash(name)) {
		return "", fmt.Errorf("unsafe archive path %q", name)
	}
	return path.Clean(name), nil
}

func checkLink(name, link string) error {
	// Redundant components like alias/.. are ambiguous if alias is a link.
	if link == "" || path.Clean(link) != link || strings.ContainsAny(link, "\\:\x00") || path.IsAbs(link) ||
		!filepath.IsLocal(filepath.FromSlash(path.Join(path.Dir(name), link))) {
		return fmt.Errorf("%s: unsafe link target %q", name, link)
	}
	return nil
}

// Create parents one by one, refusing to traverse even an in-root symlink.
// Root adds a second boundary if the destination changes concurrently.
func ensureDir(root *os.Root, name string) error {
	if name == "." {
		return nil
	}
	dir := "."
	for part := range strings.SplitSeq(name, "/") {
		dir = filepath.Join(dir, part)
		info, err := root.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			if err := root.Mkdir(dir, 0o755); err != nil {
				return err
			}
		} else if err != nil {
			return err
		} else if !info.IsDir() {
			return fmt.Errorf("%s: expected a directory", dir)
		}
	}
	return nil
}

func extractMember(ctx context.Context, root *os.Root, name string, e Entry, src io.Reader, opts ExtractOptions) error {
	if e.Mode.IsDir() {
		return ensureDir(root, name)
	}
	if !e.Mode.IsRegular() && e.Mode&fs.ModeSymlink == 0 {
		return errors.New("unsupported archive entry type")
	}
	if err := ensureDir(root, path.Dir(name)); err != nil {
		return err
	}
	dest := filepath.FromSlash(name)
	if info, err := root.Lstat(dest); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("destination is not a regular file")
		}
		if opts.KeepExisting {
			return nil
		}
		if opts.NoOverwrite {
			return fs.ErrExist
		}
		if opts.ExcludeFile != nil && os.SameFile(info, opts.ExcludeFile) {
			return errors.New("would replace input archive")
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if e.Mode&fs.ModeSymlink != 0 {
		raw, err := io.ReadAll(io.LimitReader(reader{ctx, src}, 4097))
		if err != nil {
			return err
		}
		if len(raw) > 4096 {
			return errors.New("symlink target too long")
		}
		if err := checkLink(name, string(raw)); err != nil {
			return err
		}
		return root.Symlink(string(raw), dest)
	}
	// Stage adjacent to the destination. A bad CRC or a short read must
	// neither truncate an existing file nor modify any of its hard links.
	tmp := filepath.Join(filepath.Dir(dest), ".uniz-"+rand.Text())
	out, err := root.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_EXCL, e.Mode.Perm())
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	n, err := io.Copy(writer{ctx, out}, reader{ctx, src})
	if err = errors.Join(err, out.Close(), ctx.Err()); err != nil {
		return err
	}
	if n != e.Size {
		return io.ErrUnexpectedEOF
	}
	if opts.NoOverwrite || opts.KeepExisting {
		err = root.Link(tmp, dest)
		if opts.KeepExisting && errors.Is(err, fs.ErrExist) {
			return nil
		}
		return err
	}
	return root.Rename(tmp, dest)
}
