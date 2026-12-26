package text

import (
	"bufio"
	"cmp"
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// SortOptions controls ordering and record boundaries. Keys are applied in
// order. Without Keys, the entire record is compared.
type SortOptions struct {
	Reverse             bool   // Reverse comparisons, including the bytewise tie-break.
	Numeric             bool   // Compare decimal prefixes exactly. Missing numbers count as zero.
	Unique              bool   // Keep the first record for each distinct key.
	IgnoreCase          bool   // Compare with Unicode upper-case folding.
	Stable              bool   // Preserve input order on ties.
	HumanNumeric        bool   // Compare sign, unit suffix, then decimal magnitude.
	IgnoreLeadingBlanks bool   // Ignore leading spaces and tabs.
	Separator           string // Empty means blank-separated fields.
	Version             bool   // Compare digit sequences by magnitude.
	MemoryLimit         int64  // Approximate bytes per sorted run. Zero keeps records in memory.
	TempDir             string // Directory for spilled runs.
	Keys                []SortKey
	ZeroTerminated      bool // Separate records with NUL instead of newline.
}

// SortKey selects an inclusive range of fields and optional character
// positions. Positions start at 1. A zero EndField extends to the end of
// the record. A zero EndChar extends to the end of EndField. A key with
// any comparison flags set overrides the global comparison flags.
type SortKey struct {
	StartField, EndField int
	StartChar, EndChar   int
	IgnoreLeadingBlanks  bool // Count StartChar from the first nonblank.
	IgnoreEndBlanks      bool // Count EndChar from the first nonblank.
	IgnoreCase           bool
	Numeric              bool
	HumanNumeric         bool
	Reverse              bool
	Version              bool
}

// ParseSortKey parses a sort -k argument, e.g. "2,2nr" or "1.3,1.5".
func ParseSortKey(spec string) (SortKey, error) {
	var key SortKey
	parse := func(s string, field, char *int, start bool) bool {
		pos := strings.TrimRight(s, "bfhnrV")
		for _, flag := range s[len(pos):] {
			switch flag {
			case 'V':
				key.Version = true
			case 'b':
				if start {
					key.IgnoreLeadingBlanks = true
				} else {
					key.IgnoreEndBlanks = true
				}
			case 'f':
				key.IgnoreCase = true
			case 'h':
				key.HumanNumeric = true
			case 'n':
				key.Numeric = true
			case 'r':
				key.Reverse = true
			}
		}
		f, c, hasChar := strings.Cut(pos, ".")
		n, err := strconv.Atoi(f)
		if err != nil || n < 1 || strings.HasPrefix(f, "+") {
			return false
		}
		*field = n
		if hasChar {
			n, err = strconv.Atoi(c)
			if err != nil || n < 0 || start && n == 0 || c[0] < '0' || c[0] > '9' {
				return false
			}
			*char = n
		}
		return true
	}
	first, last, bounded := strings.Cut(spec, ",")
	if !parse(first, &key.StartField, &key.StartChar, true) ||
		bounded && !parse(last, &key.EndField, &key.EndChar, false) ||
		key.Numeric && key.HumanNumeric || key.Version && (key.Numeric || key.HumanNumeric) {
		return SortKey{}, fmt.Errorf("invalid key %q", spec)
	}
	return key, nil
}

// A blank-separated field includes its preceding spaces and tabs.
func skipFields(s string, n int) string {
	for ; n > 0 && len(s) > 0; n-- {
		s = strings.TrimLeft(s, " \t")
		i := strings.IndexAny(s, " \t")
		if i < 0 {
			return ""
		}
		s = s[i:]
	}
	return s
}

func charOffset(s string, n int) int {
	for i := range s {
		if n <= 0 {
			return i
		}
		n--
	}
	return len(s)
}

func fieldStart(s, sep string, index int) int {
	if index <= 1 {
		return 0
	}
	if sep == "" {
		return len(s) - len(skipFields(s, index-1))
	}
	offset := 0
	for ; index > 1; index-- {
		i := strings.Index(s[offset:], sep)
		if i < 0 {
			return len(s)
		}
		offset += i + len(sep)
	}
	return offset
}

func (k SortKey) extract(s, sep string) string {
	start := fieldStart(s, sep, k.StartField)
	end := len(s)
	if k.EndField > 0 {
		pos := fieldStart(s, sep, k.EndField)
		if k.EndChar > 0 {
			if k.IgnoreEndBlanks {
				pos = len(s) - len(strings.TrimLeft(s[pos:], " \t"))
			}
			end = pos + charOffset(s[pos:], k.EndChar)
		} else if sep == "" {
			end = len(s) - len(skipFields(s[pos:], 1))
		} else if i := strings.Index(s[pos:], sep); i >= 0 {
			end = pos + i
		}
	}
	if start >= end {
		return ""
	}
	part := s[start:end]
	if k.IgnoreLeadingBlanks {
		part = strings.TrimLeft(part, " \t")
	}
	if k.StartChar > 1 {
		part = part[charOffset(part, k.StartChar-1):]
	}
	return part
}

// Keep digits as slices of the input. Comparing normalized decimal strings
// avoids rounding distinct large integers together under sort -nu.
type decimal struct {
	sign, unit      int
	whole, fraction string
}

func digits(s string) (string, string) {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i], s[i:]
}

func numericPrefix(s string, human bool) decimal {
	s, negative := strings.CutPrefix(strings.TrimLeft(s, " \t"), "-")
	var d decimal
	d.whole, s = digits(s)
	d.whole = strings.TrimLeft(d.whole, "0")
	if strings.HasPrefix(s, ".") {
		d.fraction, s = digits(s[1:])
		d.fraction = strings.TrimRight(d.fraction, "0")
	}
	if d.whole == "" && d.fraction == "" {
		return d
	}
	d.sign = 1
	if negative {
		d.sign = -1
	}
	if human && len(s) > 0 {
		d.unit = strings.IndexByte("KMGTPEZYRQ", s[0]) + 1
		if s[0] == 'k' {
			d.unit = 1
		}
	}
	return d
}

func (d decimal) compare(other decimal) int {
	if d.sign != other.sign {
		return cmp.Compare(d.sign, other.sign)
	}
	return d.sign * cmp.Or(cmp.Compare(d.unit, other.unit),
		cmp.Compare(len(d.whole), len(other.whole)),
		strings.Compare(d.whole, other.whole),
		strings.Compare(d.fraction, other.fraction))
}

func (k SortKey) compare(a, b, sep string) int {
	a, b = k.extract(a, sep), k.extract(b, sep)
	if k.Reverse {
		a, b = b, a
	}
	if k.Version {
		return versionCompare(a, b)
	}
	if k.Numeric || k.HumanNumeric {
		return numericPrefix(a, k.HumanNumeric).compare(numericPrefix(b, k.HumanNumeric))
	}
	if k.IgnoreCase {
		a, b = strings.ToUpper(a), strings.ToUpper(b)
	}
	return strings.Compare(a, b)
}

// Resolve per-key defaults once so sorting and checking use identical rules.
func (opts SortOptions) comparator() func(string, string) int {
	global := SortKey{
		Version: opts.Version, Reverse: opts.Reverse, IgnoreCase: opts.IgnoreCase,
		Numeric: opts.Numeric, HumanNumeric: opts.HumanNumeric,
		IgnoreLeadingBlanks: opts.IgnoreLeadingBlanks, IgnoreEndBlanks: opts.IgnoreLeadingBlanks,
	}
	keys := slices.Clone(opts.Keys)
	if len(keys) == 0 {
		keys = []SortKey{global}
	}
	for i, k := range keys {
		if !k.IgnoreLeadingBlanks && !k.IgnoreEndBlanks && !k.IgnoreCase && !k.Numeric && !k.HumanNumeric && !k.Version && !k.Reverse {
			keys[i] = global
			keys[i].StartField, keys[i].EndField = k.StartField, k.EndField
			keys[i].StartChar, keys[i].EndChar = k.StartChar, k.EndChar
		}
	}
	return func(a, b string) int {
		for _, k := range keys {
			if c := k.compare(a, b, opts.Separator); c != 0 {
				return c
			}
		}
		if opts.Stable || opts.Unique {
			return 0
		}
		if opts.Reverse {
			return strings.Compare(b, a)
		}
		return strings.Compare(a, b)
	}
}

// SortLines returns a sorted copy. Unless Stable or Unique is set, ties
// are resolved using the whole record in byte order.
func SortLines(lines []string, opts SortOptions) []string {
	return SortInPlace(slices.Clone(lines), opts)
}

// SortInPlace reuses a private input buffer and returns the surviving records.
func SortInPlace(lines []string, opts SortOptions) []string {
	compare := opts.comparator()
	slices.SortStableFunc(lines, compare)
	if opts.Unique {
		lines = slices.CompactFunc(lines, func(a, b string) bool { return compare(a, b) == 0 })
	}
	return lines
}

// Sort processes one input, spilling sorted runs when MemoryLimit is positive.
func Sort(ctx context.Context, dst io.Writer, src io.Reader, opts SortOptions) error {
	return SortFrom(ctx, dst, opts, func(add func(io.Reader) error) error { return add(src) })
}

// CheckSort returns the 1-based position of the first out-of-order record,
// or zero if sorted. Unique also rejects equal keys. Only adjacent records
// need to be retained.
func CheckSort(ctx context.Context, src io.Reader, opts SortOptions) (int64, error) {
	compare := opts.comparator()
	br := bufio.NewReaderSize(reader{ctx, src}, chunkSize)
	term := recordTerm(opts.ZeroTerminated)
	var prev string
	for n := int64(1); ; n++ {
		line, err := br.ReadString(term)
		if err != nil && err != io.EOF {
			return 0, err
		}
		if len(line) > 0 {
			line = strings.TrimSuffix(line, string(term))
			if n > 1 {
				if c := compare(prev, line); c > 0 || c == 0 && opts.Unique {
					return n, nil
				}
			}
			prev = line
		}
		if err == io.EOF {
			return 0, nil
		}
	}
}
