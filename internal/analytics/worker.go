package analytics

import (
	"context"
	"log/slog"
	"sync"

	"turbolink/internal/model"
	"turbolink/internal/repository"
)

const DefaultBufferSize = 4096

type Recorder interface {
	Enqueue(model.ClickEvent)
	Close(context.Context) error
}

type Worker struct {
	logger *slog.Logger
	repo   repository.AnalyticsRepository
	events chan model.ClickEvent
	wg     sync.WaitGroup
}

func NewWorker(logger *slog.Logger, repo repository.AnalyticsRepository, bufferSize int) *Worker {
	if bufferSize <= 0 {
		bufferSize = DefaultBufferSize
	}

	w := &Worker{
		logger: logger,
		repo:   repo,
		events: make(chan model.ClickEvent, bufferSize),
	}

	w.wg.Add(1)
	go w.run()

	return w
}

func (w *Worker) Enqueue(event model.ClickEvent) {
	if w == nil {
		return
	}

	select {
	case w.events <- event:
	default:
		w.logger.Warn("analytics buffer full, dropping click event", "link_id", event.LinkID)
	}
}

func (w *Worker) Close(ctx context.Context) error {
	if w == nil {
		return nil
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		close(w.events)
		w.wg.Wait()
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-done:
		return nil
	}
}

func (w *Worker) run() {
	defer w.wg.Done()

	for event := range w.events {
		if err := w.repo.InsertClickEvent(context.Background(), event); err != nil {
			w.logger.Warn("record click failed", "link_id", event.LinkID, "error", err)
		}
	}
}
