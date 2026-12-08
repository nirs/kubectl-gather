// SPDX-FileCopyrightText: The kubectl-gather authors
// SPDX-License-Identifier: Apache-2.0

package gather

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.uber.org/zap"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/rest/fake"
)

func TestGatherContextError(t *testing.T) {
	t.Run("cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		// Cancel during API discovery without making a network request.
		discoveryErr := errors.New("discovery failed")
		client := fake.CreateHTTPClient(func(*http.Request) (*http.Response, error) {
			cancel()
			return nil, discoveryErr
		})
		g := newGathererWithHTTPClient(ctx, client)
		err := g.Gather()
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Gather() = %v, want context.Canceled", err)
		}
		if !errors.Is(err, discoveryErr) {
			t.Errorf("Gather() = %v, missing discovery error", err)
		}
		for _, phase := range []string{"prepare", "gather", "inspect"} {
			if !strings.Contains(err.Error(), phase+": ") {
				t.Errorf("missing %s phase in error: %v", phase, err)
			}
		}
	})

	t.Run("deadline", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()

			// Keep discovery in flight until the virtual deadline expires.
			client := fake.CreateHTTPClient(func(req *http.Request) (*http.Response, error) {
				<-req.Context().Done()
				return nil, req.Context().Err()
			})
			g := newGathererWithHTTPClient(ctx, client)
			err := g.Gather()
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("Gather() = %v, want context.DeadlineExceeded", err)
			}
			for _, phase := range []string{"prepare", "gather", "inspect"} {
				if !strings.Contains(err.Error(), phase+": ") {
					t.Errorf("missing %s phase in error: %v", phase, err)
				}
			}
		})
	})
}

func newGathererWithHTTPClient(ctx context.Context, client *http.Client) *Gatherer {
	return &Gatherer{
		ctx:          ctx,
		opts:         &Options{},
		config:       &rest.Config{},
		httpClient:   client,
		gatherQueue:  NewWorkQueue(ctx, 1),
		inspectQueue: NewWorkQueue(ctx, 1),
		log:          zap.NewNop().Sugar(),
	}
}
