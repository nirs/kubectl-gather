//go:build e2e

package e2e

import (
	"context"
	"strings"
	"sync"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/nirs/kubectl-gather/e2e/clusters"
	"github.com/nirs/kubectl-gather/e2e/test"
)

// cleanupMustGatherNamespaces removes any openshift-must-gather-* namespaces
// left behind by oc adm must-gather, which does not clean up on signal.
// Cleans up all contexts in parallel and waits for the namespaces to be
// fully deleted.
func cleanupMustGatherNamespaces(t *test.T) {
	t.Helper()
	// t.Context() is cancelled before cleanup starts. Give all clusters
	// one shared minute to delete the namespaces and wait for removal.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), time.Minute)
	defer cancel()

	var wg sync.WaitGroup
	for _, cluster := range clusters.Names {
		wg.Add(1)
		go func() {
			defer wg.Done()
			deleteMustGatherNamespacesFromCluster(ctx, t, cluster)
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		t.Log.Warnf("Must-gather namespace cleanup: %v", err)
	}
}

func deleteMustGatherNamespacesFromCluster(ctx context.Context, t *test.T, clusterContext string) {
	t.Helper()
	client, err := newClientset(clusterContext)
	if err != nil {
		t.Log.Warnf("Failed to create cleanup client for %q: %s", clusterContext, err)
		return
	}

	deleting, err := mustGatherNamespaces(ctx, client)
	if err != nil {
		t.Log.Warnf("Failed to list namespaces on %q: %s", clusterContext, err)
		return
	}
	for name := range deleting {
		err := client.CoreV1().Namespaces().Delete(ctx, name, metav1.DeleteOptions{})
		if err != nil {
			t.Log.Warnf("Failed to delete namespace %q on %q: %s", name, clusterContext, err)
			delete(deleting, name)
			continue
		}
		t.Debugf("Deleting leftover namespace %q on %q", name, clusterContext)
	}

	for len(deleting) > 0 {
		select {
		case <-ctx.Done():
			t.Log.Warnf("Still waiting for namespaces %v on %q", deleting, clusterContext)
			return
		case <-time.After(time.Second):
		}

		remaining, err := mustGatherNamespaces(ctx, client)
		if err != nil {
			t.Log.Warnf("Failed to list namespaces on %q: %s", clusterContext, err)
			return
		}
		for name := range deleting {
			if _, ok := remaining[name]; !ok {
				t.Debugf("Namespace %q on %q was deleted", name, clusterContext)
				delete(deleting, name)
			}
		}
	}
}

func mustGatherNamespaces(
	ctx context.Context,
	client *kubernetes.Clientset,
) (map[string]struct{}, error) {
	namespaces, err := client.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	names := make(map[string]struct{})
	for _, ns := range namespaces.Items {
		if strings.HasPrefix(ns.Name, "openshift-must-gather-") {
			names[ns.Name] = struct{}{}
		}
	}
	return names, nil
}
