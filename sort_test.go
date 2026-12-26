package uniz_test

import (
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/pkar/uniz"
)

func TestSortKeys(t *testing.T) {
	runCases(t, []commandCase{
		{"multiple keys", []string{"sort", "-t,", "-k2,2nr", "-k1,1f"}, "Z,2\nA,10\nb,2\n", "A,10\nb,2\nZ,2\n", 0},
		{"stable", []string{"sort", "-sk2,2"}, "z x\na x\nc a", "c a\nz x\na x\n", 0},
		{"blanks", []string{"sort", "-buk2,2"}, "z  x\na\tx\nc a", "c a\nz  x\n", 0},
		{"start blanks only", []string{"sort", "-sk1b,1.1"}, " z\n a\n", " z\n a\n", 0},
		{"unicode offsets", []string{"sort", "-té", "-k2.2,2.2"}, "aé猫z\nzéαa", "zéαa\naé猫z\n", 0},
		{"missing and empty", []string{"sort", "-u", "-t:", "-k2,2"}, "z::a\na\nc:b\nb:a:", "z::a\nb:a:\nc:b\n", 0},
		{"key extends to end", []string{"sort", "-k2"}, "a x z\nb x a", "b x a\na x z\n", 0},
		{"exact decimals", []string{"sort", "-nu"}, "9007199254740993\n9007199254740992\n-0\nabc\n.00100\n0.001\n-1.01\n-1.1\n", "-1.1\n-1.01\n-0\n.00100\n9007199254740992\n9007199254740993\n", 0},
		{"human", []string{"sort", "-h"}, "2M\n500\n1G\n10k\n1.1K\n-9K\n-1M", "-1M\n-9K\n500\n1.1K\n10k\n2M\n1G\n", 0},
		{"check sorted", []string{"sort", "-cn"}, "1\n2\n10", "", 0},
		{"check duplicate", []string{"sort", "-cu", "-k2,2n"}, "z 1\na 01", "", 1},
		{"check mode conflict", []string{"sort", "-c", "-o", "out"}, "", "", 2},
		{"invalid separator", []string{"sort", "-tab"}, "", "", 2},
		{"invalid key", []string{"sort", "-k1,2nh"}, "", "", 2},
	})
	for _, s := range []string{"0", "-1", "1.0", "1.2,", "1.2.3", "1,2.-0", "1,2z", "1,1,1", "1."} {
		if _, err := uniz.ParseSortKey(s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
	key, err := uniz.ParseSortKey("2,2nr")
	if err != nil || key.StartField != 2 || !key.Numeric || !key.Reverse {
		t.Fatal(key, err)
	}
	opts := uniz.SortOptions{Keys: []uniz.SortKey{key}, Unique: true}
	in := []string{"a 2", "b 10", "c 10"}
	if got := uniz.SortLines(in, opts); !slices.Equal(got, []string{"b 10", "a 2"}) || in[0] != "a 2" {
		t.Fatal(got, in)
	}
	if n, err := uniz.CheckSort(t.Context(), strings.NewReader("b 10\na 2\nc 5"), opts); err != nil || n != 3 {
		t.Fatal(n, err)
	}
	if _, err := uniz.CheckSort(t.Context(), failingReader{}, opts); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	for _, flag := range []string{"-c", "-C"} {
		_, err := run(t, "b\na", "sort", flag)
		var exit *uniz.ExitError
		if !errors.As(err, &exit) || exit.Code != 1 || (exit.Err == nil) != (flag == "-C") {
			t.Fatalf("%s: %v", flag, err)
		}
	}
}

func TestRecordFilters(t *testing.T) {
	runCases(t, []commandCase{
		{"skip fields and characters", []string{"uniq", "-ci", "-f1", "-s1", "-w2"}, "abc 猫Ax\nd\t猫ay\ny 猫Bz", "      2 abc 猫Ax\n      1 y 猫Bz\n", 0},
		{"skip multibyte", []string{"uniq", "-s1"}, "猫a\nxb\nλb", "猫a\nxb\n", 0},
		{"zero width", []string{"uniq", "-w0"}, "abc\nxyz", "abc\n", 0},
		{"invalid skip", []string{"uniq", "-f-1"}, "abc\nxyz", "", 2},
		{"nul sort", []string{"sort", "-z"}, "b\ny\x00a\x00\x00a", "\x00a\x00a\x00b\ny\x00", 0},
		{"nul uniq", []string{"uniq", "-zc"}, "a\nb\x00a\nb\x00c", "      2 a\nb\x00      1 c\x00", 0},
		{"nul cut", []string{"cut", "-zd,", "-f2", "--complement"}, "a\nb,c,d\x00e,f", "a\nb,d\x00e", 0},
		{"byte offsets", []string{"cut", "-b2-3"}, "éx\n", "\xa9x\n", 0},
		{"complement overlapping", []string{"cut", "--complement", "-c2-3,3-4"}, "猫abcd\n", "猫d\n", 0},
		{"invalid option value", []string{"cut", "--complement=false", "-b1"}, "", "", 2},
		{"complement as value", []string{"cut", "-d", "--complement", "-f1"}, "", "", 2},
	})
}

func TestFilterOutputFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "in", "b\na\na")
	if err := os.Chmod("in", 0640); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, "", "sort", "-o", "in", "in"); err != nil || out != "" || read(t, "in") != "a\na\nb\n" {
		t.Fatal(out, err)
	}
	if out, err := run(t, "", "uniq", "in", "in"); err != nil || out != "" || read(t, "in") != "a\nb\n" {
		t.Fatal(out, err)
	}
	if st, err := os.Stat("in"); err != nil || st.Mode().Perm() != 0640 {
		t.Fatal(st, err)
	}
	if err := os.Symlink("in", "link"); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"sort", "-o", "in", "missing"}, {"uniq", "missing", "in"}, {"sort", "-o", "link"}, {"uniq", "-", "link"}} {
		if _, err := run(t, "changed", args...); err == nil || read(t, "in") != "a\nb\n" {
			t.Fatal(args, err)
		}
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 2 {
		t.Fatal(entries, err)
	}
}
