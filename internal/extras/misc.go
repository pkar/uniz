package extras

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pkar/uniz/internal/runenv"
)

// UUID creates a random RFC 9562 version 4 UUID.
func UUID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// Factors returns prime factors of a small unsigned integer in ascending order.
func Factors(ctx context.Context, n uint64) ([]uint64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var out []uint64
	for i := uint64(2); i <= n/i; {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for n%i == 0 {
			out = append(out, i)
			n /= i
		}
		if i == 2 {
			i++
		} else {
			i += 2
		}
	}
	if n > 1 {
		out = append(out, n)
	}
	return out, nil
}

// Calendar renders a month in the proleptic Gregorian calendar.
func Calendar(year int, m time.Month, monday bool) (string, error) {
	if year < 1 || year > 9999 || m < 1 || m > 12 {
		return "", fmt.Errorf("invalid month or year")
	}
	var b strings.Builder
	title := fmt.Sprintf("%s %d", m, year)
	b.WriteString(strings.Repeat(" ", (20-len(title))/2) + title + "\n")
	offset := int(time.Date(year, m, 1, 0, 0, 0, 0, time.UTC).Weekday())
	if monday {
		offset = (offset + 6) % 7
		b.WriteString("Mo Tu We Th Fr Sa Su\n")
	} else {
		b.WriteString("Su Mo Tu We Th Fr Sa\n")
	}
	b.WriteString(strings.Repeat("   ", offset))
	last := time.Date(year, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
	for i := 1; i <= last; i++ {
		fmt.Fprintf(&b, "%2d", i)
		if (offset+i)%7 == 0 || i == last {
			b.WriteByte('\n')
		} else {
			b.WriteByte(' ')
		}
	}
	return b.String(), nil
}

// Locate searches PATH, additionally checking conventional manual and
// source directories when extended. No command is invoked.
func Locate(ctx context.Context, name string, extended bool) ([]string, error) {
	path, _ := runenv.Lookup(ctx, "PATH")
	dirs := filepath.SplitList(path)
	if extended {
		dirs = append(dirs, "/bin", "/usr/bin", "/usr/local/bin", "/usr/src", "/usr/local/src")
	}
	if strings.ContainsAny(name, "/\\") {
		dirs = []string{""}
	}
	seen := map[string]bool{}
	var out []string
	add := func(p string, manual bool) {
		if seen[p] {
			return
		}
		st, err := os.Stat(runenv.Path(ctx, p))
		if err == nil && (manual || st.Mode().IsRegular() && st.Mode().Perm()&0111 != 0) {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, dir := range dirs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		add(filepath.Join(dir, name), extended && strings.HasSuffix(dir, "/src"))
	}
	if extended && filepath.Base(name) == name && !strings.ContainsAny(name, "*?[]\\") {
		for _, base := range []string{"/usr/share/man", "/usr/local/share/man"} {
			matches, _ := filepath.Glob(filepath.Join(base, "man*", name+".*"))
			for _, m := range matches {
				add(m, true)
			}
		}
	}
	if len(out) == 0 {
		return nil, ErrMissing
	}
	return out, nil
}

// Watch calls fn immediately and then at intervals until canceled. Zero count repeats forever.
func Watch(ctx context.Context, interval time.Duration, count int, fn func(context.Context) error) error {
	if interval <= 0 || count < 0 {
		return fmt.Errorf("invalid interval or count")
	}
	for i := 1; ; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := fn(ctx); err != nil {
			return err
		}
		if i == count {
			return nil
		}
		select {
		case <-time.After(interval):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// PrintFactors prints prime factors of each decimal input.
func PrintFactors(ctx context.Context, dst io.Writer, n uint64) error {
	values, err := Factors(ctx, n)
	if err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d:", n)
	for _, x := range values {
		fmt.Fprintf(&b, " %d", x)
	}
	_, err = fmt.Fprintln(dst, b.String())
	return err
}
