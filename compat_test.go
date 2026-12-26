package uniz_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pkar/uniz"
)

// These are hand-written examples of shared behavior, GNU extensions and BSD
// conventions. The labels describe the examples' origins, not exclusivity.
// Use the public runner and in-memory inputs so the tests do not depend on
// which utilities, locale or files happen to be present on the host.
func TestCompatibility(t *testing.T) {
	type example struct {
		Name   string
		Args   []string
		Files  map[string]string
		Stdin  string
		Stdout string
		Status int
	}
	var cases struct {
		Shared []example
		GNU    []example
		BSD    []example
	}
	f, err := os.Open("testdata/compat.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cases); err != nil {
		t.Fatal(err)
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		t.Fatal("trailing data in compat.json")
	}
	for _, group := range []struct {
		name string
		rows []example
	}{{"shared", cases.Shared}, {"gnu", cases.GNU}, {"bsd", cases.BSD}} {
		if len(group.rows) == 0 {
			t.Fatalf("missing %s examples", group.name)
		}
		for _, tc := range group.rows {
			t.Run(group.name+"/"+tc.Name, func(t *testing.T) {
				if tc.Name == "" || len(tc.Args) == 0 {
					t.Fatal("example requires a name and command")
				}
				files := fstest.MapFS{}
				for name, data := range tc.Files {
					files[name] = &fstest.MapFile{Data: []byte(data)}
				}
				var out, stderr bytes.Buffer
				r := uniz.New(uniz.Config{
					FS: files, Env: []string{"LC_ALL=C"}, AllowCommands: []string{tc.Args[0]},
					Stdin: strings.NewReader(tc.Stdin), Stdout: &out, Stderr: &stderr,
				})
				err := r.Run(t.Context(), tc.Args)
				// Expected nonzero statuses represent results such as no
				// match or differing files. A diagnostic is still a failure.
				var exit *uniz.ExitError
				if err != nil && (!errors.As(err, &exit) || exit.Err != nil) {
					t.Fatalf("%q: %v", tc.Args, err)
				}
				if got := uniz.ExitCode(err); got != tc.Status || out.String() != tc.Stdout || stderr.Len() != 0 {
					t.Errorf("%q: status %d, stdout %q, stderr %q; want status %d, stdout %q, empty stderr",
						tc.Args, got, out.String(), stderr.String(), tc.Status, tc.Stdout)
				}
			})
		}
	}
}
