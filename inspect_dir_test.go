package uniz_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/pkar/uniz"
)

func TestRunnerDirectoryGrepSymlinkParent(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "actual", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("actual/sub", filepath.Join(dir, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	write(t, filepath.Join(dir, "actual", "src", "nested", "data"), "match correct\n")
	write(t, filepath.Join(dir, "src", "nested", "other"), "match wrong\n")
	for _, tc := range []struct{ dir, operand string }{
		{dir, "link/../src"},
		{dir + "/link/..", "src"},
	} {
		var out bytes.Buffer
		r := uniz.New(uniz.Config{Dir: tc.dir, Stdout: &out})
		if err := r.Run(t.Context(), []string{"grep", "-r", "match", tc.operand}); err != nil {
			t.Fatal(err)
		}
		if want := tc.operand + "/nested/data:match correct\n"; out.String() != want {
			t.Errorf("grep -r %s: got %q, want %q", tc.operand, out.String(), want)
		}
	}
}

func TestRunnerDirectoryPredicates(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "marker"), "present")
	r := uniz.New(uniz.Config{Dir: dir})
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{"test", "-s", "marker"}, 0},
		{[]string{"[", "marker", "-ef", filepath.Join(dir, "marker"), "]"}, 0},
		{[]string{"test", "-d", ".", "-a", "-f", "marker", "-a", "-r", "marker"}, 0},
		{[]string{"test", "!", "-e", "marker"}, 1},
		{[]string{"test", "-z", ""}, 0},
		{[]string{"test", "-e", ""}, 1},
		{[]string{"test", "marker", "=", filepath.Join(dir, "marker")}, 1},
		{[]string{"pathchk", "marker/child"}, 1},
		{[]string{"pathchk", "-p", "marker/child"}, 0},
	} {
		err := r.Run(t.Context(), tc.args)
		if code := uniz.ExitCode(err); code != tc.code {
			t.Errorf("%v: code %d, want %d, err=%v", tc.args, code, tc.code, err)
		}
	}
	restricted := uniz.New(uniz.Config{FS: fstest.MapFS{}})
	for _, name := range []string{"test", "[", "pathchk", "nohup"} {
		if err := restricted.Run(t.Context(), []string{name}); !errors.Is(err, uniz.ErrRestrictedFS) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Reuse this test executable to check the child's actual working directory.
func TestRunnerDirectoryNohup(t *testing.T) {
	if os.Getenv("UNIZ_TEST_NOHUP_CHILD") == "1" {
		if read(t, "marker") != "present" {
			t.Fatal("child working directory mismatch")
		}
		return
	}
	dir := t.TempDir()
	write(t, filepath.Join(dir, "marker"), "present")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	r := uniz.New(uniz.Config{Dir: dir, Env: append(os.Environ(), "UNIZ_TEST_NOHUP_CHILD=1"), Stdout: &output, Stderr: &output})
	if err := r.Run(t.Context(), []string{"nohup", self, "-test.run=^TestRunnerDirectoryNohup$"}); err != nil {
		t.Fatalf("%v, %s", err, output.String())
	}
}
