package uniz_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/pkar/uniz"
)

func TestCatOptions(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "a", "first")
	write(t, "b", "\n\nsecond\r")
	write(t, "-n", "\nlast")
	runCases(t, []commandCase{
		{"empty", []string{"cat", "-nA"}, "", "", 0},
		{"all lines", []string{"cat", "-n"}, "\na\nb", "     1\t\n     2\ta\n     3\tb", 0},
		{"nonempty", []string{"cat", "-bn"}, "\n \n\nb\n", "\n     1\t \n\n     2\tb\n", 0},
		{"squeeze first", []string{"cat", "-sn"}, "\n\na\n\n\n\nb", "     1\t\n     2\ta\n     3\t\n     4\tb", 0},
		{"show bytes", []string{"cat", "-v"}, "\x00\t\n\x1f ~\x7f\x80\x89\x9f\xa0\xfe\xff", "^@\t\n^_ ~^?M-^@M-^IM-^_M- M-~M-^?", 0},
		{"show tabs", []string{"cat", "-T"}, "é\t\x00\n", "é^I\x00\n", 0},
		{"show ends", []string{"cat", "-E"}, "x\r\ny\rz\n\r", "x^M$\ny\rz$\n\r", 0},
		{"show all", []string{"cat", "-nA"}, "\t\x00\r\n\n", "     1\t^I^@^M$\n     2\t$\n", 0},
		{"show e", []string{"cat", "-e"}, "\t\x00\n", "\t^@$\n", 0},
		{"show t", []string{"cat", "-t"}, "\t\x00\n", "^I^@\n", 0},
		{"across inputs", []string{"cat", "a", "-", "-nsE", "b", "--", "-n"}, " line\n\n", "     1\tfirst line$\n     2\t$\n     3\tsecond^M$\n     4\tlast", 0},
		{"missing", []string{"cat", "-nb", "a", "missing", "-", "b"}, " line", "     1\tfirst line\n\n     2\tsecond\r", 1},
		{"invalid after operand", []string{"cat", "a", "-nZ"}, "", "", 2},
	})
}

func TestCatWithOptions(t *testing.T) {
	opts := uniz.CatOptions{NumberNonblank: true, ShowEnds: true, SqueezeBlank: true}
	var out bytes.Buffer
	long := strings.Repeat("界", 50000)
	src := io.MultiReader(strings.NewReader(long), iotest.OneByteReader(strings.NewReader("!\r\n\n\nlast\r")))
	n, err := uniz.CatWithOptions(t.Context(), &out, src, opts)
	want := "     1\t" + long + "!^M$\n$\n     2\tlast\r"
	if err != nil || n != int64(len(want)) || out.String() != want {
		t.Fatalf("wrote %d bytes, want %d, err=%v", n, len(want), err)
	}
}

func TestCatRefusesSameFile(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "output", "")
	if err := os.Link("output", "alias"); err != nil {
		t.Skip(err)
	}
	in, err := os.Open("alias")
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.OpenFile("output", os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if n, err := uniz.Cat(t.Context(), out, in); n != 0 || !errors.Is(err, uniz.ErrSameFile) {
		t.Fatalf("Cat wrote %d bytes, err=%v", n, err)
	}
	if n, err := uniz.CatWithOptions(t.Context(), out, in, uniz.CatOptions{Number: true}); n != 0 || !errors.Is(err, uniz.ErrSameFile) {
		t.Fatalf("CatWithOptions wrote %d bytes, err=%v", n, err)
	}
	r := uniz.New(uniz.Config{Stdin: strings.NewReader("later"), Stdout: out})
	err = r.Run(t.Context(), []string{"cat", "-n", "alias", "-"})
	if !errors.Is(err, uniz.ErrSameFile) || read(t, "output") != "     1\tlater" {
		t.Fatalf("got %q, err=%v", read(t, "output"), err)
	}
}

func TestCatOptionFailures(t *testing.T) {
	opts := uniz.CatOptions{ShowEnds: true}
	var out bytes.Buffer
	src := io.MultiReader(strings.NewReader("hi\n\r"), failingReader{})
	n, err := uniz.CatWithOptions(t.Context(), &out, src, opts)
	if n != 5 || out.String() != "hi$\n\r" || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("wrote %d %q, err=%v", n, out.String(), err)
	}
	n, err = uniz.CatWithOptions(t.Context(), shortWriter{}, strings.NewReader("hi\n"), opts)
	if n != 3 || !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("wrote %d bytes, err=%v", n, err)
	}
	n, err = uniz.CatWithOptions(t.Context(), failWriter{}, strings.NewReader("\r"), opts)
	if n != 0 || !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("flush wrote %d bytes, err=%v", n, err)
	}
	r := uniz.New(uniz.Config{Stdin: strings.NewReader("a"), Stdout: failWriter{}})
	err = r.Run(t.Context(), []string{"cat", "-n", "-", "does-not-exist"})
	if !errors.Is(err, io.ErrClosedPipe) || errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	w := &cancelWriter{cancel: cancel}
	_, err = uniz.CatWithOptions(ctx, w, strings.NewReader(strings.Repeat("x", 100000)), opts)
	if !errors.Is(err, context.Canceled) || w.writes != 1 {
		t.Fatalf("writes=%d err=%v", w.writes, err)
	}
}
