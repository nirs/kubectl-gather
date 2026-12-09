//go:build e2e

package e2e

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/util/wait"

	"github.com/nirs/kubectl-gather/e2e/clusters"
	"github.com/nirs/kubectl-gather/e2e/gather"
	"github.com/nirs/kubectl-gather/e2e/logging"
	"github.com/nirs/kubectl-gather/e2e/test"
	"github.com/nirs/kubectl-gather/e2e/validate"
)

var (
	commonClusterResources = []string{
		"cluster/namespaces/test-common.yaml",
	}

	commonNamespacedResources = []string{
		"namespaces/test-common/persistentvolumeclaims/common-pvc1.yaml",
		"namespaces/test-common/pods/common-busybox-*.yaml",
		"namespaces/test-common/apps/deployments/common-busybox.yaml",
		"namespaces/test-common/apps/replicasets/common-busybox-*.yaml",
		"namespaces/test-common/configmaps/kube-root-ca.crt.yaml",
		"namespaces/test-common/serviceaccounts/default.yaml",
		"namespaces/test-common/secrets/common-secret1.yaml",
	}

	commonLogResources = []string{
		"namespaces/test-common/pods/common-busybox-*/busybox/current.log",
	}

	commonPVCResources = []string{
		"cluster/persistentvolumes/common-pv1.yaml",
	}

	c1ClusterNodes = []string{
		"cluster/nodes/c1.yaml",
	}

	c1ClusterResources = []string{
		"cluster/namespaces/test-c1.yaml",
	}

	c1NamespaceResources = []string{
		"namespaces/test-c1/persistentvolumeclaims/c1-pvc1.yaml",
		"namespaces/test-c1/pods/c1-busybox-*.yaml",
		"namespaces/test-c1/apps/deployments/c1-busybox.yaml",
		"namespaces/test-c1/apps/replicasets/c1-busybox-*.yaml",
		"namespaces/test-c1/configmaps/kube-root-ca.crt.yaml",
		"namespaces/test-c1/serviceaccounts/default.yaml",
		"namespaces/test-c1/secrets/c1-secret1.yaml",
	}

	c1LogResources = []string{
		"namespaces/test-c1/pods/c1-busybox-*/busybox/current.log",
	}

	c1PVCResources = []string{
		"cluster/persistentvolumes/c1-pv1.yaml",
	}

	c2ClusterNodes = []string{
		"cluster/nodes/c2.yaml",
	}

	c2ClusterResources = []string{
		"cluster/namespaces/test-c2.yaml",
	}

	c2NamespaceResources = []string{
		"namespaces/test-c2/persistentvolumeclaims/c2-pvc1.yaml",
		"namespaces/test-c2/pods/c2-busybox-*.yaml",
		"namespaces/test-c2/apps/deployments/c2-busybox.yaml",
		"namespaces/test-c2/apps/replicasets/c2-busybox-*.yaml",
		"namespaces/test-c2/configmaps/kube-root-ca.crt.yaml",
		"namespaces/test-c2/serviceaccounts/default.yaml",
		"namespaces/test-c2/secrets/c2-secret1.yaml",
	}

	c2LogResources = []string{
		"namespaces/test-c2/pods/c2-busybox-*/busybox/current.log",
	}

	c2PVCResources = []string{
		"cluster/persistentvolumes/c2-pv1.yaml",
	}

	defaultPVCResources = []string{
		"cluster/storage.k8s.io/storageclasses/standard.yaml",
	}
)

func TestGatherLocal(dt *testing.T) {
	t := test.WithLog(dt)
	outputDir := "out/test-gather-local"

	if err := gather.Run(t,
		"--contexts", strings.Join(clusters.Names, ","),
		// Use the legacy option to verify that it remains supported.
		"--directory", outputDir,
	); err != nil {
		t.Errorf("kubectl-gather failed: %s", err)
	}

	validateGatherAll(t, validate.New(outputDir))
	validate.JSONLog(t, filepath.Join(outputDir, "gather.log"))
}

func TestGatherClusterTrue(dt *testing.T) {
	t := test.WithLog(dt)
	outputDir := "out/test-gather-cluster-true"

	if err := gather.Run(t,
		"--contexts", strings.Join(clusters.Names, ","),
		"--cluster=true",
		"--output-dir", outputDir,
	); err != nil {
		t.Errorf("kubectl-gather failed: %s", err)
	}

	validateGatherAll(t, validate.New(outputDir))
}

func TestGatherRemote(dt *testing.T) {
	t := test.WithLog(dt)
	if _, err := exec.LookPath("oc"); err != nil {
		t.Skip("oc not found, skipping remote test")
	}

	t.Cleanup(func() { cleanupMustGatherNamespaces(t) })

	outputDir := "out/test-gather-remote"

	if err := gather.Run(t,
		"--contexts", strings.Join(clusters.Names, ","),
		"--remote",
		"--output-dir", outputDir,
	); err != nil {
		t.Fatalf("kubectl-gather --remote failed: %s", err)
	}

	dataRoot := findDataRoot(t, filepath.Join(outputDir, clusters.C1))
	t.Debugf("Data root: %s", dataRoot)

	validateGatherAll(t, validate.New(outputDir).WithDataRoot(dataRoot))
}

var gatherSignals = []struct {
	name   string
	signal os.Signal
}{
	{"sigint", os.Interrupt},
	{"sigterm", syscall.SIGTERM},
}

func TestGatherSignalLocal(dt *testing.T) {
	if runtime.GOOS == "windows" {
		dt.Skip("Unix signal delivery required")
	}
	for _, tc := range gatherSignals {
		dt.Run(tc.name, func(dt *testing.T) {
			t := test.WithLog(dt)
			outputDir := "out/test-gather-signal-local-" + tc.name

			gatherCmd, err := gather.Start(t,
				"--contexts", strings.Join(clusters.Names, ","),
				"--output-dir", outputDir,
			)
			if err != nil {
				t.Fatalf("Start kubectl-gather: %v", err)
			}

			waitForGatherDir(t, gatherCmd, filepath.Join(outputDir, clusters.C1))
			gatherCmd.Signal(t, tc.signal)
			gatherCmd.Wait(t, 3*time.Second)

			checkGatherCancelled(t, gatherCmd)
		})
	}
}

func TestGatherSignalRemote(dt *testing.T) {
	if runtime.GOOS == "windows" {
		dt.Skip("Unix signal delivery required")
	}
	t := test.WithLog(dt)
	if _, err := exec.LookPath("oc"); err != nil {
		t.Skip("oc not found, skipping remote test")
	}

	for _, tc := range gatherSignals {
		dt.Run(tc.name, func(dt *testing.T) {
			t := test.WithLog(dt)
			outputDir := "out/test-gather-signal-remote-" + tc.name
			t.Cleanup(func() { cleanupMustGatherNamespaces(t) })

			gatherCmd, err := gather.Start(t,
				"--contexts", strings.Join(clusters.Names, ","),
				"--output-dir", outputDir,
				"--remote",
			)
			if err != nil {
				t.Fatalf("Start kubectl-gather: %v", err)
			}

			waitForGatherDir(t, gatherCmd, filepath.Join(outputDir, clusters.C1))
			gatherCmd.Signal(t, tc.signal)
			gatherCmd.Wait(t, 10*time.Second)

			checkGatherCancelled(t, gatherCmd)
		})
	}
}

// waitForGatherDir waits for the per-cluster output directory so the test sends
// the signal during gathering, not during CLI startup. The top-level directory
// is created earlier for gather.log. Local workers create the cluster directory
// when writing output; in remote mode, oc creates it after installing its
// signal handler, before creating the must-gather namespace.
func waitForGatherDir(t *test.T, gatherCmd *gather.Process, path string) {
	t.Helper()
	err := wait.PollUntilContextCancel(
		gatherCmd.Context(),
		20*time.Millisecond,
		true,
		func(context.Context) (bool, error) {
			info, err := os.Stat(path)
			if errors.Is(err, os.ErrNotExist) {
				return false, nil
			}
			return err == nil && info.IsDir(), err
		},
	)
	if err != nil {
		t.Fatalf("Wait for gather directory %q: %v", path, err)
	}
}

func checkGatherCancelled(t *test.T, gatherCmd *gather.Process) {
	t.Helper()
	if code := gatherCmd.ExitCode(); code != 1 {
		t.Fatalf("Expected kubectl-gather to exit with status 1 after cancellation, got %d", code)
	}

	const diagnostic = "Gather was cancelled; results may be partial"
	stderr := gatherCmd.Stderr()
	if n := strings.Count(stderr, diagnostic); n != 1 {
		t.Errorf("Expected one %q diagnostic, got %d; stderr:\n%s", diagnostic, n, stderr)
	}
}

func TestGatherMultipleKubeconfigs(dt *testing.T) {
	t := test.WithLog(dt)
	outputDir := "out/test-gather-multi-kubeconfig"

	kubeconfigs := exportKubeconfigs(t)

	if err := gather.Run(t,
		"--kubeconfig", strings.Join(kubeconfigs, ","),
		"--output-dir", outputDir,
	); err != nil {
		t.Errorf("kubectl-gather failed: %s", err)
	}

	validateGatherAll(t, validate.New(outputDir))
}

func TestGatherMultipleKubeconfigsRemote(dt *testing.T) {
	t := test.WithLog(dt)
	if _, err := exec.LookPath("oc"); err != nil {
		t.Skip("oc not found, skipping remote test")
	}

	t.Cleanup(func() { cleanupMustGatherNamespaces(t) })

	outputDir := "out/test-gather-multi-kubeconfig-remote"

	kubeconfigs := exportKubeconfigs(t)

	if err := gather.Run(t,
		"--kubeconfig", strings.Join(kubeconfigs, ","),
		"--remote",
		"--output-dir", outputDir,
	); err != nil {
		t.Fatalf("kubectl-gather --remote failed: %s", err)
	}

	dataRoot := findDataRoot(t, filepath.Join(outputDir, clusters.C1))
	t.Debugf("Data root: %s", dataRoot)

	validateGatherAll(t, validate.New(outputDir).WithDataRoot(dataRoot))
}

func TestGatherClusterFalse(dt *testing.T) {
	t := test.WithLog(dt)
	outputDir := "out/test-gather-cluster-false"

	if err := gather.Run(t,
		"--contexts", strings.Join(clusters.Names, ","),
		"--cluster=false",
		"--output-dir", outputDir,
	); err != nil {
		t.Errorf("kubectl-gather failed: %s", err)
	}

	v := validate.New(outputDir)

	v.Exists(t, clusters.Names,
		defaultPVCResources,
		commonPVCResources,
		commonNamespacedResources,
		commonLogResources,
	)

	v.Exists(t, []string{clusters.C1},
		c1PVCResources,
		c1NamespaceResources,
		c1LogResources,
	)

	v.Exists(t, []string{clusters.C2},
		c2PVCResources,
		c2NamespaceResources,
		c2LogResources,
	)

	v.Missing(t, clusters.Names,
		commonClusterResources,
	)

	v.Missing(t, []string{clusters.C1},
		c1ClusterNodes,
		c1ClusterResources,
	)

	v.Missing(t, []string{clusters.C2},
		c2ClusterNodes,
		c2ClusterResources,
	)
}

func TestGatherEmptyNamespaces(dt *testing.T) {
	t := test.WithLog(dt)
	outputDir := "out/test-gather-empty-namespaces"

	if err := gather.Run(t,
		"--contexts", strings.Join(clusters.Names, ","),
		"--namespaces=", "",
		"--output-dir", outputDir,
	); err == nil {
		t.Errorf("kubectl-gather should fail, but it succeeded")
	}

	validateNoClusterDir(t, outputDir)
}

func TestGatherEmptyNamespacesClusterFalse(dt *testing.T) {
	t := test.WithLog(dt)
	outputDir := "out/test-gather-empty-namespaces-cluster-false"

	if err := gather.Run(t,
		"--contexts", strings.Join(clusters.Names, ","),
		"--namespaces=", "",
		"--cluster=false",
		"--output-dir", outputDir,
	); err == nil {
		t.Errorf("kubectl-gather should fail, but it succeeded")
	}

	validateNoClusterDir(t, outputDir)
}

func TestGatherEmptyNamespacesClusterTrue(dt *testing.T) {
	t := test.WithLog(dt)
	outputDir := "out/test-gather-empty-namespaces-cluster-true"

	if err := gather.Run(t,
		"--contexts", strings.Join(clusters.Names, ","),
		"--namespaces=", "",
		"--cluster=true",
		"--output-dir", outputDir,
	); err != nil {
		t.Errorf("kubectl-gather failed: %s", err)
	}

	v := validate.New(outputDir)

	v.Exists(t, clusters.Names,
		defaultPVCResources,
		commonClusterResources,
		commonPVCResources,
	)

	v.Exists(t, []string{clusters.C1},
		c1ClusterNodes,
		c1ClusterResources,
		c1PVCResources,
	)

	v.Exists(t, []string{clusters.C2},
		c2ClusterNodes,
		c2ClusterResources,
		c2PVCResources,
	)

	v.Missing(t, clusters.Names,
		commonNamespacedResources,
		commonLogResources,
	)

	v.Missing(t, []string{clusters.C1},
		c1NamespaceResources,
		c1LogResources,
	)

	v.Missing(t, []string{clusters.C2},
		c2NamespaceResources,
		c2LogResources,
	)
}

func TestGatherSpecificNamespaces(dt *testing.T) {
	t := test.WithLog(dt)
	outputDir := "out/test-gather-specific-namespaces"

	if err := gather.Run(t,
		"--contexts", strings.Join(clusters.Names, ","),
		"--namespaces", "test-common,test-c1",
		"--output-dir", outputDir,
	); err != nil {
		t.Errorf("kubectl-gather failed: %s", err)
	}

	validateSpecificNamespaces(t, validate.New(outputDir))
}

func TestGatherSpecificNamespacesClusterFalse(dt *testing.T) {
	t := test.WithLog(dt)
	outputDir := "out/test-gather-specific-namespaces-cluster-false"

	if err := gather.Run(t,
		"--contexts", strings.Join(clusters.Names, ","),
		"--namespaces", "test-common,test-c1",
		"--cluster=false",
		"--output-dir", outputDir,
	); err != nil {
		t.Errorf("kubectl-gather failed: %s", err)
	}

	validateSpecificNamespaces(t, validate.New(outputDir))
}

func TestGatherSpecificNamespacesClusterTrue(dt *testing.T) {
	t := test.WithLog(dt)
	outputDir := "out/test-gather-specific-namespaces-cluster-true"

	if err := gather.Run(t,
		"--contexts", strings.Join(clusters.Names, ","),
		"--namespaces", "test-common,test-c1",
		"--cluster=true",
		"--output-dir", outputDir,
	); err != nil {
		t.Errorf("kubectl-gather failed: %s", err)
	}

	v := validate.New(outputDir)

	v.Exists(t, clusters.Names,
		defaultPVCResources,
		commonClusterResources,
		commonPVCResources,
		commonNamespacedResources,
		commonLogResources,
	)

	v.Exists(t, []string{clusters.C1},
		c1ClusterNodes,
		c1ClusterResources,
		c1PVCResources,
		c1NamespaceResources,
		c1LogResources,
	)

	v.Exists(t, []string{clusters.C2},
		c2ClusterNodes,
		c2ClusterResources,
		c2PVCResources,
	)

	v.Missing(t, []string{clusters.C2},
		c2NamespaceResources,
		c2LogResources,
	)
}

func TestGatherAddonsLogs(dt *testing.T) {
	t := test.WithLog(dt)
	outputDir := "out/test-gather-addons-logs"

	if err := gather.Run(t,
		"--contexts", strings.Join(clusters.Names, ","),
		"--namespaces", "test-common,test-c1,test-c2",
		"--addons", "logs",
		"--output-dir", outputDir,
	); err != nil {
		t.Errorf("kubectl-gather failed: %s", err)
	}

	v := validate.New(outputDir)

	v.Exists(t, clusters.Names,
		commonLogResources,
		commonClusterResources,
		commonNamespacedResources,
	)

	v.Exists(t, []string{clusters.C1},
		c1LogResources,
		c1ClusterResources,
		c1NamespaceResources,
	)

	v.Exists(t, []string{clusters.C2},
		c2LogResources,
		c2ClusterResources,
		c2NamespaceResources,
	)

	v.Missing(t, clusters.Names,
		defaultPVCResources,
		commonPVCResources,
	)

	v.Missing(t, []string{clusters.C1},
		c1PVCResources,
		c2PVCResources,
	)
}

func TestGatherAddonsPVCs(dt *testing.T) {
	t := test.WithLog(dt)
	outputDir := "out/test-gather-addons-pvcs"

	if err := gather.Run(t,
		"--contexts", strings.Join(clusters.Names, ","),
		"--namespaces", "test-common,test-c1,test-c2",
		"--addons", "pvcs",
		"--output-dir", outputDir,
	); err != nil {
		t.Errorf("kubectl-gather failed: %s", err)
	}

	v := validate.New(outputDir)

	v.Exists(t, clusters.Names,
		defaultPVCResources,
		commonPVCResources,
		commonClusterResources,
		commonNamespacedResources,
	)

	v.Exists(t, []string{clusters.C1},
		c1PVCResources,
		c1ClusterResources,
		c1NamespaceResources,
	)

	v.Exists(t, []string{clusters.C2},
		c2PVCResources,
		c2ClusterResources,
		c2NamespaceResources,
	)

	v.Missing(t, clusters.Names,
		commonLogResources,
		c1LogResources,
		c2LogResources,
	)
}

func TestGatherAddonsEmpty(dt *testing.T) {
	t := test.WithLog(dt)
	outputDir := "out/test-gather-addons-empty"

	if err := gather.Run(t,
		"--contexts", strings.Join(clusters.Names, ","),
		"--namespaces", "test-common,test-c1,test-c2",
		"--addons=",
		"--output-dir", outputDir,
	); err != nil {
		t.Errorf("kubectl-gather failed: %s", err)
	}

	v := validate.New(outputDir)

	v.Exists(t, clusters.Names,
		commonClusterResources,
		commonNamespacedResources,
	)

	v.Exists(t, []string{clusters.C1},
		c1ClusterResources,
		c1NamespaceResources,
	)

	v.Exists(t, []string{clusters.C2},
		c2ClusterResources,
		c2NamespaceResources,
	)

	v.Missing(t, clusters.Names,
		defaultPVCResources,
		commonLogResources,
		commonPVCResources,
	)

	v.Missing(t, []string{clusters.C1},
		c1LogResources,
		c1PVCResources,
	)

	v.Missing(t, []string{clusters.C2},
		c2LogResources,
		c2PVCResources,
	)
}

// TestTextLogs checks the default text log format, which no other test covers.
//
// Unlike other tests, this one uses exec.Command directly instead of gather.Run:
// gather.Run always adds --log-format json, which would hide the text format
// under test.
func TestTextLogs(dt *testing.T) {
	t := test.WithLog(dt)
	outputDir := "out/test-text-logs"

	cmd := exec.Command(
		gather.Executable,
		"--contexts", strings.Join(clusters.Names, ","),
		"--output-dir", outputDir,
	)
	t.Debugf("Running %s", cmd)

	logger := logging.NewLineLogger(t.Log)
	defer logger.Flush()
	cmd.Stderr = logger

	if err := cmd.Run(); err != nil {
		t.Fatalf("kubectl-gather failed: %s", err)
	}

	validate.TextLog(t, filepath.Join(outputDir, "gather.log"))
}

// Test helpers

// exportKubeconfigs exports a separate kubeconfig file for each cluster,
// simulating the multi-kubeconfig workflow where each file was exported from a
// different system. Files are named after the cluster (e.g. "c1.yaml") so the
// derived cluster name matches the expected directory layout.
func exportKubeconfigs(t *test.T) []string {
	t.Helper()

	dir := t.TempDir()

	var paths []string
	for _, name := range clusters.Names {
		path := filepath.Join(dir, name+".yaml")
		out, err := exportKubeconfig(name)
		if err != nil {
			t.Fatalf("failed to export kubeconfig for context %q: %s", name, err)
		}
		if err := os.WriteFile(path, out, 0600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	return paths
}

func validateGatherAll(t *test.T, v *validate.Validator) {
	t.Helper()

	v.Exists(t, clusters.Names,
		defaultPVCResources,
		commonClusterResources,
		commonPVCResources,
		commonNamespacedResources,
		commonLogResources,
	)

	v.Exists(t, []string{clusters.C1},
		c1ClusterNodes,
		c1ClusterResources,
		c1PVCResources,
		c1NamespaceResources,
		c1LogResources,
	)

	v.Exists(t, []string{clusters.C2},
		c2ClusterNodes,
		c2ClusterResources,
		c2PVCResources,
		c2NamespaceResources,
		c2LogResources,
	)

	v.Missing(t, []string{clusters.C1},
		c2ClusterNodes,
		c2ClusterResources,
		c2PVCResources,
		c2NamespaceResources,
		c2LogResources,
	)

	v.Missing(t, []string{clusters.C2},
		c1ClusterNodes,
		c1ClusterResources,
		c1PVCResources,
		c1NamespaceResources,
		c1LogResources,
	)
}

func validateSpecificNamespaces(t *test.T, v *validate.Validator) {
	t.Helper()

	v.Exists(t, clusters.Names,
		defaultPVCResources,
		commonClusterResources,
		commonPVCResources,
		commonNamespacedResources,
	)

	v.Exists(t, []string{clusters.C1},
		c1ClusterResources,
		c1PVCResources,
		c1NamespaceResources,
	)

	v.Missing(t, []string{clusters.C2},
		c2ClusterResources,
		c2PVCResources,
		c2NamespaceResources,
	)
}

func validateNoClusterDir(t *test.T, outputDir string) {
	for _, cluster := range clusters.Names {
		clusterDir := filepath.Join(outputDir, cluster)
		if validate.PathExists(t, clusterDir) {
			t.Errorf("cluster directory %q should not be created", clusterDir)
		}
	}
}
