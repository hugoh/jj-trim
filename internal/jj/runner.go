// Package jj wraps invocations of the jj CLI as a real subprocess.
package jj

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"time"
)

// Runner executes jj commands. Implementations must treat a non-zero exit
// as an error, not as data to inspect.
type Runner interface {
	// Run executes jj with the given args and returns captured stdout.
	Run(ctx context.Context, args ...string) (stdout string, err error)
	// Stream executes jj with the given args, piping stdout straight to w.
	Stream(ctx context.Context, w io.Writer, args ...string) error
}

// ExecRunner is a Runner backed by exec.CommandContext against the real jj
// binary on PATH.
type ExecRunner struct {
	// Repository, if non-empty, is passed as jj's own `-R` flag on every
	// invocation, so jj-trim can operate on a repo outside the process's
	// cwd. Empty means jj's own default: search ancestors of cwd.
	Repository string
}

var _ Runner = ExecRunner{}

const cancelWaitDelay = 2 * time.Second

// Run implements Runner by executing the real jj binary and capturing its
// stdout. Color is off even if the user's config has ui.color=always, since
// the output is parsed.
func (r ExecRunner) Run(ctx context.Context, args ...string) (string, error) {
	var stdout bytes.Buffer

	if err := r.run(ctx, []string{"--color=never"}, args, &stdout); err != nil {
		return "", err
	}

	return stdout.String(), nil
}

// Stream implements Runner by executing the real jj binary and piping its
// stdout straight to w.
func (r ExecRunner) Stream(ctx context.Context, w io.Writer, args ...string) error {
	return r.run(ctx, nil, args, w)
}

// ExecError is a jj command that failed.
type ExecError struct {
	Args   []string
	Err    error
	Stderr string
}

func (e *ExecError) Error() string {
	return fmt.Sprintf("jj %v: %v: %s", e.Args, e.Err, e.Stderr)
}

func (e *ExecError) Unwrap() error { return e.Err }

// run is Run/Stream's shared implementation, differing only in the global
// flags and in where stdout is directed.
func (r ExecRunner) run(
	ctx context.Context, globals, args []string, stdout io.Writer,
) error {
	var stderr bytes.Buffer

	//nolint:gosec // args are internally constructed by internal/jj's typed methods, never raw user/shell input
	cmd := exec.CommandContext(ctx, "jj", r.withRepository(slices.Concat(globals, args))...)
	cmd.Stdout = stdout
	cmd.Stderr = &stderr
	// Don't wait forever on what a canceled jj leaves behind, e.g. a git push.
	cmd.WaitDelay = cancelWaitDelay

	if err := cmd.Run(); err != nil {
		return &ExecError{Args: args, Err: err, Stderr: stderr.String()}
	}

	return nil
}

// withRepository prepends `-R <path>` when Repository is set.
func (r ExecRunner) withRepository(args []string) []string {
	if r.Repository == "" {
		return args
	}

	return append([]string{"-R", r.Repository}, args...)
}
