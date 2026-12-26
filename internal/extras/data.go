// Package extras implements data filters and standalone utilities.
package extras

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
)

type input struct {
	ctx context.Context
	r   io.Reader
}

func (i input) Read(p []byte) (int, error) {
	if err := i.ctx.Err(); err != nil {
		return 0, err
	}
	return i.r.Read(p)
}

// JSONOptions selects a dotted object/array path and rendering style.
type JSONOptions struct {
	Path         string
	Compact, Raw bool
}

// JSON processes one JSON value at a time, retaining exact number spellings.
func JSON(ctx context.Context, dst io.Writer, src io.Reader, o JSONOptions) error {
	dec := json.NewDecoder(input{ctx, src})
	dec.UseNumber()
	enc := json.NewEncoder(dst)
	enc.SetEscapeHTML(false)
	if !o.Compact {
		enc.SetIndent("", "  ")
	}
	path := strings.TrimPrefix(o.Path, ".")
	for n := 0; ; n++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		var v any
		err := dec.Decode(&v)
		if err == io.EOF && n > 0 {
			return nil
		}
		if err != nil {
			return err
		}
		if path != "" {
			for key := range strings.SplitSeq(path, ".") {
				switch x := v.(type) {
				case map[string]any:
					var ok bool
					v, ok = x[key]
					if !ok {
						return fmt.Errorf("missing key %q", key)
					}
				case []any:
					index, e := strconv.Atoi(key)
					if e != nil || index < 0 || index >= len(x) {
						return fmt.Errorf("invalid array index %q", key)
					}
					v = x[index]
				default:
					return fmt.Errorf("cannot select %q from %T", key, v)
				}
			}
		}
		if s, ok := v.(string); ok && o.Raw {
			_, err = fmt.Fprintln(dst, s)
		} else {
			err = enc.Encode(v)
		}
		if err != nil {
			return err
		}
	}
}

// CSVOptions configures CSV projection. Columns are one-based numbers or,
// with Header, column names. JSON writes one object or array per row.
type CSVOptions struct {
	Delimiter, OutputDelimiter rune
	Columns                    []string
	Header, JSON               bool
}

func CSV(ctx context.Context, dst io.Writer, src io.Reader, o CSVOptions) error {
	r := csv.NewReader(input{ctx, src})
	w := csv.NewWriter(dst)
	enc := json.NewEncoder(dst)
	if o.Delimiter != 0 {
		r.Comma = o.Delimiter
	}
	if o.OutputDelimiter != 0 {
		w.Comma = o.OutputDelimiter
	}
	var indices []int
	var names []string
	for n := 0; ; n++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		row, err := r.Read()
		if err == io.EOF {
			w.Flush()
			return w.Error()
		}
		if err != nil {
			return err
		}
		if n == 0 {
			byName := map[string]int{}
			if o.Header {
				for i, name := range row {
					if _, ok := byName[name]; ok {
						return fmt.Errorf("duplicate column %q", name)
					}
					byName[name] = i
				}
			}
			for _, key := range o.Columns {
				i, ok := byName[key]
				if !ok {
					v, e := strconv.Atoi(key)
					if e != nil || v < 1 || v > len(row) {
						return fmt.Errorf("invalid column %q", key)
					}
					i = v - 1
				}
				indices = append(indices, i)
			}
			if len(indices) == 0 {
				for i := range row {
					indices = append(indices, i)
				}
			}
		}
		selected := make([]string, len(indices))
		for j, i := range indices {
			selected[j] = row[i]
		}
		if n == 0 && o.Header {
			names = selected
			if o.JSON {
				continue
			}
		}
		switch {
		case !o.JSON:
			err = w.Write(selected)
		case o.Header:
			record := map[string]string{}
			for i, key := range names {
				record[key] = selected[i]
			}
			err = enc.Encode(record)
		default:
			err = enc.Encode(selected)
		}
		if err != nil {
			return err
		}
	}
}

// URL transforms one query value or path segment.
func URL(s string, decode, path bool) (string, error) {
	if decode {
		if path {
			return url.PathUnescape(s)
		}
		return url.QueryUnescape(s)
	}
	if path {
		return url.PathEscape(s), nil
	}
	return url.QueryEscape(s), nil
}

// ReadValue reads a single value, ignoring one terminal newline.
func ReadValue(ctx context.Context, r io.Reader) (string, error) {
	b, err := io.ReadAll(input{ctx, r})
	return strings.TrimSuffix(string(b), "\n"), err
}

var ErrMissing = errors.New("command not found")
