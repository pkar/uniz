package text

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/pkar/uniz/internal/runenv"
)

// tailFile reads only the blocks needed to locate the suffix. Respect the
// caller's current offset, and leave it at the end of the snapshot.
func tailFile(ctx context.Context, dst io.Writer, f *os.File, off, end int64, opts SliceOptions) error {
	start := max(off, end-opts.Count)
	if !opts.Bytes {
		start = off
		term := recordTerm(opts.ZeroTerminated)
		remain := opts.Count
		buf := make([]byte, chunkSize)
		pos := end
		for pos > off && remain > 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
			n := min(int64(len(buf)), pos-off)
			pos -= n
			if _, err := f.ReadAt(buf[:n], pos); err != nil {
				return err
			}
			block := buf[:n]
			if pos+n == end && block[len(block)-1] == term {
				block = block[:len(block)-1]
			}
			for remain > 0 {
				i := bytes.LastIndexByte(block, term)
				if i < 0 {
					break
				}
				remain--
				if remain == 0 {
					start = pos + int64(i) + 1
				}
				block = block[:i]
			}
		}
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return err
	}
	_, err := io.CopyN(dst, reader{ctx, f}, end-start)
	return err
}

// FollowOptions describes a follow session. The initial zero count starts
// at EOF. ByName retries missing paths and switches when the file changes.
type FollowOptions struct {
	Initial  SliceOptions
	ByName   bool
	Interval time.Duration // Zero defaults to one second.
}

type followedFile struct {
	name, path string
	f          *os.File
}

// FollowTail follows named regular files, checking for changes at each poll.
// Only one file writes at a time, so the destination need not be synchronized.
func FollowTail(ctx context.Context, dst io.Writer, paths []string, opts FollowOptions) error {
	if len(paths) == 0 {
		return errors.New("tail: missing file")
	}
	if opts.Initial.Count < 0 {
		return ErrNegativeCount
	}
	if opts.Interval < 0 {
		return errors.New("tail: negative interval")
	}
	if opts.Interval == 0 {
		opts.Interval = time.Second
	}
	files := make([]followedFile, len(paths))
	defer func() {
		for _, file := range files {
			if file.f != nil {
				file.f.Close()
			}
		}
	}()
	last := -1
	header := func(i int) error {
		if len(paths) == 1 || i == last {
			return nil
		}
		prefix := ""
		if last >= 0 {
			prefix = "\n"
		}
		last = i
		_, err := fmt.Fprintf(dst, "%s==> %s <==\n", prefix, files[i].name)
		return err
	}
	for i, name := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		file := &files[i]
		file.name, file.path = name, runenv.Path(ctx, name)
		if err := file.open(); err != nil {
			if opts.ByName && errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		if err := header(i); err != nil {
			return err
		}
		if opts.Initial.Count == 0 && !opts.Initial.FromStart {
			if _, err := file.f.Seek(0, io.SeekEnd); err != nil {
				return err
			}
		} else if err := Tail(ctx, dst, file.f, opts.Initial); err != nil {
			return err
		}
	}
	ticker := time.NewTicker(opts.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
		for i := range files {
			file := &files[i]
			drain := func() error {
				if file.f == nil {
					return nil
				}
				return file.drain(ctx, dst, func() error { return header(i) })
			}
			// Drain the old descriptor before switching to a new file.
			if err := drain(); err != nil {
				return err
			}
			if opts.ByName {
				if err := file.open(); err != nil {
					if errors.Is(err, os.ErrNotExist) {
						continue
					}
					return err
				}
				if err := drain(); err != nil {
					return err
				}
			}
		}
	}
}

func (file *followedFile) open() error {
	info, err := os.Stat(file.path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("tail: %s: expected a regular file", file.name)
	}
	if file.f != nil {
		old, err := file.f.Stat()
		if err != nil {
			return err
		}
		if os.SameFile(old, info) {
			return nil
		}
	}
	f, err := os.Open(file.path)
	if err != nil {
		return err
	}
	if file.f != nil {
		file.f.Close()
	}
	file.f = f
	return nil
}

func (file *followedFile) drain(ctx context.Context, dst io.Writer, header func() error) error {
	info, err := file.f.Stat()
	if err != nil {
		return err
	}
	off, err := file.f.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	if info.Size() < off {
		off, err = file.f.Seek(0, io.SeekStart)
		if err != nil {
			return err
		}
	}
	if off == info.Size() {
		return nil
	}
	if err := header(); err != nil {
		return err
	}
	_, err = io.CopyN(writer{ctx, dst}, reader{ctx, file.f}, info.Size()-off)
	// A truncation between Stat and Read is handled at the next poll.
	if err == io.EOF {
		return nil
	}
	return err
}
