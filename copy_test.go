package uniz_test

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/pkar/uniz"
)

func TestRecursiveCopyDestinationAliases(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "src/data", "original")
	write(t, "src/sub/file", "contents")
	write(t, "dst/other", "keep")
	write(t, "outside/file", "untouched")
	if err := os.Link("src/data", "dst/data"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../outside", "dst/sub"); err != nil {
		t.Fatal(err)
	}
	err := uniz.Copy(t.Context(), "src", "dst", uniz.CopyOptions{Recursive: true})
	if !errors.Is(err, uniz.ErrSameFile) || !errors.Is(err, uniz.ErrNotDirectory) {
		t.Fatalf("expected hard link and directory symlink errors, got %v", err)
	}
	if read(t, "src/data") != "original" || read(t, "outside/file") != "untouched" {
		t.Fatal("recursive copy wrote through an alias")
	}
}

func TestCopyNoClobberAndUpdate(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "a", "new")
	write(t, "b", "old")
	for _, delta := range []int64{1, 0, -1} {
		a, b := time.Unix(100, 0), time.Unix(100+delta, 0)
		if err := os.Chtimes("a", a, a); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes("b", b, b); err != nil {
			t.Fatal(err)
		}
		if _, err := run(t, "", "cp", "-nu", "a", "b"); err != nil || read(t, "b") != "old" {
			t.Fatalf("cp -nu delta %d: %v", delta, err)
		}
		want := "old"
		if delta < 0 {
			want = "new"
		}
		if _, err := run(t, "", "cp", "-u", "a", "b"); err != nil || read(t, "b") != want {
			t.Fatalf("cp -u delta %d: %v", delta, err)
		}
	}
	write(t, "tree/existing", "overwrite")
	write(t, "tree/missing", "add")
	write(t, "backup/tree/existing", "keep")
	if err := os.Symlink("absent", "backup/tree/dangling"); err != nil {
		t.Fatal(err)
	}
	write(t, "tree/dangling", "data")
	if _, err := run(t, "", "cp", "-rn", "tree", "backup"); err != nil {
		t.Fatal(err)
	}
	if read(t, "backup/tree/existing") != "keep" || read(t, "backup/tree/missing") != "add" || exists("backup/tree/absent") {
		t.Fatal("cp -rn failed to merge without overwriting")
	}
	if _, err := run(t, "", "cp", "-r", "tree", "backup"); !errors.Is(err, uniz.ErrUnsupportedType) || exists("backup/tree/absent") {
		t.Fatalf("recursive copy through dangling symlink: %v", err)
	}
}

func TestCopyPreservesSymlinkParentTraversal(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "actual/src/data", "correct")
	write(t, "src/data", "wrong")
	write(t, "actual/sub/file", "data")
	if err := os.Symlink("actual/sub", "link"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "", "cp", "-r", "link/../src", "copy"); err != nil || read(t, "copy/data") != "correct" {
		t.Fatal(err)
	}
	if _, err := run(t, "", "cp", "src/data", "link/.."); err != nil || read(t, "actual/data") != "wrong" || exists("data") {
		t.Fatal(err)
	}
	if err := uniz.Copy(t.Context(), "actual/src", "link/../src/new", uniz.CopyOptions{Recursive: true}); !errors.Is(err, uniz.ErrIntoItself) || exists("actual/src/new") {
		t.Fatal(err)
	}
	if err := uniz.Copy(t.Context(), "src", "link/", uniz.CopyOptions{Recursive: true}); !errors.Is(err, uniz.ErrNotDirectory) || exists("actual/sub/data") {
		t.Fatal(err)
	}
}
