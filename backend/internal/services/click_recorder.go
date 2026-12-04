package services

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"urlshortener/internal/models"
	"urlshortener/internal/repository"
)

// ClickJob is one click waiting to be persisted.
type ClickJob struct {
	Event models.ClickEvent
	// Count is false when the click was already counted synchronously
	// (links with a click limit).
	Count bool
}

// ClickRecorder persists click events asynchronously so that redirects are
// never blocked by analytics writes. A bounded queue is drained by a pool of
// workers; if the queue is full the click is written synchronously with a
// short timeout instead of being dropped. Shutdown drains the queue.
type ClickRecorder struct {
	repo    repository.ClickRepository
	log     *slog.Logger
	queue   chan ClickJob
	wg      sync.WaitGroup
	mu      sync.RWMutex
	closed  bool
	timeout time.Duration
}

// NewClickRecorder starts `workers` goroutines consuming a queue of size `size`.
func NewClickRecorder(repo repository.ClickRepository, log *slog.Logger, size, workers int) *ClickRecorder {
	r := &ClickRecorder{repo: repo, log: log, queue: make(chan ClickJob, size), timeout: 5 * time.Second}
	for i := 0; i < workers; i++ {
		r.wg.Add(1)
		go r.worker()
	}
	return r
}

func (r *ClickRecorder) worker() {
	defer r.wg.Done()
	for job := range r.queue {
		r.persist(job)
	}
}

func (r *ClickRecorder) persist(job ClickJob) {
	ctx, cancel := context.WithTimeout(context.Background(), r.timeout)
	defer cancel()
	if err := r.repo.Record(ctx, job.Event, job.Count); err != nil {
		// Logged loudly but never propagated to the redirect.
		r.log.Error("record click failed", "url_id", job.Event.URLID, "err", err)
	}
}

// Enqueue schedules a click for persistence. It never blocks the caller for
// longer than one synchronous write.
func (r *ClickRecorder) Enqueue(job ClickJob) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.closed {
		r.persist(job)
		return
	}
	select {
	case r.queue <- job:
	default:
		r.log.Warn("click queue full; recording synchronously")
		r.persist(job)
	}
}

// Close stops accepting jobs and waits (bounded by ctx) for the queue to drain.
func (r *ClickRecorder) Close(ctx context.Context) error {
	r.mu.Lock()
	if !r.closed {
		r.closed = true
		close(r.queue)
	}
	r.mu.Unlock()
	done := make(chan struct{})
	go func() { r.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
