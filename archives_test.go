package uniz_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/pkar/uniz"
)

func TestGzipStreams(t *testing.T) {
	t.Chdir(t.TempDir())
	content := strings.Repeat("é\x00abc\n", 10000)
	compressed, err := run(t, content, "gzip", "-9")
	if err != nil {
		t.Fatal(err)
	}
	runCases(t, []commandCase{
		{"gunzip", []string{"gunzip"}, compressed, content, 0},
		{"zcat", []string{"zcat"}, compressed + compressed, content + content, 0},
		{"test", []string{"gzip", "-t"}, compressed, "", 0},
		{"truncated", []string{"gzip", "-t"}, compressed[:len(compressed)-1], "", 1},
		{"junk", []string{"gunzip"}, "junk", "", 1},
	})
	var out bytes.Buffer
	if err := uniz.Zcat(t.Context(), &out, strings.NewReader(compressed)); err != nil || out.String() != content {
		t.Fatal(err)
	}
	if err := uniz.Gzip(t.Context(), failWriter{}, strings.NewReader("x"), uniz.GzipOptions{}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
	write(t, "a", content)
	if _, err := run(t, "", "gzip", "a"); err != nil || exists("a") || !exists("a.gz") {
		t.Fatal(err)
	}
	write(t, "a", "old")
	if _, err := run(t, "", "gunzip", "a.gz"); !errors.Is(err, os.ErrExist) || read(t, "a") != "old" {
		t.Fatal(err)
	}
	if _, err := run(t, "", "gunzip", "-kf", "a.gz"); err != nil || read(t, "a") != content || !exists("a.gz") {
		t.Fatal(err)
	}
	write(t, "a.gz", "garbage")
	if _, err := run(t, "", "gunzip", "-f", "a.gz"); err == nil || read(t, "a") != content || !exists("a.gz") {
		t.Fatal(err)
	}
}

func TestArchiveCommands(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "src/sub/data", "hello")
	write(t, "out/existing", "keep")
	runCases(t, []commandCase{
		{"create tar", []string{"tar", "czf", "a.tar.gz", "-C", "src", "sub"}, "", "", 0},
		{"list tar", []string{"tar", "-tf", "a.tar.gz"}, "", "sub/\nsub/data\n", 0},
		{"extract tar", []string{"tar", "-xf", "a.tar.gz", "-C", "out", "--strip-components=1"}, "", "", 0},
		{"pipe tar", []string{"tar", "-xOf", "a.tar.gz", "sub/data"}, "", "hello", 0},
		{"missing", []string{"tar", "-xOf", "a.tar.gz", "missing"}, "", "", 1},
		{"extra mode", []string{"tar", "-cxf", "bad"}, "", "", 2},
		{"create zip", []string{"zip", "-qr", "a.zip", "src"}, "", "", 0},
		{"list zip", []string{"unzip", "-Z1", "a.zip"}, "", "src/\nsrc/sub/\nsrc/sub/data\n", 0},
		{"stream zip", []string{"unzip", "-p", "a.zip", "src/sub/*"}, "", "hello", 0},
		{"extract zip", []string{"unzip", "-q", "a.zip", "-d", "out"}, "", "", 0},
		{"verify zip", []string{"unzip", "-t", "a.zip"}, "", "", 0},
	})
	if read(t, "out/data") != "hello" || read(t, "out/src/sub/data") != "hello" {
		t.Fatal("bad extraction")
	}
	data, err := run(t, "", "tar", "-cf", "-", "-C", "src", ".")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := run(t, data, "tar", "-tf", "-"); err != nil || got != "sub/\nsub/data\n" {
		t.Fatal(got, err)
	}
	if _, err := run(t, "", "tar", "-cf", "src/sub/self.tar", "-C", "src", "."); err != nil {
		t.Fatal(err)
	}
	if got, err := run(t, "", "tar", "-tf", "src/sub/self.tar"); err != nil || strings.Contains(got, "self.tar") {
		t.Fatal(got, err)
	}
}

func TestArchiveRejectsExplicitOutput(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "data", "hello")
	write(t, "old.zip", "keep")
	if err := os.Link("old.zip", "alias"); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"tar", "-cf", "old.zip", "old.zip"},
		{"zip", "--force", "old.zip", "old.zip"},
		{"tar", "-czvf", "old.zip", "data", "alias"},
		{"zip", "--force", "old.zip", "data", "alias"},
	} {
		if out, err := run(t, "", args...); err == nil || out != "" || read(t, "old.zip") != "keep" {
			t.Errorf("%v: output %q, err %v", args, out, err)
		}
	}
	for _, create := range []func(context.Context, io.Writer, []string, uniz.CreateArchiveOptions) error{uniz.CreateZip, uniz.CreateTar} {
		f, err := os.OpenFile("old.zip", os.O_WRONLY|os.O_APPEND, 0)
		if err != nil {
			t.Fatal(err)
		}
		err = create(t.Context(), f, []string{"data", "alias"}, uniz.CreateArchiveOptions{Gzip: true})
		if closeErr := f.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		if err == nil || read(t, "old.zip") != "keep" {
			t.Errorf("typed archive wrote to an input, err=%v", err)
		}
	}
}

func TestArchiveOmitsImplicitOutput(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "tree/data", "content")
	write(t, "tree/archive.zip", "old")
	if _, err := run(t, "", "zip", "--force", "-qr", "tree/archive.zip", "tree"); err != nil {
		t.Fatal(err)
	}
	if got, err := run(t, "", "unzip", "-Z1", "tree/archive.zip"); err != nil || got != "tree/\ntree/data\n" {
		t.Fatal(got, err)
	}
}

func TestArchiveLimitsAndLinks(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "src/one", "1")
	write(t, "src/two", "2")
	if err := os.Symlink("one", "src/alias"); err != nil {
		t.Skip(err)
	}
	for _, zipMode := range []bool{false, true} {
		var b bytes.Buffer
		create := uniz.CreateTar
		if zipMode {
			create = uniz.CreateZip
		}
		if err := create(t.Context(), &b, []string{"src"}, uniz.CreateArchiveOptions{}); err != nil {
			t.Fatal(err)
		}
		extract := func(opts uniz.ExtractOptions) error {
			if zipMode {
				return uniz.ExtractZip(t.Context(), bytes.NewReader(b.Bytes()), int64(b.Len()), opts)
			}
			return uniz.ExtractTar(t.Context(), bytes.NewReader(b.Bytes()), opts)
		}
		if err := extract(uniz.ExtractOptions{MaxBytes: 1, Stdout: io.Discard, Names: []string{"src/one", "src/two"}}); err == nil {
			t.Fatal("size limit ignored")
		}
		dir := t.TempDir()
		if err := extract(uniz.ExtractOptions{Directory: dir}); err != nil {
			t.Fatal(err)
		}
		if target, err := os.Readlink(dir + "/src/alias"); err != nil || target != "one" {
			t.Fatal(target, err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := create(ctx, io.Discard, []string{"src"}, uniz.CreateArchiveOptions{}); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
}

func TestUnsafeArchiveEntries(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "outside", "preserved")
	if err := os.Mkdir("out", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("..", "out/link"); err != nil {
		t.Skip(err)
	}
	for _, name := range []string{"../outside", "link/outside", "/absolute", "a/../../outside", "..\\outside"} {
		var b bytes.Buffer
		tw := tar.NewWriter(&b)
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0644}); err != nil {
			t.Fatal(err)
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		opts := uniz.ExtractOptions{Directory: "out"}
		if err := uniz.ExtractTar(t.Context(), &b, opts); err == nil {
			t.Errorf("accepted tar entry %q", name)
		}
		b.Reset()
		zw := zip.NewWriter(&b)
		if _, err := zw.Create(name); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := uniz.ExtractZip(t.Context(), bytes.NewReader(b.Bytes()), int64(b.Len()), opts); err == nil {
			t.Errorf("accepted zip entry %q", name)
		}
		if read(t, "outside") != "preserved" {
			t.Fatal("escaped destination")
		}
	}
}
