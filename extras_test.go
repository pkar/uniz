package uniz_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pkar/uniz"
)

func TestExtraCommands(t *testing.T) {
	runCases(t, []commandCase{
		{"json path", []string{"json", "-rp", "a.1"}, `{"a":[0,"ok"]}`, "ok\n", 0},
		{"large number", []string{"json", "-c"}, `[ 9007199254740993 ]`, "[9007199254740993]\n", 0},
		{"bad json", []string{"json"}, "{", "", 1},
		{"csv", []string{"csv", "-Hjf", "name"}, "id,name\n1,\"A,B\"\n", "{\"name\":\"A,B\"}\n", 0},
		{"tsv", []string{"csv", "-d", "\t", "-f", "2,1"}, "A\tB\n", "B,A\n", 0},
		{"encode", []string{"urlencode", "a b/c"}, "", "a+b%2Fc\n", 0},
		{"decode", []string{"urldecode", "-p"}, "a+b%2Fc", "a+b/c\n", 0},
		{"bad escape", []string{"urldecode", "%ff%"}, "", "", 1},
		{"watch", []string{"watch", "-n.001", "-c2", "echo", "hello"}, "", "hello\nhello\n", 0},
		{"factor", []string{"factor"}, "1 36\n97", "1:\n36: 2 2 3 3\n97: 97\n", 0},
		{"dns local", []string{"dig", "+short", "127.0.0.1"}, "", "127.0.0.1\n", 0},
		{"host local", []string{"host", "-t", "A", "127.0.0.1"}, "", "127.0.0.1\tA\t127.0.0.1\n", 0},
		{"bad query", []string{"dig", "invalid", "BAD"}, "", "", 1},
		{"decimal", []string{"seq", "0.1", "0.1", "0.3"}, "", "0.1\n0.2\n0.3\n", 0},
		{"descending", []string{"seq", "-f", "%.2f", "1", "-.25", "0.5"}, "", "1.00\n0.75\n0.50\n", 0},
		{"width", []string{"seq", "-w", "-s,", "8", "11"}, "", "08,09,10,11\n", 0},
		{"bad format", []string{"seq", "-f", "%s", "1"}, "", "", 2},
		{"positions", []string{"printf", "%2$s %1$d ", "7", "hi", "8", "ok"}, "", "hi 7 ok 8 ", 0},
		{"positional width", []string{"printf", "%2$*1$s", "4", "a"}, "", "   a", 0},
		{"quote", []string{"printf", "%q %q %q", "a'b", "a b", ""}, "", "'a'\\''b' 'a b' ''", 0},
		{"nul grep", []string{"grep", "--null-data", "b"}, "ab\nx\x00z\x00", "ab\nx\x00", 0},
		{"null names", []string{"grep", "-lZ", "x"}, "x\n", "(standard input)\x00", 0},
		{"named flags", []string{"sort", "--field-separator=,", "--key", "2,2n"}, "a,10\nb,2", "b,2\na,10\n", 0},
	})
	out, err := run(t, "", "uuidgen")
	if err != nil || !regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}\n$`).MatchString(out) {
		t.Fatal(out, err)
	}
	out, err = run(t, "", "cal", "-m", "2", "2024")
	if err != nil || !strings.Contains(out, "Mo Tu We") || !strings.Contains(out, "29\n") {
		t.Fatal(out, err)
	}
	if s, err := uniz.Calendar(1900, time.February, false); err != nil || strings.Contains(s, "29") {
		t.Fatal(s, err)
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "test-uniz-bin")
	write(t, p, "")
	if err := os.Chmod(p, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	for _, cmd := range []string{"which", "whereis"} {
		out, err := run(t, "", cmd, "test-uniz-bin")
		if err != nil || !strings.Contains(out, p) {
			t.Fatal(out, err)
		}
	}
}
func TestHTTPCommands(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail" {
			http.Error(w, "failed", 404)
			return
		}
		w.Header().Set("X-Test", "ok")
		fmt.Fprint(w, "hello "+r.Header.Get("X-Name"))
	}))
	defer srv.Close()
	out, err := run(t, "", "http", "-H", "X-Name: world", srv.URL)
	if err != nil || out != "hello world" {
		t.Fatal(out, err)
	}
	out, err = run(t, "", "http", "-I", srv.URL)
	if err != nil || !strings.Contains(out, "X-Test: ok") || strings.Contains(out, "hello") {
		t.Fatal(out, err)
	}
	dir := t.TempDir()
	r := uniz.New(uniz.Config{Dir: dir})
	if err := r.Run(t.Context(), []string{"wget", srv.URL + "/data"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Run(t.Context(), []string{"wget", "-O", "data", srv.URL + "/fail"}); err == nil || read(t, filepath.Join(dir, "data")) != "hello " {
		t.Fatal(err)
	}
	if err := uniz.Fetch(t.Context(), failWriter{}, srv.URL, uniz.HTTPOptions{}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
}

func TestDiskSortAndMerge(t *testing.T) {
	dir := t.TempDir()
	var input []string
	for i := 90; i >= 0; i-- {
		input = append(input, fmt.Sprintf("v%d %d", i%15, i))
	}
	opts := uniz.SortOptions{Keys: []uniz.SortKey{{StartField: 1, EndField: 1, Version: true}}, Unique: true, MemoryLimit: 1, TempDir: dir}
	var out bytes.Buffer
	if err := uniz.Sort(t.Context(), &out, strings.NewReader(strings.Join(input, "\n")), opts); err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(got) != 15 || got[2] != "v2 77" || got[10] != "v10 85" || !slices.Equal(got, uniz.SortLines(input, opts)) {
		t.Fatal(got)
	}
	if err := uniz.Sort(t.Context(), failWriter{}, strings.NewReader("x\ny"), opts); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
	write(t, filepath.Join(dir, "a"), "a\nc")
	write(t, filepath.Join(dir, "b"), "b\nc\nd\n")
	if v, err := run(t, "", "sort", "-mu", filepath.Join(dir, "a"), filepath.Join(dir, "b")); err != nil || v != "a\nb\nc\nd\n" {
		t.Fatal(v, err)
	}
	if v, err := run(t, "v10\nv2\nv1", "sort", "-VS1", "-T", dir); err != nil || v != "v1\nv2\nv10\n" {
		t.Fatal(v, err)
	}
}
