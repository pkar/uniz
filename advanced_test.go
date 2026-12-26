package uniz_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pkar/uniz"
)

func TestAdvancedModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permissions")
	}
	t.Chdir(t.TempDir())
	runCases(t, []commandCase{
		{"create parents", []string{"mkdir", "-pv", "-m", "0701", "a/b"}, "", "mkdir: created directory 'a'\nmkdir: created directory 'a/b'\n", 0},
		{"existing directory", []string{"mkdir", "-pvm777", "a/b"}, "", "", 0},
		{"symbolic", []string{"mkdir", "-m", "u=rwx,g=rx,o=", "private"}, "", "", 0},
		{"invalid", []string{"mkdir", "-m", "888", "unused"}, "", "", 2},
	})
	if perm(t, "a/b") != 0701 || perm(t, "private") != 0750 || exists("unused") {
		t.Fatal("wrong directory mode or side effect")
	}
	write(t, "target", "file")
	if err := os.Chmod("target", 0600); err != nil {
		t.Fatal(err)
	}
	runCases(t, []commandCase{
		{"reference", []string{"chmod", "-c", "--reference=a/b", "target"}, "", "mode of 'target' changed from 0600 (rw-------) to 0701 (rwx-----x)\n", 0},
		{"unchanged", []string{"chmod", "-c", "701", "target"}, "", "", 0},
		{"retained", []string{"chmod", "-v", "701", "target"}, "", "mode of 'target' retained as 0701 (rwx-----x)\n", 0},
		{"missing reference", []string{"chmod", "--reference", "missing", "target"}, "", "", 1},
	})
	if perm(t, "target") != 0701 {
		t.Fatal("chmod did not change permission")
	}
}

func TestAdvancedTouch(t *testing.T) {
	t.Chdir(t.TempDir())
	invalid := [][]string{{"-t", "202412021234.9"}, {"-t", "202413021230"}, {"-d", "invalid"}, {"-d", "now", "-r", "another"}}
	for _, args := range invalid {
		if _, err := run(t, "", append(append([]string{"touch", "unused"}, args...), "unused2")...); uniz.ExitCode(err) != 2 || exists("unused") {
			t.Fatal(args, err)
		}
	}
	if _, err := run(t, "", "touch", "-t202305041201.02", "file"); err != nil {
		t.Fatal(err)
	}
	expected := time.Date(2023, 5, 4, 12, 1, 2, 0, time.Local)
	if _, err := run(t, "", "touch", "-a", "-d", "@123", "file"); err != nil {
		t.Fatal(err)
	}
	meta, err := uniz.Stat("file", true)
	if err != nil || !meta.Info.ModTime().Equal(expected) {
		t.Fatal(meta, err)
	}
	if !meta.HasSys {
		return
	}
	if meta.Atime.Unix() != 123 {
		t.Fatalf("atime = %v", meta.Atime)
	}
	if _, err := run(t, "", "touch", "-m", "-d", "@456", "file"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "", "touch", "-r", "file", "second"); err != nil {
		t.Fatal(err)
	}
	meta, err = uniz.Stat("second", true)
	if err != nil || meta.Atime.Unix() != 123 || meta.Info.ModTime().Unix() != 456 {
		t.Fatal(meta, err)
	}
}

func TestAdvancedFind(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "src/sub/a.go", "content")
	if err := os.Chmod("src/sub/a.go", 0640); err != nil {
		t.Fatal(err)
	}
	runCases(t, []commandCase{
		{"whole path regex", []string{"find", "src", "-regex", "src/[^/]+/a[.]go", "-printf", "%H %P %f %h %s %d %y %%\\n"}, "", "src sub/a.go a.go src/sub 7 2 f %\n", 0},
		{"regex partial", []string{"find", "src", "-regex", "a.go"}, "", "", 0},
		{"regex ignore case", []string{"find", "src", "-iregex", ".*A[.]GO", "-printf", "%p\\0"}, "", "src/sub/a.go\x00", 0},
		{"bad regex", []string{"find", "src", "-regex", "("}, "", "", 2},
		{"bad mode", []string{"find", "src", "-perm", "899"}, "", "", 2},
		{"bad format", []string{"find", "src", "-printf", "%"}, "", "", 2},
	})
	meta, err := uniz.Stat("src/sub/a.go", true)
	if err != nil {
		t.Fatal(err)
	}
	if meta.HasSys {
		uid, gid := strconv.Itoa(int(meta.UID)), strconv.Itoa(int(meta.GID))
		runCases(t, []commandCase{
			{"ownership", []string{"find", "src", "-type", "f", "-user", uid, "-group", gid, "-printf", "%U %G"}, "", uid + " " + gid, 0},
			{"permissions", []string{"find", "src", "-type", "f", "-perm", "0640", "-perm", "-600", "-perm", "/044", "-printf", "%m %M"}, "", "640 -rw-r-----", 0},
			{"symbolic permission", []string{"find", "src", "-type", "f", "-perm", "-g=r"}, "", "src/sub/a.go\n", 0},
		})
	}
	if err := os.Symlink("src", "link"); err != nil {
		t.Skip(err)
	}
	entries, err := uniz.FindEntries(t.Context(), []string{"link"}, []string{"-L", "-type", "f"})
	if err != nil || len(entries) != 1 || entries[0].Depth != 2 || entries[0].Path != "link/sub/a.go" || entries[0].Info.Size() != 7 {
		t.Fatal(entries, err)
	}
	if err := os.Symlink("..", "src/sub/up"); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, "", "find", "-L", "link", "-type", "f"); err == nil || !strings.Contains(err.Error(), "cycle") || out != "link/sub/a.go\n" {
		t.Fatal(out, err)
	}
}

func TestAdvancedXargs(t *testing.T) {
	runCases(t, []commandCase{
		{"line groups", []string{"xargs", "-L2"}, "a b\n\nc d\ne\n", "a b c d\ne\n", 0},
		{"continuation", []string{"xargs", "-L1"}, "a  \nb\nc", "a b\nc\n", 0},
		{"nul groups", []string{"xargs", "-0L2"}, "a b\x00c\x00d", "a b c\nd\n", 0},
		{"bytes", []string{"xargs", "-s9"}, "a b c d", "a b\nc d\n", 0},
		{"too long", []string{"xargs", "-s6"}, "abc", "", 1},
		{"size", []string{"xargs", "-s0"}, "", "", 2},
		{"jobs", []string{"xargs", "-P-1"}, "", "", 2},
		{"lines", []string{"xargs", "-L0"}, "", "", 2},
	})
	input := strings.Repeat("a b c ", 100)
	out, err := run(t, input, "xargs", "-P4", "-n1")
	got, want := strings.Fields(out), strings.Fields(input)
	slices.Sort(got)
	slices.Sort(want)
	if err != nil || !slices.Equal(got, want) {
		t.Fatal(err, len(got), len(want))
	}
}

func TestAdvancedTimeout(t *testing.T) {
	if _, err := run(t, "", "timeout", "-s", "NONE", "1", "invalid"); uniz.ExitCode(err) != 2 {
		t.Fatal(err)
	}
	needShell(t)
	runCases(t, []commandCase{
		{"preserve signal", []string{"timeout", "--preserve-status", "-sKILL", "0.1", "/bin/sleep", "5"}, "", "", 137},
		{"preserve exit", []string{"timeout", "-s", "USR1", "--preserve-status", "-k", "1", "0.3", "/bin/sh", "-c", "trap 'exit 7' USR1; while :; do :; done"}, "", "", 7},
	})
}

func TestTailSeek(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data")
	for _, s := range []string{"a\nb\nc\n", "a\n\nc", strings.Repeat("x", 32768) + "\n\n" + strings.Repeat("b", 65536) + "\n"} {
		write(t, path, "excluded\n"+s)
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, opts := range []uniz.SliceOptions{{Count: 1}, {Count: 2}, {Count: 5}, {Count: 4, Bytes: true}, {Count: 400000, Bytes: true}} {
			if _, err := f.Seek(9, io.SeekStart); err != nil {
				t.Fatal(err)
			}
			var expected, actual bytes.Buffer
			if err := uniz.Tail(t.Context(), &expected, strings.NewReader(s), opts); err != nil {
				t.Fatal(err)
			}
			if err := uniz.Tail(t.Context(), &actual, f, opts); err != nil || !bytes.Equal(actual.Bytes(), expected.Bytes()) {
				t.Fatal(opts, err, actual.Len(), expected.Len())
			}
		}
		f.Close()
	}
}

type tailEvents chan string

func (c tailEvents) Write(p []byte) (int, error) { c <- string(p); return len(p), nil }

func TestFollowTail(t *testing.T) {
	for _, flag := range []string{"-f", "-F"} {
		t.Run(flag, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "log")
			write(t, path, "one\nsecond\n")
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			out := make(tailEvents, 10)
			done := make(chan error, 1)
			go func() {
				done <- uniz.New(uniz.Config{Stdout: out}).Run(ctx, []string{"tail", flag, "-s", "0.005", "-n1", path})
			}()
			expect := func(want string) {
				t.Helper()
				select {
				case got := <-out:
					if got != want {
						t.Fatalf("got %q want %q", got, want)
					}
				case err := <-done:
					t.Fatalf("early exit %v", err)
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
			}
			expect("second\n")
			write(t, path, "x\n")
			expect("x\n")
			if err := os.Rename(path, path+".old"); err != nil {
				t.Fatal(err)
			}
			write(t, path, "new\n")
			if flag == "-F" {
				expect("new\n")
			} else {
				f, err := os.OpenFile(path+".old", os.O_APPEND|os.O_WRONLY, 0)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := f.WriteString("old\n"); err != nil {
					t.Fatal(err)
				}
				f.Close()
				expect("old\n")
			}
			cancel()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		})
	}
}

func TestAdvancedOptions(t *testing.T) {
	t.Chdir(t.TempDir())
	runCases(t, []commandCase{
		{"touch date", []string{"touch", "--date=@10", "f"}, "", "", 0},
		{"mkdir mode", []string{"mkdir", "--mode=700", "--parents", "d"}, "", "", 0},
		{"chmod reference", []string{"chmod", "--changes", "--reference=f", "f"}, "", "", 0},
		{"xargs line", []string{"xargs", "--max-chars=12", "--max-lines", "1", "--max-procs=1"}, "a b\nc d\n", "a b\nc d\n", 0},
		{"timeout signal", []string{"timeout", "--signal=invalid", "5", "test"}, "", "", 2},
	})
	var out bytes.Buffer
	r := uniz.New(uniz.Config{Stdin: strings.NewReader("a b c"), Stdout: &out})
	if err := r.Xargs(t.Context(), nil, uniz.XargsOptions{MaxArgs: 2}); err != nil || out.String() != "a b\nc\n" {
		t.Fatal(out.String(), err)
	}
	r = uniz.New(uniz.Config{AllowCommands: []string{"cat"}})
	if err := r.Timeout(t.Context(), time.Second, []string{"denied"}, uniz.TimeoutOptions{Signal: "KILL"}); !errors.Is(err, uniz.ErrCommandDenied) {
		t.Fatal(err)
	}
}

func TestAdvancedList(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "a", "")
	write(t, "b", "")
	write(t, "c", "")
	if err := os.Mkdir("d", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod("b", 0755); err != nil {
		t.Fatal(err)
	}
	runCases(t, []commandCase{
		{"vertical", []string{"ls", "-Cw4"}, "", "a  c\nb  d\n", 0},
		{"horizontal", []string{"ls", "-x", "--width=4"}, "", "a  b\nc  d\n", 0},
		{"files", []string{"ls", "-C", "-w", "5", "a", "b"}, "", "a  b\n", 0},
		{"one", []string{"ls", "-C1p"}, "", "a\nb\nc\nd/\n", 0},
		{"indicators", []string{"ls", "--classify"}, "", "a\nb*\nc\nd/\n", 0},
		{"color", []string{"ls", "--color=always", "-d", "d"}, "", "\x1b[01;34md\x1b[0m\n", 0},
		{"auto", []string{"ls", "--color=auto", "-d", "d"}, "", "d\n", 0},
		{"bad width", []string{"ls", "-w0"}, "", "", 2},
		{"bad color", []string{"ls", "--color=foo"}, "", "", 2},
	})
	out, err := run(t, "", "ls", "-in", "a")
	meta, statErr := uniz.Stat("a", false)
	if err != nil || statErr != nil {
		t.Fatal(err, statErr)
	}
	fields := strings.Fields(out)
	if len(fields) != 9 || fields[0] != uniz.FormatStat(meta, "%i") || fields[2] != uniz.FormatStat(meta, "%h") || fields[3] != uniz.FormatStat(meta, "%u") || fields[4] != uniz.FormatStat(meta, "%g") {
		t.Fatal(fields)
	}
}

func TestSliceNul(t *testing.T) {
	t.Chdir(t.TempDir())
	input := "a\nb\x00c\x00d\n"
	write(t, "data", input)
	runCases(t, []commandCase{
		{"head", []string{"head", "-zn1"}, input, "a\nb\x00", 0},
		{"omit", []string{"head", "-zn", "-1"}, input, "a\nb\x00c\x00", 0},
		{"suffix", []string{"tail", "--zero-terminated", "-2"}, input, "c\x00d\n", 0},
		{"seek", []string{"tail", "-z", "-n2", "data"}, "", "c\x00d\n", 0},
		{"prefix", []string{"tail", "-zn", "+2"}, input, "c\x00d\n", 0},
		{"bytes", []string{"tail", "-zc2"}, input, "d\n", 0},
	})
}
