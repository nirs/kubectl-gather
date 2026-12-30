// SPDX-FileCopyrightText: The kubectl-gather authors
// SPDX-License-Identifier: Apache-2.0

//go:build unix

package gather

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
)

func TestRemoteCommandGather(t *testing.T) {
	bin := t.TempDir()
	const kubectl = `#!/bin/sh
echo partial
echo "ceph: cluster unavailable" >&2
exit 7
`
	if err := os.WriteFile(filepath.Join(bin, "kubectl"), []byte(kubectl), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	pod := &corev1.Pod{}
	pod.Spec.Containers = []corev1.Container{{Name: "tools"}}
	dir := t.TempDir()
	c := NewRemoteCommand(pod, &Options{}, zap.NewNop().Sugar(), dir)

	err := c.Gather(t.Context(), "ceph", "status")
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 7 {
		t.Fatalf("Gather() = %v, want exit code 7", err)
	}
	if !strings.Contains(err.Error(), "ceph: cluster unavailable") {
		t.Errorf("missing kubectl stderr in error: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, c.Filename("ceph", "status")))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "partial\n" {
		t.Errorf("gathered %q, want only stdout", data)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := c.Gather(ctx, "ceph", "status"); err != context.Canceled {
		t.Errorf("Gather() = %v, want context.Canceled", err)
	}
}
