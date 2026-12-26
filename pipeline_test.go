package uniz_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/pkar/uniz"
)

func TestNativePipeline(t *testing.T) {
	var b bytes.Buffer
	files := fstest.MapFS{"b.txt": {Data: []byte("two\none\n")}, "a.txt": {Data: []byte("one\nzero\n")}, "nested/data": {Data: []byte("z")}}
	r := uniz.New(uniz.Config{FS: files, Stdout: &b, Timeout: 2 * time.Second})
	stages, err := r.PipelineResults(t.Context(), []string{"cat", "a.txt", "b.txt"}, []string{"sort", "--reverse"}, []string{"uniq", "--count"})
	if err != nil || len(stages) != 3 || b.String() != "      1 zero\n      1 two\n      2 one\n" {
		t.Fatal(stages, err, b.String())
	}
	for _, stage := range stages {
		if stage.Err != nil || stage.Code != 0 {
			t.Fatal(stage)
		}
	}
	b.Reset()
	if err := r.Pipeline(t.Context(), []string{"find", ".", "-type", "f", "-print0"}, []string{"grep", "-z", "txt"}, []string{"sort", "-z"}); err != nil || b.String() != "./a.txt\x00./b.txt\x00" {
		t.Fatal(err, b.String())
	}
	b.Reset()
	if err := r.Pipeline(t.Context(), []string{"yes", "ok"}, []string{"head", "--lines=2"}); err != nil || b.String() != "ok\nok\n" {
		t.Fatal(err, b.String())
	}
	for _, fail := range []bool{false, true} {
		result, err := uniz.New(uniz.Config{Pipefail: fail}).PipelineResults(t.Context(), []string{"false"}, []string{"cat"})
		if len(result) != 2 || result[0].Code != 1 || result[1].Code != 0 || (err != nil) != fail {
			t.Fatal(result, err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	if err := r.Pipeline(ctx, []string{"sleep", "10"}, []string{"cat"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}
func TestRunEnvironment(t *testing.T) {
	var b bytes.Buffer
	dir := t.TempDir()
	write(t, filepath.Join(dir, "f"), "x")
	env := []string{"KEY=private", "PATH=" + dir}
	allowed := []string{"printenv", "pwd", "cat", "env", "watch", "cp", "find", "ls", "which", "stat"}
	r := uniz.New(uniz.Config{Dir: dir, Env: env, AllowCommands: allowed, Stdout: &b})
	env[0] = "KEY=other"
	allowed[0] = "false"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"printenv", "KEY"}, "private\n"},
		{[]string{"pwd"}, dir + "\n"},
		{[]string{"cat", "f"}, "x"},
		{[]string{"stat", "-c", "%n %s", "f"}, "f 1\n"},
		{[]string{"ls"}, "f\n"},
		{[]string{"cp", "f", "copy"}, ""},
		{[]string{"find", ".", "-name", "copy"}, "./copy\n"},
	} {
		b.Reset()
		if err := r.Run(t.Context(), tc.args); err != nil || b.String() != tc.want {
			t.Errorf("%q: %q %v", tc.args, b.String(), err)
		}
	}
	if read(t, filepath.Join(dir, "copy")) != "x" {
		t.Fatal("missing copy")
	}
	for _, args := range [][]string{{"false"}, {"env", "missing"}, {"watch", "-c1", "false"}} {
		if err := r.Run(t.Context(), args); !errors.Is(err, uniz.ErrCommandDenied) {
			t.Errorf("%q: %v", args, err)
		}
	}
	if err := r.Pipeline(t.Context(), []string{"cp", "f", "unexpected"}, []string{"false"}); !errors.Is(err, uniz.ErrCommandDenied) || exists(filepath.Join(dir, "unexpected")) {
		t.Fatal(err)
	}
}
func TestRootAndLimits(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "inside", "in"), "one\n")
	write(t, filepath.Join(dir, "outside"), "two")
	if err := os.Symlink("../outside", filepath.Join(dir, "inside", "link")); err != nil {
		t.Skip(err)
	}
	root, err := os.OpenRoot(filepath.Join(dir, "inside"))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var b bytes.Buffer
	r := uniz.New(uniz.Config{Root: root, Stdout: &b})
	for _, a := range [][]string{{"cat", "../outside"}, {"cat", "link"}, {"rm", "in"}, {"sort", "-o", "in"}, {"uniq", "in", "out"}, {"tee", "outside"}, {"cat", filepath.Join(dir, "outside")}, {"env", "does-not-exist"}, {"watch", "-c1", "rm", "in"}, {"tail", "-f", "in"}} {
		if err := r.Run(t.Context(), a); err == nil || b.Len() != 0 {
			t.Fatalf("%q: %v %q", a, err, b.String())
		}
	}
	if err := r.Run(t.Context(), []string{"cat", "in"}); err != nil || b.String() != "one\n" {
		t.Fatal(err, b.String())
	}
	b.Reset()
	if err := uniz.New(uniz.Config{MaxOutputBytes: 5, Stdout: &b}).Run(t.Context(), []string{"yes"}); !errors.Is(err, uniz.ErrOutputLimit) || b.String() != "y\ny\ny" {
		t.Fatal(err, b.String())
	}
	if err := uniz.New(uniz.Config{Timeout: time.Millisecond}).Run(t.Context(), []string{"sleep", "2"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestGrepMatches(t *testing.T) {
	m, err := uniz.CompilePattern([]string{"cat"}, uniz.PatternOptions{})
	if err != nil {
		t.Fatal(err)
	}
	n, err := uniz.GrepMatches(t.Context(), strings.NewReader("dog\ncatcat\ncat"), m, uniz.GrepOptions{}, func(v uniz.Match) error {
		if v.Number != 2 || v.Text != "catcat" || len(v.Ranges) != 2 || !slices.Equal(v.Ranges[1], []int{3, 6}) {
			t.Fatal(v)
		}
		return io.ErrClosedPipe
	})
	if n != 1 || !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(n, err)
	}
}

func TestSharedStageArguments(t *testing.T) {
	var out bytes.Buffer
	r := uniz.New(uniz.Config{Stdin: strings.NewReader("hello"), Stdout: &out, Version: "custom"})
	args := []string{"fold", "-3"}
	if err := r.Pipeline(t.Context(), args, args); err != nil || args[1] != "-3" || out.String() != "hel\nlo" {
		t.Fatal(err, args, out.String())
	}
	out.Reset()
	if err := r.Run(t.Context(), []string{"watch", "-c1", "--version"}); err != nil || out.String() != "uniz custom\n" {
		t.Fatal(err, out.String())
	}
	if err := r.Run(t.Context(), []string{"watch", "-c1", "env", "missing"}); !errors.Is(err, uniz.ErrCommandDenied) {
		t.Fatal(err)
	}
}

func TestCombinedOutputLimit(t *testing.T) {
	var b bytes.Buffer
	r := uniz.New(uniz.Config{Stdin: strings.NewReader("ab\n"), Stdout: &b, Stderr: &b, MaxOutputBytes: 10})
	err := r.Pipeline(t.Context(), []string{"cat"}, []string{"xargs", "-t"})
	if !errors.Is(err, uniz.ErrOutputLimit) || b.String() != "echo ab\nab" {
		t.Fatal(err, b.String())
	}
	b.Reset()
	r = uniz.New(uniz.Config{Stdout: &b, MaxOutputBytes: 2, Timeout: 2 * time.Second})
	if err := r.Pipeline(t.Context(), []string{"sleep", "30"}, []string{"echo", "ab"}); !errors.Is(err, uniz.ErrOutputLimit) || b.String() != "ab" {
		t.Fatal(err, b.String())
	}
}

func TestMapDirectory(t *testing.T) {
	var b bytes.Buffer
	r := uniz.New(uniz.Config{FS: fstest.MapFS{"d/file": {Data: []byte("ok\n")}}, Stdout: &b})
	if err := r.Run(t.Context(), []string{"ls", "--all", "d"}); err != nil || b.String() != ".\n..\nfile\n" {
		t.Fatal(err, b.String())
	}
	b.Reset()
	if err := r.Run(t.Context(), []string{"wc", "--lines", "--chars", "d/file"}); err != nil || b.String() != "1 3 d/file\n" {
		t.Fatal(err, b.String())
	}
}

func TestPipelineIdleProducer(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "log"), "hello\n")
	for _, producer := range [][]string{{"tail", "-f", "log"}, {"watch", "-n30", "echo", "hello"}} {
		var b bytes.Buffer
		r := uniz.New(uniz.Config{Dir: dir, Stdout: &b, Timeout: 2 * time.Second})
		if err := r.Pipeline(t.Context(), producer, []string{"cat"}, []string{"head", "-1"}); err != nil || b.String() != "hello\n" {
			t.Fatalf("%q: %v %q", producer, err, b.String())
		}
	}
}

func TestRunTempDir(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	r := uniz.New(uniz.Config{Env: []string{"TMPDIR=" + dir}, Stdout: &out})
	if err := r.Run(t.Context(), []string{"mktemp"}); err != nil {
		t.Fatal(err)
	}
	if path := strings.TrimSpace(out.String()); filepath.Dir(path) != dir || !exists(path) {
		t.Fatal(path)
	}
	out.Reset()
	r = uniz.New(uniz.Config{
		Dir: dir, Env: []string{"TMPDIR=missing"},
		Stdin: strings.NewReader("b\na\n"), Stdout: &out,
	})
	if err := r.Run(t.Context(), []string{"sort", "-S1"}); !errors.Is(err, os.ErrNotExist) || out.Len() != 0 {
		t.Fatal(err, out.String())
	}
}
