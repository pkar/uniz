package uniz_test

import (
	"bytes"
	"errors"
	"io"
	"math"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/pkar/uniz"
)

func TestHeadExcludeLast(t *testing.T) {
	long := strings.Repeat("x", 100000)
	for _, tc := range []struct {
		name, input, prefix string
		count               int64
		byBytes             bool
	}{
		{"empty", "", "", 1, false},
		{"blank", "\n\n\n", "\n", 2, false},
		{"unterminated", "a\nb\nc", "a\n", 2, false},
		{"long lines", long + "\n" + long, long + "\n", 1, false},
		{"all lines", "a\n\nb", "a\n\nb", 0, false},
		{"many lines", "a\nb\n", "", math.MaxInt64, false},
		{"all bytes", "a\nb", "a\nb", 0, true},
		{"huge count", "xy", "", math.MaxInt64, true},
		{"byte boundary", "aé", "a\xc3", 1, true},
		{"many bytes", long + long, long, int64(len(long)), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := uniz.SliceOptions{ExcludeLast: true, Count: tc.count, Bytes: tc.byBytes}
			var out bytes.Buffer
			if err := uniz.Head(t.Context(), &out, iotest.DataErrReader(strings.NewReader(tc.input)), opts); err != nil {
				t.Fatal(err)
			}
			if out.String() != tc.prefix {
				t.Fatalf("got %d bytes, want prefix of %d bytes", out.Len(), len(tc.prefix))
			}
			opts.ExcludeLast = false
			if err := uniz.Tail(t.Context(), &out, strings.NewReader(tc.input), opts); err != nil || out.String() != tc.input {
				t.Fatalf("head + tail returned %d bytes, want %d, err=%v", out.Len(), len(tc.input), err)
			}
		})
	}
}

func TestHeadExcludeLastErrors(t *testing.T) {
	opts := uniz.SliceOptions{ExcludeLast: true, Count: -1}
	if err := uniz.Head(t.Context(), io.Discard, strings.NewReader("a"), opts); !errors.Is(err, uniz.ErrNegativeCount) {
		t.Fatal(err)
	}
	opts.Count = 1
	for _, byBytes := range []bool{false, true} {
		opts.Bytes = byBytes
		var out bytes.Buffer
		r := io.MultiReader(strings.NewReader("a\nb"), failingReader{})
		if err := uniz.Head(t.Context(), &out, r, opts); !errors.Is(err, io.ErrUnexpectedEOF) || out.String() != "a\n" {
			t.Fatalf("got %q, err=%v", out.String(), err)
		}
		if err := uniz.Head(t.Context(), shortWriter{}, strings.NewReader("a\nb"), opts); !errors.Is(err, io.ErrShortWrite) {
			t.Fatal(err)
		}
		r = io.MultiReader(strings.NewReader("a\nb\n"), failingReader{})
		if err := uniz.Head(t.Context(), failWriter{}, r, opts); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatal(err)
		}
	}
}
