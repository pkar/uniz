package text

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// DecimalSeqOptions uses decimal strings to avoid cumulative rounding errors.
type DecimalSeqOptions struct {
	First, Step, Last string
	Separator         string
	EqualWidth        bool
	Format            string
}

var decimalInput = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE]([+-]?[0-9]+))?$`)
var sequenceFormat = regexp.MustCompile(`^(?:[^%]|%%)*%[-+ #0]*[0-9]{0,5}(?:\.[0-9]{0,5})?[feEgG](?:[^%]|%%)*$`)

func parseDecimal(s string) (*big.Rat, int, error) {
	m := decimalInput.FindStringSubmatch(s)
	if m == nil {
		return nil, 0, fmt.Errorf("invalid decimal %q", s)
	}
	exponent := 0
	if m[1] != "" {
		n, err := strconv.Atoi(m[1])
		if err != nil || n < -10000 || n > 10000 {
			return nil, 0, errors.New("exponent out of range")
		}
		exponent = n
	}
	sig, _, _ := strings.Cut(strings.ToLower(s), "e")
	_, frac, _ := strings.Cut(sig, ".")
	v, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, 0, fmt.Errorf("invalid decimal %q", s)
	}
	return v, max(0, len(frac)-exponent), nil
}

var ErrSequence = errors.New("invalid sequence")

// DecimalSeq keeps arithmetic exact and applies floating-point conversion
// only for a caller-specified printf format.
func DecimalSeq(ctx context.Context, dst io.Writer, o DecimalSeqOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if o.Format != "" && (o.EqualWidth || !sequenceFormat.MatchString(o.Format)) {
		return fmt.Errorf("%w: expected one floating conversion without -w", ErrSequence)
	}
	if o.First == "" {
		o.First = "1"
	}
	if o.Step == "" {
		o.Step = "1"
	}
	v, p, err := parseDecimal(o.First)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSequence, err)
	}
	step, q, err := parseDecimal(o.Step)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSequence, err)
	}
	last, _, err := parseDecimal(o.Last)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSequence, err)
	}
	if step.Sign() == 0 {
		return ErrZeroStep
	}
	precision := max(p, q)
	width := 0
	if o.EqualWidth {
		width = max(len(v.FloatString(precision)), len(last.FloatString(precision)))
	}
	w := bufio.NewWriterSize(writer{ctx, dst}, chunkSize)
	first := true
	for ; v.Cmp(last)*step.Sign() <= 0; v.Add(v, step) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !first {
			if _, err := w.WriteString(o.Separator); err != nil {
				return err
			}
		}
		first = false
		var value string
		if o.Format != "" {
			n, _ := v.Float64()
			value = fmt.Sprintf(o.Format, n)
		} else {
			value = v.FloatString(precision)
			if len(value) < width {
				zeros := strings.Repeat("0", width-len(value))
				if value[0] == '-' {
					value = "-" + zeros + value[1:]
				} else {
					value = zeros + value
				}
			}
		}
		if _, err := w.WriteString(value); err != nil {
			return err
		}
	}
	if !first {
		if err := w.WriteByte('\n'); err != nil {
			return err
		}
	}
	return w.Flush()
}
