package uniz

import (
	"context"
	"io"
	"time"

	"github.com/pkar/uniz/internal/extras"
)

// JSONOptions controls JSON formatting and selection.
type JSONOptions = extras.JSONOptions

// JSON formats a stream of JSON values or extracts a dotted path.
func JSON(ctx context.Context, dst io.Writer, src io.Reader, o JSONOptions) error {
	return extras.JSON(ctx, dst, src, o)
}

// CSVOptions selects columns and output format.
type CSVOptions = extras.CSVOptions

// CSV projects CSV records and optionally converts them to JSON lines.
func CSV(ctx context.Context, dst io.Writer, src io.Reader, o CSVOptions) error {
	return extras.CSV(ctx, dst, src, o)
}

// URLEncode escapes a query value or path segment.
func URLEncode(s string, path bool) string { v, _ := extras.URL(s, false, path); return v }

// URLDecode decodes a query value or path segment.
func URLDecode(s string, path bool) (string, error) { return extras.URL(s, true, path) }

// UUID generates a random version 4 UUID.
func UUID() string { return extras.UUID() }

// Factors returns prime factors in ascending order.
func Factors(ctx context.Context, n uint64) ([]uint64, error) { return extras.Factors(ctx, n) }

// Calendar renders a Gregorian month with weeks starting on Sunday or Monday.
func Calendar(year int, month time.Month, monday bool) (string, error) {
	return extras.Calendar(year, month, monday)
}

// Which returns all matching executable paths on PATH.
func Which(ctx context.Context, name string) ([]string, error) {
	return extras.Locate(ctx, name, false)
}

// Whereis also searches conventional system, source and manual directories.
func Whereis(ctx context.Context, name string) ([]string, error) {
	return extras.Locate(ctx, name, true)
}

// Watch calls fn repeatedly until the count, cancellation or first error. Zero count repeats forever.
func Watch(ctx context.Context, interval time.Duration, count int, fn func(context.Context) error) error {
	return extras.Watch(ctx, interval, count, fn)
}

// LookupDNS resolves a name or address using the system resolver.
func LookupDNS(ctx context.Context, name, kind string) ([]string, error) {
	return extras.Lookup(ctx, name, kind)
}

// HTTPOptions configures HTTP GET and HEAD requests.
type HTTPOptions = extras.HTTPOptions

// Fetch streams an HTTP response to dst and reports non-2xx statuses as errors.
func Fetch(ctx context.Context, dst io.Writer, address string, o HTTPOptions) error {
	return extras.Fetch(ctx, dst, address, o)
}
