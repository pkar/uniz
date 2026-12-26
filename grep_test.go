package uniz_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/pkar/uniz"
)

func TestGrepContext(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "one", "before\nhit\nafter")
	write(t, "two", "miss\n")
	write(t, "three", "hit\n")
	const input = "a\nb\nhit\nc\nd\ne\nhit\nf"
	runCases(t, []commandCase{
		{"before ring", []string{"grep", "-nB2", "hit"}, input, "1-a\n2-b\n3:hit\n--\n5-d\n6-e\n7:hit\n", 0},
		{"after", []string{"grep", "hit", "-A", "2"}, input, "hit\nc\nd\n--\nhit\nf\n", 0},
		{"both", []string{"grep", "-nC1", "hit"}, input, "2-b\n3:hit\n4-c\n--\n6-e\n7:hit\n8-f\n", 0},
		{"override both", []string{"grep", "-B0", "-C2", "-A1", "hit"}, input, "hit\nc\n--\nhit\nf\n", 0},
		{"adjacent groups", []string{"grep", "-A1", "-B2", "hit"}, input, input + "\n", 0},
		{"overlapping groups", []string{"grep", "-C2", "hit"}, input, input + "\n", 0},
		{"consecutive hits", []string{"grep", "-nC1", "x"}, "x\nx\ny\nx", "1:x\n2:x\n3-y\n4:x\n", 0},
		{"explicit zero", []string{"grep", "-C0", "hit"}, input, "hit\n--\nhit\n", 0},
		{"invert", []string{"grep", "-vnC1", "x"}, "x\ny\nx\nx\nx\nz", "1-x\n2:y\n3-x\n--\n5-x\n6:z\n", 0},
		{"max count", []string{"grep", "-m1", "-nC1", "hit"}, input, "2-b\n3:hit\n4-c\n", 0},
		{"multiple files", []string{"grep", "-nC1", "hit", "one", "two", "three"}, "", "one-1-before\none:2:hit\none-3-after\n--\nthree:1:hit\n", 0},
		{"stdin pattern file", []string{"grep", "-f", "-", "-B1", "one"}, "hit\n", "before\nhit\n", 0},
		{"multiline pattern", []string{"grep", "-A1", "-e", "x\ny"}, "x\na\nb\ny", "x\na\n--\ny\n", 0},
		{"count", []string{"grep", "-cC1", "hit"}, input, "2\n", 0},
		{"quiet", []string{"grep", "-qC1", "hit"}, input, "", 0},
		{"list", []string{"grep", "-lC1", "hit", "one", "two", "three"}, "", "one\nthree\n", 0},
		{"only matching", []string{"grep", "-onC1", "it"}, input, "3:it\n7:it\n", 0},
		{"binary", []string{"grep", "-C1", "hit"}, "a\nhit\nx\x00", "Binary file (standard input) matches\n", 0},
		{"no hits", []string{"grep", "-C2", "z"}, input, "", 1},
		{"large context", []string{"grep", "-B2147483647", "hit"}, input, "a\nb\nhit\nc\nd\ne\nhit\n", 0},
		{"negative length", []string{"grep", "-A-1", "hit"}, input, "", 2},
		{"bad length", []string{"grep", "-Cbad", "-C2", "hit"}, input, "", 2},
		{"missing length", []string{"grep", "hit", "-B"}, input, "", 2},
	})
}

func TestGrepGlobs(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "src/main.go", "hit one\n")
	write(t, "src/main_test.go", "hit two\n")
	write(t, "src/notes.txt", "hit three\n")
	write(t, "src/sub/lib.go", "hit four\n")
	write(t, "src/sub/vendor/dep.go", "hit five\n")
	runCases(t, []commandCase{
		{"include", []string{"grep", "-r", "--include=*.txt", "hit", "src"}, "", "src/notes.txt:hit three\n", 0},
		{"exclude", []string{"grep", "-rh", "--exclude", "*.go", "hit", "src"}, "", "hit three\n", 0},
		{"last rule wins", []string{"grep", "-rh", "--exclude-dir=vend*", "--include=*.go", "--exclude=main*", "--include=main.go", "hit", "src"}, "", "hit one\nhit four\n", 0},
		{"initial exclude", []string{"grep", "-rh", "--exclude=*.go", "--include=lib.go", "hit", "src"}, "", "hit three\nhit four\n", 0},
		{"multiple directories", []string{"grep", "-rh", "--exclude-dir", "sub", "--exclude-dir", "other", "hit", "src"}, "", "hit one\nhit two\nhit three\n", 0},
		{"file operands", []string{"grep", "hit", "src/main.go", "src/notes.txt", "--include", "*.go"}, "", "src/main.go:hit one\n", 0},
		{"no files selected", []string{"grep", "-r", "hit", "src", "--include=*.md"}, "", "", 1},
		{"literal", []string{"grep", "--", "--include=test"}, "--include=test\n", "--include=test\n", 0},
		{"value", []string{"grep", "-Fe", "--exclude=test"}, "--exclude=test\n", "--exclude=test\n", 0},
		{"missing glob", []string{"grep", "hit", "--exclude"}, "", "", 2},
		{"invalid glob", []string{"grep", "--include=[", "-r", "hit", "src"}, "", "", 2},
	})
}

func TestGrepContextStreams(t *testing.T) {
	ctx := context.Background()
	m, err := uniz.CompilePattern([]string{"hit"}, uniz.PatternOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	opts := uniz.GrepOptions{BeforeContext: 1, AfterContext: 1, LineNumbers: true}
	long := strings.Repeat("a", 100000)
	n, err := uniz.Grep(ctx, &out, strings.NewReader(long+"\nhit\nend"), m, opts)
	if err != nil || n != 1 || out.String() != "1-"+long+"\n2:hit\n3-end\n" {
		t.Fatalf("selected=%d bytes=%d err=%v", n, out.Len(), err)
	}
	if _, err := uniz.Grep(ctx, failWriter{}, strings.NewReader(long+"\nhit\n"), m, opts); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("write error = %v", err)
	}
	runner := uniz.New(uniz.Config{Stdin: strings.NewReader("hit\nend"), Stdout: failWriter{}})
	if err := runner.Run(ctx, []string{"grep", "-A1", "hit"}); uniz.ExitCode(err) != 2 || !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("command write error = %v, status %d", err, uniz.ExitCode(err))
	}
	opts.Binary = true
	out.Reset()
	n, err = uniz.Grep(ctx, &out, iotest.TimeoutReader(strings.NewReader("hit\na\n")), m, opts)
	if n != 1 || out.String() != "1:hit\n2-a\n" || !errors.Is(err, iotest.ErrTimeout) {
		t.Fatalf("selected=%d out=%q err=%v", n, out.String(), err)
	}
	opts.BeforeContext = -1
	if _, err := uniz.Grep(ctx, io.Discard, strings.NewReader("hit"), m, opts); err == nil {
		t.Fatal("accepted negative before context")
	}
}
