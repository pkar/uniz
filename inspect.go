package uniz

import (
	"context"
	"io"

	"github.com/pkar/uniz/internal/inspect"
)

// DiffOptions controls normal and unified line comparisons.
type DiffOptions = inspect.DiffOptions

// Diff prints line differences and returns true if the inputs differ.
// Both inputs are held in memory. Unified output omits timestamps.
func Diff(ctx context.Context, dst io.Writer, a, b io.Reader, opts DiffOptions) (bool, error) {
	return inspect.Diff(ctx, dst, a, b, opts)
}

// CmpOptions controls byte comparison and offset handling.
type CmpOptions = inspect.CmpOptions

// Cmp compares streams byte by byte and returns true if they differ.
func Cmp(ctx context.Context, dst io.Writer, a, b io.Reader, opts CmpOptions) (bool, error) {
	return inspect.Cmp(ctx, dst, a, b, opts)
}

// TreeOptions selects directory depth, filters and presentation.
type TreeOptions = inspect.TreeOptions

// Tree prints a hierarchy rooted at path, without descending into links.
func Tree(ctx context.Context, dst io.Writer, path string, opts TreeOptions) error {
	return inspect.Tree(ctx, dst, path, opts)
}

// FileType contains a description, MIME type, and character encoding.
type FileType = inspect.FileType

// Identify samples up to 8 KiB of a stream to estimate its content type.
func Identify(ctx context.Context, src io.Reader) (FileType, error) {
	return inspect.Identify(ctx, src)
}

// File identifies a path using its mode and up to 8 KiB of content.
// With follow false, symbolic links are reported as links.
func File(ctx context.Context, path string, follow bool) (FileType, error) {
	return inspect.File(ctx, path, follow)
}

// StringsOptions controls printable ASCII extraction.
type StringsOptions = inspect.StringsOptions

// Strings prints runs of at least Minimum printable ASCII bytes (default 4).
func Strings(ctx context.Context, dst io.Writer, src io.Reader, opts StringsOptions) error {
	return inspect.Strings(ctx, dst, src, opts)
}

// HexdumpOptions controls the format and byte range of a dump.
type HexdumpOptions = inspect.HexdumpOptions

// Hexdump renders a hexadecimal, octal, decimal or character dump.
func Hexdump(ctx context.Context, dst io.Writer, src io.Reader, opts HexdumpOptions) error {
	return inspect.Hexdump(ctx, dst, src, opts)
}

// XxdOptions controls grouped or plain hexadecimal encoding and decoding.
type XxdOptions = inspect.XxdOptions

// Xxd encodes a stream, or decodes plain hex or contiguous dump rows.
func Xxd(ctx context.Context, dst io.Writer, src io.Reader, opts XxdOptions) error {
	return inspect.Xxd(ctx, dst, src, opts)
}

// SedOptions controls stream editing and regular expression syntax.
type SedOptions = inspect.SedOptions

// Sed applies the line-oriented edit script without modifying input files.
func Sed(ctx context.Context, dst io.Writer, src io.Reader, script string, opts SedOptions) error {
	return inspect.Sed(ctx, dst, src, script, opts)
}

// ColumnOptions controls listing width and field separation.
type ColumnOptions = inspect.ColumnOptions

// Column lays out lines or aligns table fields. It reads all input into memory.
func Column(ctx context.Context, dst io.Writer, src io.Reader, opts ColumnOptions) error {
	return inspect.Column(ctx, dst, src, opts)
}

// LookOptions controls prefix comparison.
type LookOptions = inspect.LookOptions

// Look prints lines matching prefix and returns the number of matches.
func Look(ctx context.Context, dst io.Writer, src io.Reader, prefix string, opts LookOptions) (int64, error) {
	return inspect.Look(ctx, dst, src, prefix, opts)
}
