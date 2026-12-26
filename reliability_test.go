package uniz_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pkar/uniz"
)

// Check that accepted keys produce the same order in the streaming checker.
func FuzzSortKey(f *testing.F) {
	f.Add("2,2nr", "a 2\nb 10\nc 100\nc 2", false)
	f.Add("1.2,1.5V", "c10\nc1\nc02\nc2", true)
	f.Add("1.0", "", true)
	f.Add("1,1f", "é\nÉ\n\xff", true)
	f.Fuzz(func(t *testing.T, spec, data string, unique bool) {
		if len(spec) > 128 || len(data) > 4096 {
			t.Skip()
		}
		key, err := uniz.ParseSortKey(spec)
		if err != nil {
			return
		}
		opts := uniz.SortOptions{Keys: []uniz.SortKey{key}, Unique: unique}
		lines := uniz.SortLines(strings.Split(data, "\n"), opts)
		pos, err := uniz.CheckSort(t.Context(), strings.NewReader(strings.Join(lines, "\n")+"\n"), opts)
		if err != nil || pos != 0 {
			t.Fatalf("disorder at record %d for %q: %v", pos, spec, err)
		}
	})
}

// Selecting a set of byte positions and its complement must preserve the
// original byte count and each stream's input record boundaries.
func FuzzCutRanges(f *testing.F) {
	f.Add("-2,1-4,7-", "abcdefg\nm\n")
	f.Add("1,4,7", "é\x00x\n\xff")
	f.Add("3-2", "")
	f.Fuzz(func(t *testing.T, spec, data string) {
		if len(spec) > 128 || len(data) > 4096 {
			t.Skip()
		}
		_, err := uniz.ParseRanges(spec)
		a, e := run(t, data, "cut", "-b"+spec)
		if err != nil {
			if uniz.ExitCode(e) != 2 {
				t.Fatalf("invalid ranges %q accepted: %v", spec, e)
			}
			return
		}
		b, other := run(t, data, "cut", "--complement", "--bytes="+spec)
		n := strings.Count(data, "\n")
		if e != nil || other != nil || strings.Count(a, "\n") != n || strings.Count(b, "\n") != n || len(a)+len(b) != len(data)+n {
			t.Fatalf("cut %q: %q %v / %q %v", spec, a, e, b, other)
		}
	})
}

func BenchmarkLargeFile(b *testing.B) {
	dir := b.TempDir()
	data := bytes.Repeat([]byte("zebra 100\napple 3\nlemon 24\n"), 1<<17)
	path := filepath.Join(dir, "data")
	if err := os.WriteFile(path, data, 0600); err != nil {
		b.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		b.Fatal(err)
	}
	defer f.Close()
	m, err := uniz.CompilePattern([]string{"apple"}, uniz.PatternOptions{Syntax: uniz.FixedStrings})
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		run  func(*testing.B) error
	}{
		{"Cat", func(b *testing.B) error {
			_, err := uniz.Cat(b.Context(), io.Discard, f)
			return err
		}},
		{"TailSeek", func(b *testing.B) error {
			return uniz.Tail(b.Context(), io.Discard, f, uniz.SliceOptions{Count: 10})
		}},
		{"Grep", func(b *testing.B) error {
			_, err := uniz.Grep(b.Context(), io.Discard, f, m, uniz.GrepOptions{})
			return err
		}},
		{"SortMemory", func(b *testing.B) error {
			return uniz.Sort(b.Context(), io.Discard, f, uniz.SortOptions{})
		}},
		{"SortDisk", func(b *testing.B) error {
			return uniz.Sort(b.Context(), io.Discard, f, uniz.SortOptions{MemoryLimit: 1 << 20, TempDir: dir})
		}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			if tc.name != "TailSeek" {
				b.SetBytes(int64(len(data)))
			}
			for b.Loop() {
				if _, err := f.Seek(0, io.SeekStart); err != nil {
					b.Fatal(err)
				}
				if err := tc.run(b); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
