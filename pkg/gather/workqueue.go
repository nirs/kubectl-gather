// SPDX-FileCopyrightText: The kubectl-gather authors
// SPDX-License-Identifier: Apache-2.0

package gather

import (
	"context"
	"sync"
)

type WorkFunc func() error

type Queuer interface {
	Queue(WorkFunc)
}

type WorkQueue struct {
	ctx     context.Context
	queue   chan WorkFunc
	workers int
	wg      sync.WaitGroup
	mutex   sync.Mutex
	err     error
	closed  bool
}

func NewWorkQueue(ctx context.Context, workers int) *WorkQueue {
	return &WorkQueue{
		ctx:     ctx,
		queue:   make(chan WorkFunc),
		workers: workers,
	}
}

func (q *WorkQueue) Queue(work WorkFunc) {
	select {
	case q.queue <- work:
	case <-q.ctx.Done():
	}
}

func (q *WorkQueue) Start() {
	for i := 0; i < q.workers; i++ {
		q.wg.Add(1)
		go func() {
			defer q.wg.Done()
			for {
				select {
				case <-q.ctx.Done():
					return
				case work, ok := <-q.queue:
					// The receive can win even if the context is done.
					if !ok || q.ctx.Err() != nil {
						return
					}
					if err := work(); err != nil {
						q.setFirstError(err)
					}
				}
			}
		}()
	}
}

// Wait waits for all workers to finish. Call Close before Wait when no more
// work will be submitted. Wait returns the context error if the context is
// done, otherwise the first callback error or nil.
func (q *WorkQueue) Wait() error {
	q.wg.Wait()
	if err := q.ctx.Err(); err != nil {
		return err
	}
	return q.firstError()
}

func (q *WorkQueue) Close() {
	// Closing closed channel panics, so we must call it exactly once.
	q.mutex.Lock()
	defer q.mutex.Unlock()
	if !q.closed {
		close(q.queue)
		q.closed = true
	}
}

func (q *WorkQueue) firstError() error {
	q.mutex.Lock()
	defer q.mutex.Unlock()
	return q.err
}

func (q *WorkQueue) setFirstError(err error) {
	q.mutex.Lock()
	defer q.mutex.Unlock()
	if q.err == nil {
		q.err = err
	}
}
