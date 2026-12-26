package uniz_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/pkar/uniz"
)

func TestChecksumOptions(t *testing.T) {
	t.Chdir(t.TempDir())
	const md5 = "b1946ac92492d2347c6235b4d2611184"
	write(t, "normal", "hello\n")
	write(t, "other", "other")
	write(t, "stdin.md5", md5+"  -\n")
	const good = "MD5 (normal) = " + md5 + "\n"
	const bad = md5 + "  other\n"
	runCases(t, []commandCase{
		{"tag", []string{"md5sum", "--tag", "normal"}, "", good, 0},
		{"verify stdin", []string{"md5sum", "-c", "stdin.md5"}, "hello\n", "-: OK\n", 0},
		{"verify tag", []string{"md5sum", "--check"}, good, "normal: OK\n", 0},
		{"quiet", []string{"md5sum", "-c", "--quiet"}, good + bad, "other: FAILED\n", 1},
		{"silent ok", []string{"md5sum", "-c", "--status"}, good, "", 0},
		{"silent missing", []string{"md5sum", "-c", "--status", "missing"}, "", "", 1},
		{"zero", []string{"md5sum", "--zero", "normal"}, "", md5 + "  normal\x00", 0},
		{"bad tag", []string{"md5sum", "-c", "--tag"}, "", "", 2},
		{"bad quiet", []string{"md5sum", "--quiet"}, "", "", 2},
		{"bad escape", []string{"md5sum", "-c"}, "\\" + md5 + "  bad\\q\n", "", 1},
	})
	var exit *uniz.ExitError
	if out, err := run(t, bad, "md5sum", "--status", "-c"); out != "" || !errors.As(err, &exit) || exit.Err != nil || exit.Code != 1 {
		t.Fatal(out, err)
	}
	name := "new\nline\\file\r"
	write(t, name, "hello\n")
	const encoded = "new\\nline\\\\file\\r"
	if got, err := run(t, "", "md5sum", name); err != nil || got != "\\"+md5+"  "+encoded+"\n" {
		t.Fatalf("%q %v", got, err)
	}
	for _, args := range [][]string{{"md5sum", name}, {"md5sum", "--tag", name}} {
		line, err := run(t, "", args...)
		if err != nil {
			t.Fatal(err)
		}
		if out, err := run(t, line, "md5sum", "-c"); err != nil || out != "\\"+encoded+": OK\n" {
			t.Fatalf("%q %v", out, err)
		}
	}
}

func FuzzChecksumFilename(f *testing.F) {
	for _, s := range []string{"file", "(a) = b", "\n\r\\", "*", "🦊", "\xff"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, name string) {
		if name == "" || strings.ContainsRune(name, 0) {
			t.Skip()
		}
		const sum = "b1946ac92492d2347c6235b4d2611184"
		for _, tagged := range []bool{false, true} {
			line := uniz.FormatChecksumLine(uniz.MD5, sum, name, tagged)
			got, file, ok := uniz.ParseChecksumLine(line)
			if !ok || file != name || got != sum || strings.ContainsAny(line, "\n\r") {
				t.Fatalf("line %q decoded as %q %q %v", line, got, file, ok)
			}
		}
	})
}
