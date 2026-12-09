//go:build e2e

package e2e

import (
	"context"
	"errors"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/rand"
	"k8s.io/apimachinery/pkg/util/wait"

	"github.com/nirs/kubectl-gather/e2e/clusters"
	"github.com/nirs/kubectl-gather/e2e/test"
	"github.com/nirs/kubectl-gather/pkg/gather"
)

func TestAgentPodCleanup(dt *testing.T) {
	t := test.WithLog(dt)
	client, err := newClientset(clusters.C1)
	if err != nil {
		t.Fatal(err)
	}

	// Deleting a running agent must work after its context is canceled:
	// Delete uses its own context rather than the canceled agent context.
	dt.Run("cancel-after-running", func(dt *testing.T) {
		t := test.WithLog(dt)
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		t.Cleanup(cancel)

		agentCtx, cancel := context.WithCancel(ctx)
		defer cancel()

		agent := gather.NewAgentPod("cleanup-cancel-"+rand.String(8), client, t.Log)
		if err := agent.Create(agentCtx); err != nil {
			t.Fatal(err)
		}

		if err := agent.WaitUntilRunning(agentCtx); err != nil {
			t.Errorf("WaitUntilRunning() = %v, want nil before cancellation", err)
		}

		cancel()
		agent.Delete()
		waitForAgentDeletion(ctx, t, agent)
	})

	// Cancellation must interrupt the readiness wait and still allow cleanup
	// of the pending agent.
	dt.Run("cancel-while-waiting", func(dt *testing.T) {
		t := test.WithLog(dt)
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		t.Cleanup(cancel)

		agent := gather.NewAgentPod("cleanup-wait-cancel-"+rand.String(8), client, t.Log)
		// Keep the pod pending so readiness cannot race cancellation.
		agent.Pod.Spec.SchedulingGates = []corev1.PodSchedulingGate{{Name: "gather.test/cleanup"}}
		if err := agent.Create(ctx); err != nil {
			t.Fatal(err)
		}

		agentCtx, cancel := context.WithCancel(ctx)
		defer cancel()

		// Give the readiness watch time to start before canceling.
		timer := time.AfterFunc(200*time.Millisecond, cancel)
		defer timer.Stop()

		done := make(chan error, 1)
		go func() { done <- agent.WaitUntilRunning(agentCtx) }()

		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("WaitUntilRunning() = %v, want context.Canceled", err)
			}
		case <-time.After(3 * time.Second):
			t.Errorf("WaitUntilRunning did not return within 3s")
		}

		agent.Delete()
		waitForAgentDeletion(ctx, t, agent)
	})

	// A caller's readiness deadline must take precedence over the agent's
	// startup timeout and still allow cleanup of the pending agent.
	dt.Run("deadline", func(dt *testing.T) {
		t := test.WithLog(dt)
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		t.Cleanup(cancel)

		agent := gather.NewAgentPod("cleanup-deadline-"+rand.String(8), client, t.Log)
		// Keep the pod pending so readiness cannot beat the deadline.
		agent.Pod.Spec.SchedulingGates = []corev1.PodSchedulingGate{{Name: "gather.test/cleanup"}}
		if err := agent.Create(ctx); err != nil {
			t.Fatal(err)
		}

		agentCtx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
		defer cancel()

		done := make(chan error, 1)
		go func() { done <- agent.WaitUntilRunning(agentCtx) }()

		select {
		case err := <-done:
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("WaitUntilRunning() = %v, want context.DeadlineExceeded", err)
			}
		case <-time.After(3 * time.Second):
			t.Errorf("WaitUntilRunning did not return within 3s")
		}

		agent.Delete()
		waitForAgentDeletion(ctx, t, agent)
	})
}

func waitForAgentDeletion(ctx context.Context, t *test.T, agent *gather.AgentPod) {
	t.Helper()
	pods := agent.Client.CoreV1().Pods(agent.Pod.Namespace)
	err := wait.PollUntilContextCancel(
		ctx,
		500*time.Millisecond,
		true,
		func(ctx context.Context) (bool, error) {
			_, err := pods.Get(ctx, agent.Pod.Name, metav1.GetOptions{})
			if apierrors.IsNotFound(err) {
				return true, nil
			}
			return false, err
		},
	)
	if err != nil {
		t.Fatalf("waiting for agent pod %q to be removed: %v", agent, err)
	}
}
