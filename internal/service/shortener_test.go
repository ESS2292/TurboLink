package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"turbolink/internal/model"
	"turbolink/internal/observability"
)

type stubLinksRepo struct {
	nextID   int64
	link     model.Link
	nextErr  error
	createFn func(model.Link) (model.Link, error)
	lookupFn func(string) (model.LinkLookup, error)
	pingErr  error
}

func (s *stubLinksRepo) Ping(context.Context) error { return s.pingErr }
func (s *stubLinksRepo) GetNextLinkID(context.Context) (int64, error) {
	if s.nextErr != nil {
		return 0, s.nextErr
	}
	return s.nextID, nil
}
func (s *stubLinksRepo) CreateLink(_ context.Context, link model.Link) (model.Link, error) {
	if s.createFn != nil {
		return s.createFn(link)
	}
	link.CreatedAt = time.Unix(100, 0).UTC()
	return link, nil
}
func (s *stubLinksRepo) GetLinkByShortCode(_ context.Context, shortCode string) (model.LinkLookup, error) {
	if s.lookupFn != nil {
		return s.lookupFn(shortCode)
	}
	return model.LinkLookup{}, fmt.Errorf("%w", model.ErrNotFound)
}
func (s *stubLinksRepo) GetLinkByURLHash(context.Context, []byte) (model.Link, error) {
	return model.Link{}, errors.New("not implemented")
}
func (s *stubLinksRepo) DisableLink(context.Context, string) error { return nil }
func (s *stubLinksRepo) Close()                                    {}

type stubAnalyticsRepo struct {
	event model.ClickEvent
	err   error
}

func (s *stubAnalyticsRepo) InsertClickEvent(_ context.Context, event model.ClickEvent) error {
	s.event = event
	return s.err
}

type stubCache struct {
	missMarked  bool
	missCleared bool
	url         string
	linkID      int64
	getErr      error
	getLinkErr  error
	missErr     error
	clearErr    error
	setErr      error
	pingErr     error
}

func (s *stubCache) Ping(context.Context) error { return s.pingErr }
func (s *stubCache) GetOriginalURL(context.Context, string) (string, error) {
	if s.getErr != nil {
		return "", s.getErr
	}
	return s.url, nil
}
func (s *stubCache) SetOriginalURL(context.Context, string, string, time.Duration) error {
	return s.setErr
}
func (s *stubCache) GetLinkID(context.Context, string) (int64, error) {
	if s.getLinkErr != nil {
		return 0, s.getLinkErr
	}
	return s.linkID, nil
}
func (s *stubCache) SetLinkID(_ context.Context, _ string, linkID int64, _ time.Duration) error {
	s.linkID = linkID
	return s.setErr
}
func (s *stubCache) MarkMiss(context.Context, string, time.Duration) error {
	s.missMarked = true
	return nil
}
func (s *stubCache) IsMarkedMiss(context.Context, string) (bool, error) {
	if s.missErr != nil {
		return false, s.missErr
	}
	return s.missMarked, nil
}
func (s *stubCache) ClearMiss(context.Context, string) error {
	if s.clearErr != nil {
		return s.clearErr
	}
	s.missCleared = true
	s.missMarked = false
	return nil
}
func (s *stubCache) Close() error { return nil }

type stubAnalyticsRecorder struct {
	event model.ClickEvent
}

func (s *stubAnalyticsRecorder) Enqueue(event model.ClickEvent) {
	s.event = event
}

func (s *stubAnalyticsRecorder) Close(context.Context) error {
	return nil
}

func TestCreateShortLink(t *testing.T) {
	repo := &stubLinksRepo{nextID: 62}
	cache := &stubCache{}
	svc := NewShortenerService(testLogger(), repo, &stubAnalyticsRecorder{}, cache, observability.NewMetrics(), "http://localhost:8080", time.Minute, true)

	result, err := svc.CreateShortLink(context.Background(), model.CreateLinkInput{
		OriginalURL: "https://Example.com:443/path?q=1",
	})
	if err != nil {
		t.Fatalf("CreateShortLink() error = %v", err)
	}

	if result.ShortCode != "10" {
		t.Fatalf("ShortCode = %q, want %q", result.ShortCode, "10")
	}
	if result.ShortURL != "http://localhost:8080/10" {
		t.Fatalf("ShortURL = %q", result.ShortURL)
	}
	if !cache.missCleared {
		t.Fatal("expected miss cache to be cleared on create")
	}
}

func TestCreateShortLinkCustomAlias(t *testing.T) {
	repo := &stubLinksRepo{
		nextID: 99,
		createFn: func(link model.Link) (model.Link, error) {
			if link.ShortCode != "my_alias-1" {
				return model.Link{}, fmt.Errorf("ShortCode = %q", link.ShortCode)
			}
			if !link.CustomAlias {
				return model.Link{}, fmt.Errorf("CustomAlias = false")
			}
			link.CreatedAt = time.Unix(100, 0).UTC()
			return link, nil
		},
	}
	cache := &stubCache{}
	svc := NewShortenerService(testLogger(), repo, &stubAnalyticsRecorder{}, cache, observability.NewMetrics(), "http://localhost:8080", time.Minute, true)
	alias := "my_alias-1"

	result, err := svc.CreateShortLink(context.Background(), model.CreateLinkInput{
		OriginalURL: "https://example.com/path",
		CustomAlias: &alias,
	})
	if err != nil {
		t.Fatalf("CreateShortLink() error = %v", err)
	}

	if result.ShortCode != alias {
		t.Fatalf("ShortCode = %q, want %q", result.ShortCode, alias)
	}
	if result.ShortURL != "http://localhost:8080/"+alias {
		t.Fatalf("ShortURL = %q", result.ShortURL)
	}
}

func TestCreateShortLinkRejectsInvalidAlias(t *testing.T) {
	repo := &stubLinksRepo{nextID: 62}
	cache := &stubCache{}
	svc := NewShortenerService(testLogger(), repo, &stubAnalyticsRecorder{}, cache, observability.NewMetrics(), "http://localhost:8080", time.Minute, true)
	alias := "api"

	_, err := svc.CreateShortLink(context.Background(), model.CreateLinkInput{
		OriginalURL: "https://example.com/path",
		CustomAlias: &alias,
	})
	if !errors.Is(err, model.ErrInvalidInput) {
		t.Fatalf("CreateShortLink() error = %v, want ErrInvalidInput", err)
	}
}

func TestCreateShortLinkAliasConflict(t *testing.T) {
	repo := &stubLinksRepo{
		nextID: 99,
		createFn: func(model.Link) (model.Link, error) {
			return model.Link{}, fmt.Errorf("%w: alias exists", model.ErrConflict)
		},
	}
	cache := &stubCache{}
	svc := NewShortenerService(testLogger(), repo, &stubAnalyticsRecorder{}, cache, observability.NewMetrics(), "http://localhost:8080", time.Minute, true)
	alias := "taken-alias"

	_, err := svc.CreateShortLink(context.Background(), model.CreateLinkInput{
		OriginalURL: "https://example.com/path",
		CustomAlias: &alias,
	})
	if !errors.Is(err, model.ErrConflict) {
		t.Fatalf("CreateShortLink() error = %v, want ErrConflict", err)
	}
}

func TestResolveShortCodeCacheHit(t *testing.T) {
	cache := &stubCache{url: "https://example.com", linkID: 4242}
	svc := NewShortenerService(testLogger(), &stubLinksRepo{}, &stubAnalyticsRecorder{}, cache, observability.NewMetrics(), "http://localhost:8080", time.Minute, true)

	result, err := svc.ResolveShortCode(context.Background(), "abc")
	if err != nil {
		t.Fatalf("ResolveShortCode() error = %v", err)
	}
	if result.OriginalURL != "https://example.com" {
		t.Fatalf("OriginalURL = %q", result.OriginalURL)
	}
	if result.LinkID != 4242 {
		t.Fatalf("LinkID = %d", result.LinkID)
	}
}

func TestResolveShortCodeMarksMiss(t *testing.T) {
	repo := &stubLinksRepo{
		lookupFn: func(string) (model.LinkLookup, error) {
			return model.LinkLookup{}, fmt.Errorf("%w", model.ErrNotFound)
		},
	}
	cache := &stubCache{getErr: fmt.Errorf("%w", model.ErrNotFound)}
	svc := NewShortenerService(testLogger(), repo, &stubAnalyticsRecorder{}, cache, observability.NewMetrics(), "http://localhost:8080", time.Minute, true)

	_, err := svc.ResolveShortCode(context.Background(), "missing")
	if !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("ResolveShortCode() error = %v, want ErrNotFound", err)
	}
	if !cache.missMarked {
		t.Fatal("expected miss to be marked in cache")
	}
}

func TestResolveShortCodeRedisUnavailableFallsBackToPostgres(t *testing.T) {
	repo := &stubLinksRepo{
		lookupFn: func(string) (model.LinkLookup, error) {
			return model.LinkLookup{
				ID:          77,
				ShortCode:   "abc",
				OriginalURL: "https://example.com/fallback",
				IsActive:    true,
			}, nil
		},
	}
	cache := &stubCache{
		missErr: fmt.Errorf("%w: redis down", model.ErrInternal),
		getErr:  fmt.Errorf("%w: redis down", model.ErrInternal),
	}
	svc := NewShortenerService(testLogger(), repo, &stubAnalyticsRecorder{}, cache, observability.NewMetrics(), "http://localhost:8080", time.Minute, true)

	result, err := svc.ResolveShortCode(context.Background(), "abc")
	if err != nil {
		t.Fatalf("ResolveShortCode() error = %v", err)
	}
	if result.OriginalURL != "https://example.com/fallback" {
		t.Fatalf("OriginalURL = %q", result.OriginalURL)
	}
	if !cache.missCleared {
		t.Fatal("expected miss cache to be cleared after db fallback success")
	}
}

func TestCreateShortLinkPostgresUnavailableFailsCleanly(t *testing.T) {
	repo := &stubLinksRepo{
		nextErr: fmt.Errorf("%w: postgres unavailable", model.ErrInternal),
	}
	cache := &stubCache{}
	svc := NewShortenerService(testLogger(), repo, &stubAnalyticsRecorder{}, cache, observability.NewMetrics(), "http://localhost:8080", time.Minute, true)

	_, err := svc.CreateShortLink(context.Background(), model.CreateLinkInput{
		OriginalURL: "https://example.com/path",
	})
	if !errors.Is(err, model.ErrInternal) {
		t.Fatalf("CreateShortLink() error = %v, want ErrInternal", err)
	}
}

func TestReadinessRedisUnavailable(t *testing.T) {
	repo := &stubLinksRepo{}
	cache := &stubCache{pingErr: fmt.Errorf("%w: redis unavailable", model.ErrInternal)}
	svc := NewShortenerService(testLogger(), repo, &stubAnalyticsRecorder{}, cache, observability.NewMetrics(), "http://localhost:8080", time.Minute, true)

	status, err := svc.Readiness(context.Background())
	if !errors.Is(err, model.ErrInternal) {
		t.Fatalf("Readiness() error = %v, want ErrInternal", err)
	}
	if status.Redis != "error" || status.Status != "not_ready" {
		t.Fatalf("status = %+v", status)
	}
}

func TestReadinessPostgresUnavailable(t *testing.T) {
	repo := &stubLinksRepo{pingErr: fmt.Errorf("%w: postgres unavailable", model.ErrInternal)}
	cache := &stubCache{}
	svc := NewShortenerService(testLogger(), repo, &stubAnalyticsRecorder{}, cache, observability.NewMetrics(), "http://localhost:8080", time.Minute, true)

	status, err := svc.Readiness(context.Background())
	if !errors.Is(err, model.ErrInternal) {
		t.Fatalf("Readiness() error = %v, want ErrInternal", err)
	}
	if status.Postgres != "error" || status.Status != "not_ready" {
		t.Fatalf("status = %+v", status)
	}
}

func TestResolveShortCodeExpiredOrInactiveTreatedAsNotFound(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "expired"},
		{name: "inactive"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &stubLinksRepo{
				lookupFn: func(string) (model.LinkLookup, error) {
					return model.LinkLookup{}, fmt.Errorf("%w: %s", model.ErrNotFound, tc.name)
				},
			}
			cache := &stubCache{getErr: fmt.Errorf("%w", model.ErrNotFound)}
			svc := NewShortenerService(testLogger(), repo, &stubAnalyticsRecorder{}, cache, observability.NewMetrics(), "http://localhost:8080", time.Minute, true)

			_, err := svc.ResolveShortCode(context.Background(), "abc")
			if !errors.Is(err, model.ErrNotFound) {
				t.Fatalf("ResolveShortCode() error = %v, want ErrNotFound", err)
			}
		})
	}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}
