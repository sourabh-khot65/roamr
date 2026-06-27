// Package sys is the one place, besides the providers themselves, that runs OS
// commands. Providers depend on the Runner interface rather than os/exec
// directly, so their orchestration (which command, in which order, with what
// fallback) can be tested with a fake instead of spawning real processes.
package sys

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
)

// Runner runs an external command and returns its stdout. On a non-zero exit the
// returned error wraps the command's stderr, so callers that parse stdout on
// success still get a useful diagnostic on failure.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

// Exec is the production Runner, backed by os/exec.
type Exec struct{}

func (Exec) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, name, args...).Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return out, fmt.Errorf("%s: %s: %w", name, bytes.TrimSpace(ee.Stderr), err)
	}
	return out, err
}
