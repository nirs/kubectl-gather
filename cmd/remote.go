// SPDX-FileCopyrightText: The kubectl-gather authors
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/nirs/kubectl-gather/pkg/gather"
	"github.com/nirs/kubectl-gather/pkg/kubeconfig"
)

func remoteGather(ctx context.Context, clusterConfigs []*kubeconfig.Config) {
	start := time.Now()

	wg := sync.WaitGroup{}
	results := make(chan error, len(clusterConfigs))

	for i := range clusterConfigs {
		clusterConfig := clusterConfigs[i]
		clusterDir := filepath.Join(directory, clusterConfig.Name)

		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := runMustGather(ctx, clusterConfig, clusterDir); err != nil {
				results <- clusterError(clusterConfig.Name, err)
			}
		}()
	}

	wg.Wait()
	close(results)
	failIfPartialGather(ctx)

	var errs []error
	for err := range results {
		errs = append(errs, err)
	}
	if err := errors.Join(errs...); err != nil {
		log.Fatal(err)
	}

	log.Infof("Gathered %d clusters in %.3f seconds",
		len(clusterConfigs), time.Since(start).Seconds())
}

func runMustGather(ctx context.Context, config *kubeconfig.Config, directory string) error {
	log.Infof("Gathering on remote cluster %q", config.Name)
	start := time.Now()

	var stderr bytes.Buffer

	cmd := mustGatherCommand(ctx, config, directory)
	cmd.Stderr = &stderr

	log.Debugf("Running command: %s", cmd)
	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return fmt.Errorf("oc adm must-gather error: %w: %s", err, stderr.String())
	}

	elapsed := time.Since(start).Seconds()
	log.Infof("Gathered on remote cluster %q in %.3f seconds",
		config.Name, elapsed)

	return nil
}

func mustGatherCommand(ctx context.Context, config *kubeconfig.Config, directory string) *exec.Cmd {
	args := []string{
		"adm",
		"must-gather",
		"--image=" + gather.Image,
		"--dest-dir=" + directory,
	}
	if config.Context != "" {
		args = append(args, "--context="+config.Context)
	}
	if config.Kubeconfig != "" {
		args = append(args, "--kubeconfig="+config.Kubeconfig)
	}

	var remoteArgs []string

	if namespaces != nil {
		remoteArgs = append(remoteArgs, "--namespaces="+strings.Join(namespaces, ","))
	}

	// --namespaces not set, --cluster not set -> cluster=true
	// --namespaces set, --cluster not set -> cluster=false
	if cluster {
		remoteArgs = append(remoteArgs, "--cluster=true")
	} else {
		remoteArgs = append(remoteArgs, "--cluster=false")
	}

	if addons != nil {
		remoteArgs = append(remoteArgs, "--addons="+strings.Join(addons, ","))
	}

	if insecureSecrets {
		remoteArgs = append(remoteArgs, "--insecure-secrets")
	} else {
		// Pass the salt so all remote clusters use the same salt value,
		// ensuring consistent hashes for comparing secrets across clusters.
		remoteArgs = append(remoteArgs, "--salt="+salt)
	}

	if len(remoteArgs) > 0 {
		args = append(args, "--", "/usr/bin/gather")
		args = append(args, remoteArgs...)
	}

	cmd := exec.CommandContext(ctx, "oc", args...)

	// On Windows, Process.Signal cannot send SIGTERM; keep CommandContext's
	// default Kill. Elsewhere, give oc a chance to clean up cluster resources.
	if runtime.GOOS != "windows" {
		cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
		cmd.WaitDelay = time.Minute
	}

	return cmd
}
