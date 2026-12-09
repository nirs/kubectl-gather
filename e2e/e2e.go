//go:build e2e

package e2e

import (
	"os"
	"os/exec"
	"path/filepath"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/nirs/kubectl-gather/e2e/gather"
	"github.com/nirs/kubectl-gather/e2e/logging"
	"github.com/nirs/kubectl-gather/e2e/test"
)

// mustGatherVersion returns the version of the gathered data, as written by
// kubectl-gather --must-gather-version.
func mustGatherVersion() ([]byte, error) {
	out, err := exec.Command(gather.Executable, "--must-gather-version").Output()
	return out, logging.WithStderr(err, logging.Stderr(err))
}

// exportKubeconfig returns the kubeconfig for name.
//
// Never log the returned data; it contains credentials.
func exportKubeconfig(name string) ([]byte, error) {
	out, err := exec.Command(
		"kubectl", "config", "view",
		"--minify",
		"--flatten",
		"--context", name,
	).Output()
	return out, logging.WithStderr(err, logging.Stderr(err))
}

// findDataRoot finds the image digest directory in a remote gather cluster
// output. The directory name format depends on the oc version:
//   - "quay-io-nirsof-gather-sha256-..." (OpenShift)
//   - "sha256-..." (kind)
//
// The directory is verified by checking that it contains a version file
// matching the output of kubectl-gather --must-gather-version.
func findDataRoot(t *test.T, clusterDir string) string {
	t.Helper()

	pattern := filepath.Join(clusterDir, "*sha256-*", "version")
	matches, _ := filepath.Glob(pattern)
	if len(matches) == 0 {
		t.Fatalf("no data root matching %q", pattern)
	}
	if len(matches) > 1 {
		t.Fatalf("multiple data roots matching %q: %q", pattern, matches)
	}

	version, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}

	expected, err := mustGatherVersion()
	if err != nil {
		t.Fatalf("kubectl-gather --must-gather-version failed: %s", err)
	}

	if string(version) != string(expected) {
		t.Fatalf("version mismatch: got %q, want %q", version, expected)
	}

	return filepath.Base(filepath.Dir(matches[0]))
}

func newClientset(context string) (*kubernetes.Clientset, error) {
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	configOverrides := &clientcmd.ConfigOverrides{CurrentContext: context}
	kubeConfig := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		loadingRules,
		configOverrides,
	)

	config, err := kubeConfig.ClientConfig()
	if err != nil {
		return nil, err
	}
	return kubernetes.NewForConfig(config)
}
