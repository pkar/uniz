package uniz_test

import (
	"bytes"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/pkar/uniz"
)

func TestDuAdvanced(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "d/a", "abcdef")
	write(t, "d/sub/ignore.tmp", "unused")
	if _, err := run(t, "", "du", "--exclude=[", "d"); uniz.ExitCode(err) != 2 {
		t.Fatalf("glob error %v", err)
	}
	if runtime.GOOS == "windows" {
		t.Skip("requires Unix filesystem metadata")
	}
	if err := os.Link("d/a", "d/hard"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a", "d/sym"); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "", "du", "-bxalL", "--exclude=*.tmp", "d")
	if err != nil || strings.Contains(out, "ignore") || strings.Count("\n"+out, "\n6\td/") != 3 {
		t.Fatal(out, err)
	}
	opts := uniz.DuOptions{Apparent: true, MaxDepth: -1, Dereference: true, OneFileSystem: true, Exclude: []string{"sub"}}
	report := func(uniz.DuEntry) error { return nil }
	n, err := uniz.DiskUsage(t.Context(), "d", opts, report)
	if err != nil {
		t.Fatal(err)
	}
	opts.CountLinks = true
	m, err := uniz.DiskUsage(t.Context(), "d", opts, report)
	if err != nil || m-n != 12 {
		t.Fatalf("totals %d %d %v", n, m, err)
	}
	if err := os.Symlink("..", "d/sub/up"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "", "du", "-L", "d"); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write(t, dir+"/file", "x")
	var b bytes.Buffer
	r := uniz.New(uniz.Config{Dir: dir, Stdout: &b})
	if err := r.Run(t.Context(), []string{"du", "-b", "file"}); err != nil || b.String() != "1\tfile\n" {
		t.Fatal(b.String(), err)
	}
}

func TestDfAdvanced(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unsupported platform")
	}
	u, err := uniz.DiskFree(".")
	if err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "", "df", "-iT", "-t", "unused", "-t", u.Type, ".")
	if err != nil || !strings.Contains(out, "IUse%") || !strings.Contains(out, u.Type) {
		t.Fatal(out, err)
	}
	// APFS inode capacity is dynamic. Check consistency within one sample.
	_, row, _ := strings.Cut(out, "\n")
	fields := strings.Fields(strings.TrimPrefix(row, u.Filesystem))
	if len(fields) < 5 || fields[0] != u.Type {
		t.Fatalf("unexpected inode row %q", row)
	}
	var counts [3]uint64
	for i := range counts {
		counts[i], err = strconv.ParseUint(fields[i+1], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
	}
	if counts[0] != counts[1]+counts[2] {
		t.Fatalf("inconsistent inode counts %v", counts)
	}
	if out, err := run(t, "", "df", "-x", u.Type, "."); err == nil || out != "" {
		t.Fatal(out, err)
	}
	if _, err := run(t, "", "df", "-t", u.Type, "-x", u.Type, "."); uniz.ExitCode(err) != 2 {
		t.Fatal(err)
	}
}
