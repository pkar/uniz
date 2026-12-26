package uniz

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/pkar/uniz/internal/cli"
	"github.com/pkar/uniz/internal/pathutil"
	"github.com/pkar/uniz/internal/runenv"
)

// Runner errors can be inspected with errors.Is.
var (
	ErrOutputLimit   = errors.New("output limit exceeded")
	ErrCommandDenied = runenv.ErrDenied
	ErrRestrictedFS  = runenv.ErrRestricted
)

// StageResult records the outcome of one command in input order.
type StageResult struct {
	Code int
	Err  error
}

// Pipeline connects built-ins with io.Pipe. Pipefail selects the rightmost
// failing stage. Otherwise the last command determines the exit status.
func (r *Runner) Pipeline(ctx context.Context, stages ...[]string) error {
	_, err := r.PipelineResults(ctx, stages...)
	return err
}

// PipelineResults returns every stage's status, including upstream errors
// ignored by default. Cancellation closes internal pipes but cannot interrupt
// an arbitrary caller-provided blocking reader or writer.
func (r *Runner) PipelineResults(ctx context.Context, stages ...[]string) ([]StageResult, error) {
	if len(stages) == 0 {
		return nil, &UsageError{Message: "empty pipeline"}
	}
	c := r.config
	if c.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.Timeout)
		defer cancel()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.Root != nil {
		if c.FS != nil {
			return nil, errors.New("Root and FS cannot be combined")
		}
		c.FS = c.Root.FS()
	}
	if c.Dir != "" {
		if c.FS != nil {
			return nil, errors.New("Dir cannot be combined with Root or FS")
		}
		dir := c.Dir
		if !filepath.IsAbs(dir) {
			cwd, err := os.Getwd()
			if err != nil {
				return nil, err
			}
			dir = pathutil.From(cwd, dir)
		}
		st, err := os.Stat(dir)
		if err != nil {
			return nil, err
		}
		if !st.IsDir() {
			return nil, &fs.PathError{Op: "chdir", Path: dir, Err: ErrNotDirectory}
		}
		c.Dir = dir
	}
	ctx = runenv.With(ctx, runenv.Settings{Dir: c.Dir, FS: c.FS, Env: c.Env, Allow: c.AllowCommands})
	for _, args := range stages {
		if err := cli.CheckCommand(ctx, args); err != nil {
			return nil, err
		}
	}
	if c.Stdin == nil {
		c.Stdin = strings.NewReader("")
	}
	if c.Stdout == nil {
		c.Stdout = io.Discard
	}
	if c.Stderr == nil {
		c.Stderr = io.Discard
	}
	if c.Version == "" {
		c.Version = "dev"
	}
	if c.MaxOutputBytes > 0 || len(stages) > 1 {
		budget := &outputBudget{left: c.MaxOutputBytes}
		if c.MaxOutputBytes > 0 {
			ctx, budget.cancel = context.WithCancelCause(ctx)
			defer budget.cancel(nil)
		}
		// Serialize stderr from concurrent stages. Keep direct file handles
		// visible for same-file and terminal checks when no cap was requested.
		c.Stderr = budget.writer(c.Stderr)
		if _, file := c.Stdout.(*os.File); !file || budget.cancel != nil {
			c.Stdout = budget.writer(c.Stdout)
		}
	}
	results := make([]StageResult, len(stages))
	run := func(ctx context.Context, i int, in io.Reader, out io.Writer) {
		err := cli.Run(ctx, stages[i], in, out, c.Stderr, c.Version)
		results[i] = StageResult{ExitCode(err), err}
	}
	if len(stages) == 1 {
		run(ctx, 0, c.Stdin, c.Stdout)
		if context.Cause(ctx) == ErrOutputLimit {
			return results, ErrOutputLimit
		}
		return results, results[0].Err
	}
	readers := make([]*io.PipeReader, len(stages)-1)
	writers := make([]*io.PipeWriter, len(readers))
	for i := range readers {
		readers[i], writers[i] = io.Pipe()
	}
	// Link cancellation in reverse. When a consumer exits early, even an
	// idle producer (tail -f, watch) must wake up without another write.
	var wg sync.WaitGroup
	downstream := ctx
	for i := len(stages) - 1; i >= 0; i-- {
		stageCtx, cancel := context.WithCancel(downstream)
		downstream = stageCtx
		wg.Go(func() {
			defer cancel()
			in, out := c.Stdin, c.Stdout
			if i > 0 {
				reader := readers[i-1]
				in = reader
				stop := context.AfterFunc(stageCtx, func() {
					reader.CloseWithError(stageCtx.Err())
				})
				defer stop()
				defer reader.Close()
			}
			if i < len(writers) {
				out = writers[i]
				defer writers[i].Close()
			}
			run(stageCtx, i, in, out)
		})
	}
	wg.Wait()
	if context.Cause(ctx) == ErrOutputLimit {
		return results, ErrOutputLimit
	}
	if err := ctx.Err(); err != nil {
		return results, err
	}
	for i := len(results) - 1; i >= 0; i-- {
		err := results[i].Err
		if errors.Is(err, ErrOutputLimit) || c.Pipefail && err != nil {
			return results, err
		}
	}
	return results, results[len(results)-1].Err
}

type outputBudget struct {
	mu     sync.Mutex
	left   int64
	cancel context.CancelCauseFunc
}
type budgetWriter struct {
	budget *outputBudget
	dst    io.Writer
}

func (b *outputBudget) writer(w io.Writer) io.Writer { return budgetWriter{b, w} }
func (w budgetWriter) UnwrapWriter() io.Writer       { return w.dst }
func (w budgetWriter) Write(p []byte) (int, error) {
	b := w.budget
	b.mu.Lock()
	defer b.mu.Unlock()
	excess := b.cancel != nil && int64(len(p)) > b.left
	if excess {
		p = p[:b.left]
	}
	n, err := w.dst.Write(p)
	if b.cancel != nil {
		b.left -= int64(n)
	}
	if err == nil && excess {
		b.cancel(ErrOutputLimit)
		err = ErrOutputLimit
	}
	return n, err
}
