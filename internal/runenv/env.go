// Package runenv carries per-run settings without changing process globals.
package runenv

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/pkar/uniz/internal/pathutil"
)

type Settings struct {
	Dir   string
	FS    fs.FS
	Env   []string
	Allow []string
}
type key struct{}

func With(ctx context.Context, s Settings) context.Context { return context.WithValue(ctx, key{}, s) }
func Get(ctx context.Context) Settings                     { s, _ := ctx.Value(key{}).(Settings); return s }

// Path resolves an ordinary host path without cleaning symlink/.. components.
func Path(ctx context.Context, path string) string {
	return pathutil.From(Get(ctx).Dir, path)
}

func Open(ctx context.Context, name string) (fs.File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f := Get(ctx).FS; f != nil {
		name = strings.TrimPrefix(name, "./")
		if !fs.ValidPath(name) {
			return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
		}
		return f.Open(name)
	}
	return os.Open(Path(ctx, name))
}

func Environ(ctx context.Context) []string {
	if env := Get(ctx).Env; env != nil {
		return env
	}
	return os.Environ()
}
func Lookup(ctx context.Context, name string) (string, bool) {
	env := Get(ctx).Env
	if env == nil {
		return os.LookupEnv(name)
	}
	for i := len(env) - 1; i >= 0; i-- {
		k, v, ok := strings.Cut(env[i], "=")
		if ok && k == name {
			return v, true
		}
	}
	return "", false
}

var ErrDenied = errors.New("command not allowed")
var ErrRestricted = errors.New("command unavailable with restricted filesystem")

func ReadFile(ctx context.Context, name string) ([]byte, error) {
	f, err := Open(ctx, name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}
func Stat(ctx context.Context, name string) (fs.FileInfo, error) {
	if f := Get(ctx).FS; f != nil {
		return fs.Stat(f, strings.TrimPrefix(name, "./"))
	}
	return os.Stat(Path(ctx, name))
}
func WalkDir(ctx context.Context, name string, fn fs.WalkDirFunc) error {
	if f := Get(ctx).FS; f != nil {
		return fs.WalkDir(f, strings.TrimPrefix(name, "./"), fn)
	}
	info, err := Lstat(ctx, name)
	if err != nil {
		err = fn(name, nil, err)
	} else {
		err = walkHost(ctx, name, fs.FileInfoToDirEntry(info), fn)
	}
	if err == fs.SkipDir || err == fs.SkipAll {
		return nil
	}
	return err
}

// filepath.WalkDir cleans child paths, which can redirect traversal when
// a symlink is followed by ".." in the operand or configured directory.
func walkHost(ctx context.Context, name string, d fs.DirEntry, fn fs.WalkDirFunc) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := fn(name, d, nil); err != nil || !d.IsDir() {
		if err == fs.SkipDir && d.IsDir() {
			return nil
		}
		return err
	}
	entries, err := ReadDir(ctx, name)
	if err != nil {
		if err := fn(name, d, err); err != nil {
			if err == fs.SkipDir {
				return nil
			}
			return err
		}
	}
	if name == "." {
		name = ""
	}
	for _, child := range entries {
		if err := walkHost(ctx, pathutil.Child(name, child.Name()), child, fn); err != nil {
			if err == fs.SkipDir {
				break
			}
			return err
		}
	}
	return nil
}

func Lstat(ctx context.Context, name string) (fs.FileInfo, error) {
	if f := Get(ctx).FS; f != nil {
		return fs.Lstat(f, strings.TrimPrefix(name, "./"))
	}
	return os.Lstat(Path(ctx, name))
}

func ReadDir(ctx context.Context, name string) ([]fs.DirEntry, error) {
	if f := Get(ctx).FS; f != nil {
		return fs.ReadDir(f, strings.TrimPrefix(name, "./"))
	}
	return os.ReadDir(Path(ctx, name))
}
