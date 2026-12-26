package uniz

import (
	"context"
	"strconv"
	"time"
)

// XargsOptions configures Runner.Xargs. Zero values use a single job and
// a 128 KiB argument budget. With Jobs > 1 output order may vary.
type XargsOptions struct {
	Null, NoRunIfEmpty, Verbose bool
	MaxArgs, MaxLines, MaxBytes int
	Jobs                        int
	Replace                     string
}

// Xargs streams input from the runner into batches. An empty program uses
// built-in echo. A nonempty program contains its name and initial arguments.
func (r *Runner) Xargs(ctx context.Context, program []string, opts XargsOptions) error {
	args := []string{"xargs"}
	if opts.Null {
		args = append(args, "-0")
	}
	if opts.NoRunIfEmpty {
		args = append(args, "-r")
	}
	if opts.Verbose {
		args = append(args, "-t")
	}
	for _, flag := range []struct {
		name  string
		value int
	}{
		{"-n", opts.MaxArgs}, {"-L", opts.MaxLines}, {"-s", opts.MaxBytes}, {"-P", opts.Jobs},
	} {
		if flag.value != 0 {
			args = append(args, flag.name+strconv.Itoa(flag.value))
		}
	}
	if opts.Replace != "" {
		args = append(args, "-I"+opts.Replace)
	}
	args = append(args, "--")
	return r.Run(ctx, append(args, program...))
}

// TimeoutOptions controls Runner.Timeout. Signal defaults to TERM. Setting
// KillAfter adds a grace period before sending KILL. PreserveStatus returns
// the program's own status even when the deadline expired.
type TimeoutOptions struct {
	Signal         string
	KillAfter      time.Duration
	PreserveStatus bool
}

// Timeout runs a program with a time limit. A zero duration disables that
// limit. Context cancellation still kills the child immediately.
func (r *Runner) Timeout(ctx context.Context, limit time.Duration, program []string, opts TimeoutOptions) error {
	args := []string{"timeout"}
	seconds := func(d time.Duration) string { return strconv.FormatFloat(d.Seconds(), 'f', -1, 64) }
	if opts.Signal != "" {
		args = append(args, "-s"+opts.Signal)
	}
	if opts.PreserveStatus {
		args = append(args, "--preserve-status")
	}
	if opts.KillAfter != 0 {
		args = append(args, "-k"+seconds(opts.KillAfter))
	}
	args = append(args, "--", seconds(limit))
	return r.Run(ctx, append(args, program...))
}
