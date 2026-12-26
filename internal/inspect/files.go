package inspect

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pkar/uniz/internal/pathutil"
	"github.com/pkar/uniz/internal/runenv"
)

// FileType describes the best-effort identification of a file.
type FileType struct{ Description, MIME, Encoding string }

// Identify sniffs up to 8 KiB. Detection uses content, never filename suffixes.
func Identify(ctx context.Context, src io.Reader) (FileType, error) {
	data, err := io.ReadAll(io.LimitReader(reader{ctx, src}, 8192))
	if err != nil {
		return FileType{}, err
	}
	if len(data) == 0 {
		return FileType{"empty", "inode/x-empty", "binary"}, nil
	}
	for _, sig := range []struct{ magic, description, mime string }{
		{"\x7fELF", "ELF binary", "application/x-elf"},
		{"MZ", "DOS/Windows executable", "application/x-dosexec"},
		{"\xcf\xfa\xed\xfe", "Mach-O 64-bit binary", "application/x-mach-binary"},
		{"\xfe\xed\xfa\xcf", "Mach-O 64-bit binary", "application/x-mach-binary"},
		{"\xca\xfe\xba\xbe", "Java class or Mach-O universal binary", "application/octet-stream"},
		{"\x1f\x8b", "gzip compressed data", "application/gzip"},
		{"PK\x03\x04", "Zip archive data", "application/zip"},
		{"PK\x05\x06", "Zip archive data", "application/zip"},
		{"BZh", "bzip2 compressed data", "application/x-bzip2"},
		{"\xfd7zXZ\x00", "XZ compressed data", "application/x-xz"},
		{"SQLite format 3\x00", "SQLite 3 database", "application/vnd.sqlite3"},
		{"%PDF-", "PDF document", "application/pdf"},
		{"\x89PNG\r\n\x1a\n", "PNG image data", "image/png"},
		{"\xff\xd8\xff", "JPEG image data", "image/jpeg"},
		{"GIF8", "GIF image data", "image/gif"},
	} {
		if bytes.HasPrefix(data, []byte(sig.magic)) {
			return FileType{sig.description, sig.mime, "binary"}, nil
		}
	}
	if len(data) >= 262 && string(data[257:262]) == "ustar" {
		return FileType{"tar archive", "application/x-tar", "binary"}, nil
	}
	mime, _, _ := strings.Cut(http.DetectContentType(data), ";")
	if strings.HasPrefix(mime, "text/") {
		encoding, desc := "us-ascii", "ASCII text"
		for p := data; len(p) > 0; {
			r, size := utf8.DecodeRune(p)
			if size == 1 && r == utf8.RuneError {
				if len(data) == 8192 && !utf8.FullRune(p) {
					break
				}
				return FileType{"data", "application/octet-stream", "binary"}, nil
			}
			if r >= utf8.RuneSelf {
				encoding, desc = "utf-8", "Unicode text, UTF-8 text"
			}
			if r == 0 {
				return FileType{"data", "application/octet-stream", "binary"}, nil
			}
			p = p[size:]
		}
		switch {
		case bytes.HasPrefix(data, []byte("#!")):
			desc = "script, " + desc
		case mime == "text/html":
			desc = "HTML document, " + desc
		case mime == "text/xml":
			desc = "XML document, " + desc
		case json.Valid(data) && bytes.IndexAny(bytes.TrimSpace(data), "{[") == 0:
			desc, mime = "JSON text data", "application/json"
		}
		return FileType{desc, mime, encoding}, nil
	}
	desc := "data"
	if mime != "application/octet-stream" {
		desc = mime + " data"
	}
	return FileType{desc, mime, "binary"}, nil
}

func lstat(ctx context.Context, name string) (fs.FileInfo, error) {
	if f := runenv.Get(ctx).FS; f != nil {
		p := strings.TrimPrefix(name, "./")
		if !fs.ValidPath(p) {
			return nil, &fs.PathError{Op: "lstat", Path: name, Err: fs.ErrInvalid}
		}
		return fs.Lstat(f, p)
	}
	return os.Lstat(runenv.Path(ctx, name))
}

func readlink(ctx context.Context, name string) (string, error) {
	if f := runenv.Get(ctx).FS; f != nil {
		return fs.ReadLink(f, strings.TrimPrefix(name, "./"))
	}
	return os.Readlink(runenv.Path(ctx, name))
}

// Display quotes paths containing control characters or invalid UTF-8.
func Display(s string) string {
	if !utf8.ValidString(s) || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return strconv.Quote(s)
	}
	return s
}

func trimDirectorySlash(name string) string {
	root := strings.TrimRight(name, "/")
	if root == "" && name != "" {
		return "/"
	}
	return root
}

// File identifies a path without opening special files. It reports the
// target of a symbolic link only if follow is true.
func File(ctx context.Context, name string, follow bool) (FileType, error) {
	if err := ctx.Err(); err != nil {
		return FileType{}, err
	}
	name = trimDirectorySlash(name)
	info, err := lstat(ctx, name)
	if err != nil {
		return FileType{}, err
	}
	if info.Mode()&fs.ModeSymlink != 0 && follow {
		info, err = runenv.Stat(ctx, name)
		if err != nil {
			return FileType{}, err
		}
	}
	switch info.Mode().Type() {
	case fs.ModeSymlink:
		target, err := readlink(ctx, name)
		if err != nil {
			return FileType{}, err
		}
		return FileType{"symbolic link to " + Display(target), "inode/symlink", "binary"}, nil
	case fs.ModeDir:
		return FileType{"directory", "inode/directory", "binary"}, nil
	case fs.ModeSocket:
		return FileType{"socket", "inode/socket", "binary"}, nil
	case fs.ModeNamedPipe:
		return FileType{"fifo (named pipe)", "inode/fifo", "binary"}, nil
	case 0:
		f, err := runenv.Open(ctx, name)
		if err != nil {
			return FileType{}, err
		}
		defer f.Close()
		return Identify(ctx, f)
	default:
		return FileType{"special file", "application/octet-stream", "binary"}, nil
	}
}

// TreeOptions controls directory selection and rendering. Symlinks are
// displayed as links and never deliberately followed.
type TreeOptions struct {
	All, Directories, FullPath, NoReport, DirsFirst bool
	Depth                                           int    // Maximum number of levels below the root, 0 for unlimited.
	Ignore                                          string // Shell-style glob matched against entry basenames.
}

// Tree prints a directory hierarchy in name order, including empty directories.
func Tree(ctx context.Context, dst io.Writer, root string, o TreeOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if o.Depth < 0 {
		return errors.New("negative depth")
	}
	if _, err := filepath.Match(o.Ignore, ""); err != nil {
		return err
	}
	if root == "" {
		root = "."
	}
	root = trimDirectorySlash(root)
	info, err := lstat(ctx, root)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s: not a directory", root)
	}
	if _, err := fmt.Fprintln(dst, Display(root)); err != nil {
		return err
	}
	var dirs, files int
	var errs []error
	var visit func(string, string, int) error
	visit = func(name, prefix string, level int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if o.Depth > 0 && level >= o.Depth {
			return nil
		}
		var entries []fs.DirEntry
		var err error
		if f := runenv.Get(ctx).FS; f != nil {
			entries, err = fs.ReadDir(f, strings.TrimPrefix(name, "./"))
		} else {
			entries, err = os.ReadDir(runenv.Path(ctx, name))
		}
		if err != nil {
			errs = append(errs, err)
		}
		keep := entries[:0]
		var tail []fs.DirEntry
		for _, entry := range entries {
			if !o.All && strings.HasPrefix(entry.Name(), ".") || o.Directories && !entry.IsDir() {
				continue
			}
			if match, _ := filepath.Match(o.Ignore, entry.Name()); match {
				continue
			}
			if o.DirsFirst && !entry.IsDir() {
				tail = append(tail, entry)
			} else {
				keep = append(keep, entry)
			}
		}
		keep = append(keep, tail...)
		for i, entry := range keep {
			if err := ctx.Err(); err != nil {
				return err
			}
			path := pathutil.Child(name, entry.Name())
			if runenv.Get(ctx).FS != nil {
				path = strings.TrimSuffix(name, "/") + "/" + entry.Name()
			}
			display := Display(entry.Name())
			if o.FullPath {
				display = Display(path)
			}
			if entry.Type()&fs.ModeSymlink != 0 {
				target, err := readlink(ctx, path)
				if err != nil {
					errs = append(errs, err)
				} else {
					display += " -> " + Display(target)
				}
			}
			branch, indent := "├── ", "│   "
			if i == len(keep)-1 {
				branch, indent = "└── ", "    "
			}
			if _, err := fmt.Fprintln(dst, prefix+branch+display); err != nil {
				return err
			}
			if entry.IsDir() {
				dirs++
				if err := visit(path, prefix+indent, level+1); err != nil {
					return err
				}
			} else {
				files++
			}
		}
		return nil
	}
	if err := visit(root, "", 0); err != nil {
		return errors.Join(append(errs, err)...)
	}
	if !o.NoReport {
		d, f := "directories", "files"
		if dirs == 1 {
			d = "directory"
		}
		if files == 1 {
			f = "file"
		}
		report := fmt.Sprintf("\n%d %s", dirs, d)
		if !o.Directories {
			report += fmt.Sprintf(", %d %s", files, f)
		}
		if _, err := fmt.Fprintln(dst, report); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
