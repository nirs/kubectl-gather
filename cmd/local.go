// SPDX-FileCopyrightText: The kubectl-gather authors
// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"time"

	"github.com/nirs/kubectl-gather/pkg/gather"
	"github.com/nirs/kubectl-gather/pkg/kubeconfig"
)

type result struct {
	Count int
	Err   error
}

func localGather(ctx context.Context, clusterConfigs []*kubeconfig.Config) {
	start := time.Now()

	wg := sync.WaitGroup{}
	results := make(chan result, len(clusterConfigs))

	for i := range clusterConfigs {
		clusterConfig := clusterConfigs[i]

		if clusterConfig.Name != "" {
			log.Infof("Gathering from cluster %q", clusterConfig.Name)
		} else {
			log.Info("Gathering in cluster")
		}
		start := time.Now()

		clusterDir := filepath.Join(directory, clusterConfig.Name)

		options := gather.Options{
			Kubeconfig:      clusterConfig.Kubeconfig,
			Context:         clusterConfig.Context,
			Namespaces:      namespaces,
			Addons:          addons,
			Cluster:         cluster,
			InsecureSecrets: insecureSecrets,
			Salt:            parsedSalt,
			Log:             log.Named(clusterConfig.Name),
		}

		wg.Add(1)
		go func() {
			defer wg.Done()

			g, err := gather.New(ctx, clusterConfig.Config, clusterDir, options)
			if err != nil {
				results <- result{Err: clusterError(clusterConfig.Name, err)}
				return
			}

			if err := g.Gather(); err != nil {
				results <- result{Err: clusterError(clusterConfig.Name, err)}
				return
			}
			results <- result{Count: g.Count()}

			elapsed := time.Since(start).Seconds()
			if clusterConfig.Name != "" {
				log.Infof("Gathered %d resources from cluster %q in %.3f seconds",
					g.Count(), clusterConfig.Name, elapsed)
			} else {
				log.Infof("Gathered %d resources in %.3f seconds",
					g.Count(), elapsed)
			}
		}()
	}

	wg.Wait()
	close(results)
	failIfPartialGather(ctx)

	count := 0
	var errs []error
	for r := range results {
		if r.Err != nil {
			errs = append(errs, r.Err)
		}
		count += r.Count
	}
	if err := errors.Join(errs...); err != nil {
		log.Fatal(err)
	}

	if len(namespaces) != 0 && count == 0 {
		// Likely a user error like a wrong namespace.
		log.Warnf("No resource gathered from namespaces %v", namespaces)
	}

	log.Infof("Gathered %d resources from %d clusters in %.3f seconds",
		count, len(clusterConfigs), time.Since(start).Seconds())
}
