package uniz_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pkar/uniz"
)

func TestInspectComparisons(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "a", "a\nb\nc\nd\ne\n")
	write(t, "b", "a\nB\nc\nd\ne\nf")
	write(t, "same", "a\nB\nc\nd\ne\n")
	runCases(t, []commandCase{
		{"normal", []string{"diff", "a", "b"}, "", "2c2\n< b\n---\n> B\n5a6\n> f\n\\ No newline at end of file\n", 1},
		{"unified", []string{"diff", "-U1", "-L", "old", "-L", "new", "a", "b"}, "", "--- old\n+++ new\n@@ -1,3 +1,3 @@\n a\n-b\n+B\n c\n@@ -5 +5,2 @@\n e\n+f\n\\ No newline at end of file\n", 1},
		{"empty", []string{"diff", "-U0", "-", "a"}, "", "--- -\n+++ a\n@@ -0,0 +1,5 @@\n+a\n+b\n+c\n+d\n+e\n", 1},
		{"case", []string{"diff", "-i", "a", "same"}, "", "", 0},
		{"binary", []string{"diff", "-", "a"}, "\x00", "Binary files - and a differ\n", 1},
		{"brief", []string{"diff", "-q", "a", "b"}, "", "Files a and b differ\n", 1},
		{"missing", []string{"diff", "a", "none"}, "", "", 2},
		{"same", []string{"cmp", "a", "a"}, "", "", 0},
		{"byte", []string{"cmp", "a", "same"}, "", "a same differ: byte 3, line 2\n", 1},
		{"list", []string{"cmp", "-l", "a", "same"}, "", "     3 142 102\n", 1},
		{"limit", []string{"cmp", "-n2", "a", "same"}, "", "", 0},
		{"skip", []string{"cmp", "-i4", "a", "same"}, "", "", 0},
		{"silent", []string{"cmp", "-s", "a"}, "", "", 1},
		{"missing", []string{"cmp", "a", "missing"}, "", "", 2},
	})
}

func TestInspectText(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "script", "2s/a/z/g\n")
	write(t, "prefix", "ab\n")
	runCases(t, []commandCase{
		{"substitute", []string{"sed", "s/a/X/g"}, "abcab\nab", "XbcXb\nXb", 0},
		{"basic", []string{"sed", `s/\(ab\)c/\1-&-$/`}, "abc", "ab-abc-$", 0},
		{"extended", []string{"sed", "-nE", `s|([0-9]+)/|\1:|gp`}, "1/23/\ntest\n", "1:23:\n", 0},
		{"range", []string{"sed", "-n", "2,$p"}, "a\nb\nc", "b\nc", 0},
		{"regex", []string{"sed", "/begin/,/end/d"}, "keep\nbegin\nx\nend\nlast\n", "keep\nlast\n", 0},
		{"script file", []string{"sed", "-f", "script", "prefix", "-"}, "aaaa\n", "ab\nzzzz\n", 0},
		{"nth", []string{"sed", "s/a/b/2;2q"}, "aaa\naaa\nccc\n", "aba\naba\n", 0},
		{"invert", []string{"sed", "/ok/!d"}, "ok\nfail\n", "ok\n", 0},
		{"insert", []string{"sed", "1i before\n2a after"}, "x\ny\n", "before\nx\ny\nafter\n", 0},
		{"change", []string{"sed", "1,2c new"}, "x\ny\nz\n", "new\nz\n", 0},
		{"bad script", []string{"sed", "s/abc"}, "abc", "", 1},
		{"table", []string{"column", "-ts,"}, "A,B\nlong,C\n", "A     B\nlong  C\n", 0},
		{"list", []string{"column", "-c6"}, "a\nb\nc\nd\n", "a  c\nb  d\n", 0},
		{"look", []string{"look", "-df", "ab"}, "a-Bc\nxx\nabc", "a-Bc\nabc", 0},
		{"no match", []string{"look", "-f", "HI"}, "abc\n", "", 1},
		{"strings", []string{"strings", "-n3", "-td"}, "abc\x00xx\x01hello", "      0 abc\n      7 hello\n", 0},
		{"ascii", []string{"file", "-b", "-"}, "a\n", "ASCII text\n", 0},
		{"mime", []string{"file", "-b", "--mime-type", "-"}, "{\"x\":1}", "application/json\n", 0},
		{"png", []string{"file", "-bi", "-"}, "\x89PNG\r\n\x1a\n", "image/png; charset=binary\n", 0},
	})
}

func TestInspectDumps(t *testing.T) {
	runCases(t, []commandCase{
		{"canonical", []string{"hexdump", "-C"}, "abcdefghijklmnop", "00000000  61 62 63 64 65 66 67 68  69 6a 6b 6c 6d 6e 6f 70  |abcdefghijklmnop|\n00000010\n", 0},
		{"repeat", []string{"hexdump", "-b"}, strings.Repeat("\x00", 48), "0000000" + strings.Repeat(" 000", 16) + "\n*\n0000030\n", 0},
		{"skip", []string{"hexdump", "-bs1", "-n1"}, "abc", "0000001 142\n0000002\n", 0},
		{"xxd", []string{"xxd", "-g1", "-c4"}, "abc", "00000000: 61 62 63     abc\n", 0},
		{"hex", []string{"xxd", "-up", "-c2"}, "a\xfb\x00", "61FB\n00\n", 0},
		{"plain reverse", []string{"xxd", "-rp"}, "00b b\naa ", "\x00\xbb\xaa", 0},
		{"invalid", []string{"xxd", "-rp"}, "0g", "", 1},
		{"bad width", []string{"xxd", "-c0"}, "", "", 2},
	})
	for _, args := range [][]string{{"xxd"}, {"xxd", "-g0", "-c3"}, {"xxd", "-u", "-c7", "-g1"}} {
		input := strings.Repeat("ab cd! \x00\xff\r\n", 7)
		dump, err := run(t, input, args...)
		if err != nil {
			t.Fatal(err)
		}
		original, err := run(t, dump, "xxd", "-r")
		if err != nil || original != input {
			t.Fatalf("%q: %v", dump, err)
		}
	}
}

func TestInspectTree(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "demo/dir/a", "x")
	write(t, "demo/.hidden", "x")
	write(t, "demo/data", "x")
	if err := os.Symlink("..", "demo/dir/up"); err != nil {
		t.Skip(err)
	}
	runCases(t, []commandCase{
		{"nested", []string{"tree", "demo"}, "", "demo\n├── data\n└── dir\n    ├── a\n    └── up -> ..\n\n1 directory, 3 files\n", 0},
		{"depth", []string{"tree", "-aL1", "--noreport", "--dirsfirst", "-I", "data", "demo"}, "", "demo\n├── dir\n└── .hidden\n", 0},
		{"link", []string{"file", "-b", "demo/dir/up"}, "", "symbolic link to ..\n", 0},
		{"follow", []string{"file", "-Lb", "demo/dir/up"}, "", "directory\n", 0},
	})
}

func TestInspectFS(t *testing.T) {
	files := fstest.MapFS{"x/a": {Data: []byte("abc\n")}, "x/b": {Data: []byte("abc\n")}}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"sed", "s/a/A/", "x/a"}, "Abc\n"},
		{[]string{"cmp", "x/a", "x/b"}, ""},
		{[]string{"file", "-b", "x/b"}, "ASCII text\n"},
		{[]string{"tree", "--noreport", "x"}, "x\n├── a\n└── b\n"},
	} {
		var out bytes.Buffer
		r := uniz.New(uniz.Config{Stdout: &out, FS: files})
		if err := r.Run(t.Context(), tc.args); err != nil || out.String() != tc.want {
			t.Errorf("%v: %q %v", tc.args, out.String(), err)
		}
	}
}

func TestInspectStreams(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := uniz.Diff(ctx, io.Discard, strings.NewReader("x"), strings.NewReader("y"), uniz.DiffOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := uniz.Cmp(ctx, io.Discard, strings.NewReader("x"), strings.NewReader("y"), uniz.CmpOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := uniz.Sed(t.Context(), failWriter{}, strings.NewReader("a"), "p", uniz.SedOptions{}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
	if err := uniz.Xxd(t.Context(), failWriter{}, strings.NewReader("a"), uniz.XxdOptions{}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
	if _, err := uniz.Identify(t.Context(), failingReader{}); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
}

func TestInspectScopedRoot(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "private", "secret\n")
	write(t, "root/local", "safe\n")
	if err := os.Symlink("../private", "root/escape"); err != nil {
		t.Skip(err)
	}
	root, err := os.OpenRoot("root")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var out bytes.Buffer
	r := uniz.New(uniz.Config{Root: root, Stdout: &out})
	for _, args := range [][]string{
		{"cmp", "local", "escape"}, {"diff", "escape", "local"},
		{"strings", "escape"}, {"file", "-L", "escape"}, {"tree", ".."},
		{"column", "escape"}, {"look", "s", "escape"},
		{"sed", "-f", "escape", "local"}, {"sed", "p", "escape"},
		{"xxd", "escape"}, {"hexdump", "escape"},
	} {
		out.Reset()
		if err := r.Run(t.Context(), args); err == nil || out.Len() != 0 {
			t.Errorf("%v: err=%v output=%q", args, err, out.String())
		}
	}
}

func FuzzXxdRoundTrip(f *testing.F) {
	f.Add([]byte("abc \t\x00\x01\xff\n"), byte(5), byte(3), false)
	f.Add([]byte{0xff}, byte(1), byte(1), true)
	f.Fuzz(func(t *testing.T, input []byte, width, group byte, plain bool) {
		if len(input) > 65536 {
			t.Skip()
		}
		var encoded, decoded bytes.Buffer
		opts := uniz.XxdOptions{Columns: int(width) + 1, Group: int(group) + 1, Plain: plain}
		if err := uniz.Xxd(t.Context(), &encoded, bytes.NewReader(input), opts); err != nil {
			t.Fatal(err)
		}
		opts.Reverse = true
		if err := uniz.Xxd(t.Context(), &decoded, &encoded, opts); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(input, decoded.Bytes()) {
			t.Fatalf("decoded %d bytes, expected %d", decoded.Len(), len(input))
		}
	})
}

func FuzzSedScript(f *testing.F) {
	for _, script := range []string{"s/a/b/g", "/x/,/y/d", "2,$!p", "s/unterminated", "1i intro"} {
		f.Add(script)
	}
	f.Fuzz(func(t *testing.T, script string) {
		if len(script) > 120 || strings.Count(script, "s") > 3 {
			t.Skip()
		}
		_ = uniz.Sed(t.Context(), io.Discard, strings.NewReader("x\nabc\ny\n"), script, uniz.SedOptions{})
	})
}
