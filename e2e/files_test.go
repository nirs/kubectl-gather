//go:build e2e

package e2e

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"

	"github.com/nirs/kubectl-gather/e2e/clusters"
	"github.com/nirs/kubectl-gather/e2e/logging"
	"github.com/nirs/kubectl-gather/e2e/test"
	"github.com/nirs/kubectl-gather/pkg/gather"
)

func TestRemoteDirectory(dt *testing.T) {
	t := test.WithLog(dt)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	client, err := newClientset(clusters.C1)
	if err != nil {
		t.Fatal(err)
	}
	pods, err := client.CoreV1().Pods("test-common").List(ctx, metav1.ListOptions{
		LabelSelector: "app=busybox",
		FieldSelector: "status.phase=Running",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(pods.Items) == 0 {
		t.Fatal("no running busybox pods found in test-common namespace")
	}
	pod := &pods.Items[0]
	opts := gather.Options{Context: clusters.C1}

	dt.Run("copy", func(dt *testing.T) {
		t := test.WithLog(dt)
		remote := remoteTempDir(ctx, t, pod)
		const script = `mkdir -p "$1/sub" &&
			printf 'hello\n' > "$1/file1.txt" &&
			printf 'world\n' > "$1/sub/file2.txt"`
		if _, err := execInCopyPod(ctx, pod, "sh", "-c", script, "sh", remote); err != nil {
			t.Fatalf("failed to create remote files: %s", err)
		}

		dst := t.TempDir()
		rd := gather.NewRemoteDirectory(pod, &opts, t.Log)
		if err := rd.Gather(ctx, remote, dst); err != nil {
			t.Fatal(err)
		}

		assertFileContent(t, filepath.Join(dst, "file1.txt"), "hello\n")
		assertFileContent(t, filepath.Join(dst, "sub", "file2.txt"), "world\n")
	})

	dt.Run("cancel", func(dt *testing.T) {
		t := test.WithLog(dt)
		remote := remoteTempDir(ctx, t, pod)
		const (
			name  = "sparse-file"
			magic = 'x'
		)
		const script = `printf '%s' "$2" > "$1" && truncate -s 1G "$1"`
		if _, err := execInCopyPod(
			ctx,
			pod,
			"sh",
			"-c",
			script,
			"sh",
			remote+"/"+name,
			string(magic),
		); err != nil {
			t.Fatalf("failed to create sparse file: %s", err)
		}

		dst := t.TempDir()
		rd := gather.NewRemoteDirectory(pod, &opts, t.Log)
		copyCtx, cancel := context.WithCancel(ctx)
		defer cancel()

		done := make(chan error, 1)
		t.Debugf("Starting gather from %q to %q", remote, dst)
		go func() { done <- rd.Gather(copyCtx, remote, dst) }()

		path := filepath.Join(dst, name)
		waitForCopyStart(ctx, t, path, magic, done)
		t.Debugf("Canceling gather after reading marker byte from %q", path)
		cancel()

		select {
		case err := <-done:
			t.Debugf("Gather completed: %v", err)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("Gather() = %v, want context.Canceled", err)
			}
		case <-ctx.Done():
			t.Fatalf("timed out waiting for the canceled copy: %s", ctx.Err())
		}
	})
}

// waitForCopyStart checks for a known first byte rather than the file size,
// which tar may set before writing any data.
func waitForCopyStart(ctx context.Context, t *test.T, path string, magic byte, done <-chan error) {
	t.Helper()
	err := wait.PollUntilContextCancel(
		ctx,
		20*time.Millisecond,
		true,
		func(context.Context) (bool, error) {
			select {
			case err := <-done:
				if err != nil {
					return false, fmt.Errorf("copy failed before cancellation: %w", err)
				}
				return false, errors.New("copy finished before cancellation")
			default:
			}

			f, err := os.Open(path)
			if errors.Is(err, os.ErrNotExist) {
				return false, nil
			}
			if err != nil {
				return false, err
			}
			defer f.Close()

			var first [1]byte
			_, err = io.ReadFull(f, first[:])
			if errors.Is(err, io.EOF) {
				return false, nil
			}
			return err == nil && first[0] == magic, err
		},
	)
	if err != nil {
		t.Fatalf("waiting for the first byte of %q: %v", path, err)
	}
}

func remoteTempDir(ctx context.Context, t *test.T, pod *corev1.Pod) string {
	t.Helper()
	out, err := execInCopyPod(ctx, pod, "mktemp", "-d", "/tmp/gather-copy.XXXXXX")
	if err != nil {
		t.Fatalf("failed to create remote directory: %s", err)
	}
	dir := strings.TrimSpace(string(out))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), time.Minute)
		defer cancel()
		if _, err := execInCopyPod(ctx, pod, "rm", "-rf", dir); err != nil {
			t.Log.Warnf("failed to remove remote directory %q: %s", dir, err)
		}
	})
	return dir
}

func execInCopyPod(ctx context.Context, pod *corev1.Pod, command ...string) ([]byte, error) {
	args := []string{"exec", pod.Name, "--context", clusters.C1, "--namespace", pod.Namespace,
		"--container", pod.Spec.Containers[0].Name, "--"}
	out, err := exec.CommandContext(ctx, "kubectl", append(args, command...)...).Output()
	return out, logging.WithStderr(err, logging.Stderr(err))
}

func assertFileContent(t *test.T, path string, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != want {
		t.Errorf("content of %q = %q, want %q", path, data, want)
	}
}
