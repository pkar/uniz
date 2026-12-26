package uniz

import (
	"context"
	"io"
	"iter"

	"github.com/pkar/uniz/internal/text"
)

// Streaming operations below require non-nil streams, leave them open, and
// check cancellation between reads and writes; they cannot interrupt a
// blocked read or write.

// ErrNegativeCount reports a negative Head, Tail or Uniq count.
var ErrNegativeCount = text.ErrNegativeCount

// ErrZeroStep reports a zero Seq step.
var ErrZeroStep = text.ErrZeroStep

// SliceOptions selects lines (default) or bytes for Head and Tail. ExcludeLast
// applies to Head only. FromStart starts Tail output at 1-based position Count.
type SliceOptions = text.SliceOptions

// Head copies the first Count lines or bytes, or all but the last Count when
// ExcludeLast is set. Count must be nonnegative in both modes. Excluding a
// suffix buffers only that suffix and the current input chunk or line.
func Head(ctx context.Context, dst io.Writer, src io.Reader, opts SliceOptions) error {
	return text.Head(ctx, dst, src, opts)
}

// Tail copies the last opts.Count lines or bytes, or everything from position
// Count with FromStart. Regular files are read backward to locate the suffix
// before streaming it. Other readers buffer the suffix through EOF.
// FromStart streams the result as it reads.
func Tail(ctx context.Context, dst io.Writer, src io.Reader, opts SliceOptions) error {
	return text.Tail(ctx, dst, src, opts)
}

// FollowOptions controls the initial suffix, rotation and polling interval.
type FollowOptions = text.FollowOptions

// FollowTail follows named regular files until cancellation or error.
// ByName reopens replaced files and retries paths that don't exist yet.
func FollowTail(ctx context.Context, dst io.Writer, paths []string, opts FollowOptions) error {
	return text.FollowTail(ctx, dst, paths, opts)
}

// SortOptions controls Sort, SortLines, and CheckSort. Numeric compares
// decimal prefixes exactly. Keys are applied in order.
type SortOptions = text.SortOptions

// SortKey selects an inclusive, 1-based field and character range.
type SortKey = text.SortKey

// ParseSortKey parses a sort -k argument such as "2,2nr".
func ParseSortKey(spec string) (SortKey, error) { return text.ParseSortKey(spec) }

// SortLines returns a sorted copy. Ties use whole-record byte order unless
// Stable or Unique is set. Unique keeps the first record for each key.
func SortLines(lines []string, opts SortOptions) []string { return text.SortLines(lines, opts) }

// Sort writes ordered records terminated by newline or NUL. A positive
// MemoryLimit enables sorted runs on disk. Otherwise sorting is in memory.
func Sort(ctx context.Context, dst io.Writer, src io.Reader, opts SortOptions) error {
	return text.Sort(ctx, dst, src, opts)
}

// CheckSort returns the 1-based position of the first out-of-order record
// or zero if sorted. Unique also rejects equal keys.
func CheckSort(ctx context.Context, src io.Reader, opts SortOptions) (int64, error) {
	return text.CheckSort(ctx, src, opts)
}

// ReadLines reads lines without trailing newlines; a final unterminated line
// is included. Lines read before an error are returned with it.
func ReadLines(ctx context.Context, src io.Reader) ([]string, error) {
	return text.ReadLines(ctx, src)
}

// UniqOptions controls Uniq.
type UniqOptions = text.UniqOptions

// Uniq collapses adjacent equal keys and prints the first original record
// in each selected run, terminated by newline or NUL with ZeroTerminated.
func Uniq(ctx context.Context, dst io.Writer, src io.Reader, opts UniqOptions) error {
	return text.Uniq(ctx, dst, src, opts)
}

// SeqOptions describes an integer sequence. Separator is written verbatim
// between numbers; use "\n" for one number per line.
type SeqOptions = text.SeqOptions

// Seq writes the sequence in decimal followed by a newline. A zero Step
// returns ErrZeroStep.
func Seq(ctx context.Context, dst io.Writer, opts SeqOptions) error {
	return text.Seq(ctx, dst, opts)
}

// Sequence yields first, first+step, ... up to and including last. A zero
// step yields nothing; iteration stops before int64 overflow.
func Sequence(first, step, last int64) iter.Seq[int64] { return text.Sequence(first, step, last) }

// Yes writes line plus newline until writing fails or ctx is canceled. With a
// writer that never fails, it runs until ctx is canceled.
func Yes(ctx context.Context, dst io.Writer, line string) error { return text.Yes(ctx, dst, line) }

// Merge combines already sorted inputs, taking equal keys in input order.
func Merge(ctx context.Context, dst io.Writer, inputs []io.Reader, opts SortOptions) error {
	return text.Merge(ctx, dst, inputs, opts)
}

// DecimalSeqOptions describes a decimal sequence using strings for exact steps.
type DecimalSeqOptions = text.DecimalSeqOptions

// DecimalSeq writes a sequence with optional zero-padding or a floating format.
func DecimalSeq(ctx context.Context, dst io.Writer, o DecimalSeqOptions) error {
	return text.DecimalSeq(ctx, dst, o)
}
