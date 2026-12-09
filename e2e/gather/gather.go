// Package gather runs the kubectl-gather binary for end-to-end tests.
package gather

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/nirs/kubectl-gather/e2e/logging"
	"github.com/nirs/kubectl-gather/e2e/test"
)

// Executable is the path to kubectl-gather from the e2e test directory.
const Executable = "../kubectl-gather"

// The slowest single-gather test took 10.66s in CI. Allow 3x that,
// rounded up to a minute, independently of the product timeout.
const gatherTimeout = time.Minute

// Run runs kubectl-gather and logs its output to the test log.
//
// Always uses JSON logs, so the level and logger name from kubectl-gather are
// kept in the message without nesting another timestamp and level.
func Run(t *test.T, args ...string) error {
	args = append(args, "--log-format", "json")
	ctx, cancel := context.WithTimeout(t.Context(), gatherTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, Executable, args...)
	cmd.WaitDelay = time.Second
	t.Debugf("Running %s", cmd)

	logger := logging.NewJSONLogger(t.Log)
	defer logger.Flush()
	cmd.Stderr = logger

	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	return nil
}

// Process is a kubectl-gather command started by a test.
type Process struct {
	cmd    *exec.Cmd
	ctx    context.Context
	stderr bytes.Buffer

	// wait runs cmd.Wait only once and shares its result with cleanup,
	// which can run while Wait's goroutine is still waiting.
	wait func() error
}

func newProcess(cmd *exec.Cmd, ctx context.Context) *Process {
	return &Process{
		cmd:  cmd,
		ctx:  ctx,
		wait: sync.OnceValue(cmd.Wait),
	}
}

// Start starts kubectl-gather and captures stderr alongside the test log.
// The caller must wait for the command before reading stderr.
func Start(t *test.T, args ...string) (*Process, error) {
	args = append(args, "--log-format", "json")
	ctx, cancel := context.WithTimeout(t.Context(), gatherTimeout)
	t.Cleanup(cancel)

	cmd := exec.CommandContext(ctx, Executable, args...)
	cmd.WaitDelay = time.Second

	proc := newProcess(cmd, ctx)

	logger := logging.NewJSONLogger(t.Log)
	t.Cleanup(logger.Flush)
	cmd.Stderr = io.MultiWriter(&proc.stderr, logger)

	t.Debugf("Starting %s", cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	// Kill the command if still running and ensure it is reaped.
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = proc.wait()
	})

	return proc, nil
}

// Context returns the process's test harness context.
func (p *Process) Context() context.Context {
	return p.ctx
}

// Signal sends a signal to kubectl-gather, failing the test if delivery fails.
func (p *Process) Signal(t *test.T, sig os.Signal) {
	t.Helper()
	if err := p.cmd.Process.Signal(sig); err != nil {
		t.Fatalf("Send %v to kubectl-gather: %v", sig, err)
	}
}

// Wait leaves the exit status for the test to check. On timeout it fails the
// test and leaves the running command and its waiter to cleanup.
func (p *Process) Wait(t *test.T, timeout time.Duration) {
	t.Helper()

	start := time.Now()
	err, ok := p.waitWithTimeout(timeout)
	if !ok {
		t.Fatalf("kubectl-gather did not exit within %s", timeout)
	}
	t.Debugf("kubectl-gather exited after %s", time.Since(start).Round(time.Millisecond))

	if err := p.ctx.Err(); err != nil {
		t.Fatalf("Gather test timeout: %v", err)
	}
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("Wait for kubectl-gather: %v", err)
	}
}

func (p *Process) waitWithTimeout(timeout time.Duration) (error, bool) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	// Buffer the result so the waiter can finish even after a timeout.
	done := make(chan error, 1)
	go func() { done <- p.wait() }()

	select {
	case err := <-done:
		return err, true
	case <-timer.C:
		return nil, false
	}
}

// Stderr returns the captured stderr after Wait.
func (p *Process) Stderr() string {
	return p.stderr.String()
}

// ExitCode returns the command's exit code after Wait.
func (p *Process) ExitCode() int {
	return p.cmd.ProcessState.ExitCode()
}
