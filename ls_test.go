package uniz_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pkar/uniz"
)

func TestRecursiveList(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "tree/a/sub/file", "")
	write(t, "tree/a/x", "")
	write(t, "tree/.hidden/secret", "")
	if err := os.Mkdir("tree/b", 0o755); err != nil {
		t.Fatal(err)
	}

	listing := filepath.FromSlash("tree:\na\nb\n\ntree/a:\nsub\nx\n\ntree/a/sub:\nfile\n\ntree/b:\n")
	runCases(t, []commandCase{
		{"depth first", []string{"ls", "-R", "tree"}, "", listing, 0},
		{"directory", []string{"ls", "-Rd", "tree"}, "", "tree\n", 0},
		{"missing first", []string{"ls", "missing", "tree", "-R"}, "", listing, 1},
		{"reverse", []string{"ls", "-rR", "tree"}, "",
			filepath.FromSlash("tree:\nb\na\n\ntree/b:\n\ntree/a:\nx\nsub\n\ntree/a/sub:\nfile\n"), 0},
		{"dot entries", []string{"ls", "-Ra", "tree/b"}, "",
			"tree/b:\n.\n..\n", 0},
		{"default path", []string{"ls", "-R"}, "",
			".:\ntree\n\n" + strings.ReplaceAll(listing, "tree", filepath.FromSlash("./tree")), 0},
	})

	entries, err := uniz.List(t.Context(), "tree", uniz.ListOptions{Recursive: true, AlmostAll: true})
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, entry := range entries {
		paths = append(paths, filepath.ToSlash(entry.Path))
	}
	want := []string{"tree/.hidden", "tree/a", "tree/b", "tree/.hidden/secret", "tree/a/sub", "tree/a/x", "tree/a/sub/file"}
	if !slices.Equal(paths, want) {
		t.Fatalf("paths %q, want %q", paths, want)
	}
}

func TestRecursiveListSymlinks(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "tree/a/file", "")
	if err := os.Symlink("..", "tree/a/up"); err != nil {
		t.Skip(err)
	}
	runCases(t, []commandCase{
		{"back link", []string{"ls", "-R", "tree"}, "",
			filepath.FromSlash("tree:\na\n\ntree/a:\nfile\nup\n"), 0},
		{"slash on link", []string{"ls", "-R", "tree/a/up/"}, "", "tree/a/up/\n", 0},
	})
	entries, err := uniz.List(t.Context(), "tree/a/up/", uniz.ListOptions{Recursive: true})
	if err != nil || len(entries) != 1 || entries[0].LinkTarget != ".." {
		t.Fatalf("got %+v, %v", entries, err)
	}
	// A lexical cleanup of the operand would list "." instead of "tree".
	if err := os.Symlink("tree/a", "link"); err != nil {
		t.Fatal(err)
	}
	entries, err = uniz.List(t.Context(), "link/..", uniz.ListOptions{Recursive: true})
	if err != nil || len(entries) != 3 || filepath.ToSlash(entries[1].Path) != "link/../a/file" {
		t.Fatalf("got %+v, %v", entries, err)
	}
}

func TestRecursiveListOutputFailure(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "tree/a/file", "")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	w := &cancelWriter{cancel: cancel}
	args := []string{"ls", "-R", "tree"}
	if err := uniz.New(uniz.Config{Stdout: w}).Run(ctx, args); !errors.Is(err, context.Canceled) || w.writes != 1 {
		t.Fatalf("err=%v writes=%d", err, w.writes)
	}
	if err := uniz.New(uniz.Config{Stdout: failWriter{}}).Run(t.Context(), args); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
}

func TestListSize(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "a", "a")
	write(t, "b", strings.Repeat("x", 1001))
	write(t, "c", strings.Repeat("x", 1001))
	for i, path := range []string{"a", "c", "b"} {
		tm := time.Unix(300-int64(i), 0)
		if err := os.Chtimes(path, tm, tm); err != nil {
			t.Fatal(err)
		}
	}
	runCases(t, []commandCase{
		{"size", []string{"ls", "-S"}, "", "b\nc\na\n", 0},
		{"reverse size", []string{"ls", "-rS"}, "", "a\nc\nb\n", 0},
		{"size wins", []string{"ls", "-tS"}, "", "b\nc\na\n", 0},
		{"time wins", []string{"ls", "-St"}, "", "a\nc\nb\n", 0},
		{"slash on file", []string{"ls", "-R", "a/"}, "", "", 1},
	})
	if err := os.Truncate("c", 999999); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"ls", "-l", "b", "--si"}, "1.1k"},
		{[]string{"ls", "-lh", "--si", "b"}, "1.1k"},
		{[]string{"ls", "--si", "-lh", "b"}, "1001"},
		{[]string{"ls", "-l", "--si", "c"}, "1.0M"},
	} {
		out, err := run(t, "", tc.args...)
		fields := strings.Fields(out)
		if err != nil || len(fields) != 5 || fields[1] != tc.want {
			t.Fatalf("%v: output %q, error %v, want size %s", tc.args, out, err, tc.want)
		}
	}
}
