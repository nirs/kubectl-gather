// SPDX-FileCopyrightText: The kubectl-gather authors
// SPDX-License-Identifier: Apache-2.0

package gather

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// syncWork lets a test wait for a callback to start and decide when it can finish.
type syncWork struct {
	started  chan struct{}
	finished chan struct{}
	once     sync.Once
}

func newSyncWork() *syncWork {
	return &syncWork{started: make(chan struct{}), finished: make(chan struct{})}
}

func (w *syncWork) start()             { close(w.started) }
func (w *syncWork) finish()            { w.once.Do(func() { close(w.finished) }) }
func (w *syncWork) waitUntilStarted()  { <-w.started }
func (w *syncWork) waitUntilFinished() { <-w.finished }

func TestWorkQueueRunsAllWork(t *testing.T) {
	q := NewWorkQueue(t.Context(), 2)
	q.Start()

	var work [10]int
	for i := range work {
		q.Queue(func() error {
			work[i]++
			return nil
		})
	}

	q.Close()
	if err := q.Wait(); err != nil {
		t.Fatal(err)
	}

	for i, n := range work {
		if n != 1 {
			t.Errorf("work %d ran %d times, want 1", i, n)
		}
	}
}

func TestWorkQueueCloseTwice(t *testing.T) {
	q := NewWorkQueue(t.Context(), 1)
	q.Start()

	q.Close()
	q.Close() // Gather's deferred cleanup can close an already closed queue.

	if err := q.Wait(); err != nil {
		t.Fatal(err)
	}
}

func TestWorkQueueReturnsFirstError(t *testing.T) {
	q := NewWorkQueue(t.Context(), 1) // A single worker makes the order deterministic.
	q.Start()

	first := errors.New("first error")
	q.Queue(func() error { return first })
	q.Queue(func() error { return errors.New("second error") })

	q.Close()
	if err := q.Wait(); err != first {
		t.Errorf("Wait() = %v, want %v", err, first)
	}
}

func TestWorkQueueCancelUnblocksProducer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		q := NewWorkQueue(ctx, 1)

		// With no worker started, there is no receiver for this work.
		done := make(chan struct{})
		go func() {
			q.Queue(func() error { return nil })
			close(done)
		}()

		// Wait until the producer has either blocked or returned. Without
		// synctest, done could still be open just because the producer
		// hasn't been scheduled yet.
		synctest.Wait()

		select {
		case <-done:
			t.Fatal("Queue returned without a receiver before cancellation")
		default:
		}

		cancel()

		// No timeout is needed: if Queue stays blocked, synctest detects
		// the deadlock between the producer and this test.
		<-done

		q.Close()
	})
}

func TestWorkQueueIdleWorkersExit(t *testing.T) {
	t.Run("cancel", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			q := NewWorkQueue(ctx, 3)
			q.Start()
			defer q.Close()
			synctest.Wait() // Let the workers block on the empty queue.

			cancel()
			done := make(chan error, 1)
			go func() { done <- q.Wait() }()
			synctest.Wait()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Errorf("Wait() = %v, want context.Canceled", err)
				}
			default:
				t.Error("Wait() still blocked after cancellation with the queue open")
			}
		})
	})

	t.Run("deadline", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			q := NewWorkQueue(ctx, 3)
			q.Start()
			defer q.Close()

			<-ctx.Done() // The virtual deadline expires once the workers are idle.
			done := make(chan error, 1)
			go func() { done <- q.Wait() }()
			synctest.Wait()
			select {
			case err := <-done:
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("Wait() = %v, want context.DeadlineExceeded", err)
				}
			default:
				t.Error("Wait() still blocked after deadline with the queue open")
			}
		})
	})
}

func TestWorkQueueWaitsForRunningWorkAfterClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := NewWorkQueue(t.Context(), 1)
		q.Start()

		work := newSyncWork()
		defer work.finish()
		q.Queue(func() error {
			work.start()
			work.waitUntilFinished()
			return nil
		})
		work.waitUntilStarted()

		// Close must return even though the callback is still running.
		q.Close()

		// A buffered result lets the waiter report even if Wait returns too early.
		done := make(chan error, 1)
		go func() { done <- q.Wait() }()

		// Wait until the waiter has blocked or finished. If q.Wait returned,
		// its result would be in done, so an empty channel means it is still blocked.
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("Wait returned while work was still running: %v", err)
		default:
		}

		// Finish the work. Wait should now return nil.
		work.finish()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
}

func TestWorkQueueWaitsForRunningWorkAfterCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		q := NewWorkQueue(ctx, 1)
		q.Start()

		work := newSyncWork()
		defer work.finish()
		q.Queue(func() error {
			work.start()
			work.waitUntilFinished()
			return nil
		})
		work.waitUntilStarted()

		// Cancellation must not interrupt work that has already started.
		cancel()

		// Close must return even though the callback is still running.
		q.Close()

		// A buffered result lets the waiter report even if Wait returns too early.
		done := make(chan error, 1)
		go func() { done <- q.Wait() }()

		// Wait until the waiter has blocked or finished. If q.Wait returned,
		// its result would be in done, so an empty channel means it is still blocked.
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("Wait returned while work was still running: %v", err)
		default:
		}

		work.finish()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("Wait() = %v, want context.Canceled", err)
		}
	})
}

func TestWorkQueueDropsWorkQueuedAfterCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	q := NewWorkQueue(ctx, 2)
	q.Start()

	cancel()

	for i := range 10 {
		q.Queue(func() error {
			t.Errorf("work %d ran after cancellation", i)
			return nil
		})
	}

	q.Close()
	if err := q.Wait(); !errors.Is(err, context.Canceled) {
		t.Errorf("Wait() = %v, want context.Canceled", err)
	}
}

func TestWorkQueueDeadlineOverridesWorkError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Once Wait is blocked on the worker and the worker is blocked on ctx.Done(),
		// synctest advances its clock to the deadline without waiting a real second.
		// See https://pkg.go.dev/testing/synctest#hdr-Time.
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		q := NewWorkQueue(ctx, 1)
		q.Start()

		q.Queue(func() error {
			return errors.New("work failed before deadline")
		})
		q.Queue(func() error {
			<-ctx.Done()
			return nil
		})

		q.Close()
		if err := q.Wait(); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Wait() = %v, want context.DeadlineExceeded", err)
		}
	})
}
