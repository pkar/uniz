package archiveutil

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// CreateOptions configures archive creation. By default directories are
// traversed recursively, tar is uncompressed and ZIP uses deflate.
type CreateOptions struct {
	Directory   string      // Base for relative source paths.
	Gzip        bool        // Compress tar output.
	Store       bool        // Store ZIP entries without compression.
	NoRecurse   bool        // Add directory entries without visiting their children.
	Verbose     io.Writer   // Optional member name listing.
	ExcludeFile fs.FileInfo // Skip a previous version of the output archive.
}

// CreateTar writes a tar stream and optionally wraps it in gzip.
func CreateTar(ctx context.Context, dst io.Writer, paths []string, opts CreateOptions) error {
	plan, err := prepare(ctx, dst, paths, opts)
	if err != nil {
		return err
	}
	var out io.Writer = writer{ctx, dst}
	var gz *gzip.Writer
	if opts.Gzip {
		gz = gzip.NewWriter(out)
		out = gz
	}
	tw := tar.NewWriter(out)
	err = plan.create(ctx, opts, func(name string, info fs.FileInfo, link string) (io.Writer, error) {
		h, err := tar.FileInfoHeader(info, link)
		if err != nil {
			return nil, err
		}
		h.Name = name
		return tw, tw.WriteHeader(h)
	})
	err = errors.Join(err, tw.Close())
	if gz != nil {
		err = errors.Join(err, gz.Close())
	}
	return err
}

// CreateZip writes a new ZIP archive.
func CreateZip(ctx context.Context, dst io.Writer, paths []string, opts CreateOptions) error {
	plan, err := prepare(ctx, dst, paths, opts)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(writer{ctx, dst})
	err = plan.create(ctx, opts, func(name string, info fs.FileInfo, link string) (io.Writer, error) {
		h, err := zip.FileInfoHeader(info)
		if err != nil {
			return nil, err
		}
		h.Name = name
		if info.Mode().IsRegular() && !opts.Store {
			h.Method = zip.Deflate
		}
		entry, err := zw.CreateHeader(h)
		if err == nil && link != "" {
			_, err = io.WriteString(entry, link)
		}
		return entry, err
	})
	return errors.Join(err, zw.Close())
}

type writeHeader func(name string, info fs.FileInfo, link string) (io.Writer, error)

type archiveInput struct{ src, base string }

type archivePlan struct {
	inputs           []archiveInput
	output, previous fs.FileInfo
}

func (p *archivePlan) isOutput(info fs.FileInfo) bool {
	return p.output != nil && os.SameFile(info, p.output) || p.previous != nil && os.SameFile(info, p.previous)
}

// Check every explicit operand before initializing the archive writer.
// Even closing an empty tar or ZIP writer would alter a caller's file.
func prepare(ctx context.Context, dst io.Writer, paths []string, opts CreateOptions) (*archivePlan, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, errors.New("no archive inputs")
	}
	plan := &archivePlan{previous: opts.ExcludeFile}
	if f, ok := dst.(*os.File); ok {
		var err error
		if plan.output, err = f.Stat(); err != nil {
			return nil, err
		}
	}
	for _, p := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if p == "" {
			return nil, errors.New("empty input path")
		}
		src := p
		if opts.Directory != "" && !filepath.IsAbs(src) {
			src = opts.Directory + string(os.PathSeparator) + src
		}
		src = strings.TrimRight(src, "/")
		if src == "" {
			src = "/"
		}
		// WalkDir joins child names lexically. Resolve directory operands
		// first so "link/../dir" always visits the intended tree.
		initial, err := os.Lstat(src)
		if err != nil {
			return nil, err
		}
		if plan.isOutput(initial) {
			return nil, fmt.Errorf("%s: archive cannot include itself", src)
		}
		if initial.IsDir() {
			src, err = filepath.EvalSymlinks(src)
			if err != nil {
				return nil, err
			}
		}
		base := filepath.Clean(p)
		if !filepath.IsLocal(base) {
			base = filepath.Base(base)
		}
		if base == ".." || !filepath.IsLocal(base) {
			return nil, fmt.Errorf("invalid archive input %q", p)
		}
		plan.inputs = append(plan.inputs, archiveInput{src, base})
	}
	return plan, nil
}

func (plan *archivePlan) create(ctx context.Context, opts CreateOptions, header writeHeader) error {
	seen := make(map[string]bool)
	for _, input := range plan.inputs {
		src, base := input.src, input.base
		err := filepath.WalkDir(src, func(filename string, de fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			info, err := de.Info()
			if err != nil {
				return err
			}
			// Ignore both the staging file and an older archive being replaced.
			if plan.isOutput(info) {
				if filename == src {
					return fmt.Errorf("%s: archive cannot include itself", filename)
				}
				return nil
			}
			rel, err := filepath.Rel(src, filename)
			if err != nil {
				return err
			}
			name := filepath.ToSlash(filepath.Join(base, rel))
			if name == "." && info.IsDir() {
				if opts.NoRecurse {
					return filepath.SkipDir
				}
				return nil
			}
			if _, err := cleanMember(name); err != nil {
				return err
			}
			if seen[name] {
				return fmt.Errorf("duplicate archive entry %q", name)
			}
			seen[name] = true
			var link string
			switch {
			case info.IsDir():
				name += "/"
			case info.Mode()&os.ModeSymlink != 0:
				link, err = os.Readlink(filename)
				if err != nil {
					return err
				}
				if err = checkLink(name, link); err != nil {
					return err
				}
			case !info.Mode().IsRegular():
				return fmt.Errorf("%s: unsupported file type", filename)
			}
			w, err := header(name, info, link)
			if err != nil {
				return err
			}
			if info.Mode().IsRegular() {
				if err := copyMember(ctx, w, filename, info); err != nil {
					return err
				}
			}
			if opts.Verbose != nil {
				if _, err := fmt.Fprintln(opts.Verbose, name); err != nil {
					return err
				}
			}
			if info.IsDir() && opts.NoRecurse {
				return filepath.SkipDir
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func copyMember(ctx context.Context, dst io.Writer, name string, info fs.FileInfo) error {
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(current, info) {
		return fmt.Errorf("%s: file changed while archiving", name)
	}
	_, err = io.CopyN(dst, reader{ctx, f}, info.Size())
	return err
}
