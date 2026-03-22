package http

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"turbolink/internal/model"
	"turbolink/internal/observability"
)

type stubService struct {
	createFn    func(context.Context, model.CreateLinkInput) (model.CreateLinkResult, error)
	resolveFn   func(context.Context, string) (model.RedirectResult, error)
	recordClick func(model.ClickEvent)
}

func (s *stubService) Health(context.Context) model.HealthStatus {
	return model.HealthStatus{Status: "ok"}
}

func (s *stubService) Readiness(context.Context) (model.ReadinessStatus, error) {
	return model.ReadinessStatus{Status: "ready", Postgres: "ok", Redis: "ok"}, nil
}

func (s *stubService) CreateShortLink(ctx context.Context, input model.CreateLinkInput) (model.CreateLinkResult, error) {
	if s.createFn == nil {
		return model.CreateLinkResult{}, nil
	}
	return s.createFn(ctx, input)
}

func (s *stubService) ResolveShortCode(ctx context.Context, shortCode string) (model.RedirectResult, error) {
	if s.resolveFn == nil {
		return model.RedirectResult{}, nil
	}
	return s.resolveFn(ctx, shortCode)
}

func (s *stubService) RecordClick(event model.ClickEvent) {
	if s.recordClick != nil {
		s.recordClick(event)
	}
}

func TestCreateLinkHandler(t *testing.T) {
	now := time.Unix(100, 0).UTC()
	tests := []struct {
		name       string
		body       string
		service    *stubService
		wantStatus int
		wantError  string
	}{
		{
			name: "created",
			body: `{"original_url":"https://example.com"}`,
			service: &stubService{
				createFn: func(_ context.Context, input model.CreateLinkInput) (model.CreateLinkResult, error) {
					if input.OriginalURL != "https://example.com" {
						t.Fatalf("OriginalURL = %q", input.OriginalURL)
					}
					return model.CreateLinkResult{
						ShortCode:   "10",
						ShortURL:    "http://localhost:8080/10",
						OriginalURL: input.OriginalURL,
						CreatedAt:   now,
					}, nil
				},
			},
			wantStatus: nethttp.StatusCreated,
		},
		{
			name: "invalid json",
			body: `{"original_url":`,
			service: &stubService{
				createFn: func(context.Context, model.CreateLinkInput) (model.CreateLinkResult, error) {
					return model.CreateLinkResult{}, nil
				},
			},
			wantStatus: nethttp.StatusBadRequest,
			wantError:  "invalid JSON body",
		},
		{
			name: "validation error",
			body: `{"original_url":"bad"}`,
			service: &stubService{
				createFn: func(context.Context, model.CreateLinkInput) (model.CreateLinkResult, error) {
					return model.CreateLinkResult{}, fmt.Errorf("%w: malformed URL", model.ErrInvalidInput)
				},
			},
			wantStatus: nethttp.StatusBadRequest,
			wantError:  "invalid input: malformed URL",
		},
		{
			name: "duplicate custom alias",
			body: `{"original_url":"https://example.com","custom_alias":"taken"}`,
			service: &stubService{
				createFn: func(context.Context, model.CreateLinkInput) (model.CreateLinkResult, error) {
					return model.CreateLinkResult{}, fmt.Errorf("%w: short code already exists", model.ErrConflict)
				},
			},
			wantStatus: nethttp.StatusConflict,
			wantError:  "conflict: short code already exists",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			handler := NewHandler(testLogger(), tc.service, observability.NewMetrics(), nethttp.NotFoundHandler())
			req := httptest.NewRequest(nethttp.MethodPost, "/api/v1/links", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()

			handler.Router().ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if tc.wantError != "" && !strings.Contains(rec.Body.String(), tc.wantError) {
				t.Fatalf("body = %q, want error containing %q", rec.Body.String(), tc.wantError)
			}
		})
	}
}

func TestReadyHandlerFailure(t *testing.T) {
	service := &stubService{}
	handler := NewHandler(testLogger(), readyFailingService{service}, observability.NewMetrics(), nethttp.NotFoundHandler())
	req := httptest.NewRequest(nethttp.MethodGet, "/ready", nil)
	rec := httptest.NewRecorder()

	handler.Router().ServeHTTP(rec, req)

	if rec.Code != nethttp.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, nethttp.StatusServiceUnavailable)
	}
}

func TestRedirectHandler(t *testing.T) {
	tests := []struct {
		name            string
		shortCode       string
		service         *stubService
		wantStatus      int
		wantLocation    string
		wantBodySnippet string
		wantClick       bool
	}{
		{
			name:      "redirect success",
			shortCode: "10",
			service: &stubService{
				resolveFn: func(context.Context, string) (model.RedirectResult, error) {
					return model.RedirectResult{LinkID: 62, ShortCode: "10", OriginalURL: "https://example.com"}, nil
				},
			},
			wantStatus:   nethttp.StatusFound,
			wantLocation: "https://example.com",
			wantClick:    true,
		},
		{
			name:      "not found",
			shortCode: "missing",
			service: &stubService{
				resolveFn: func(context.Context, string) (model.RedirectResult, error) {
					return model.RedirectResult{}, fmt.Errorf("%w: short code", model.ErrNotFound)
				},
			},
			wantStatus:      nethttp.StatusNotFound,
			wantBodySnippet: "not found",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clickRecorded := false
			tc.service.recordClick = func(model.ClickEvent) { clickRecorded = true }

			handler := NewHandler(testLogger(), tc.service, observability.NewMetrics(), nethttp.NotFoundHandler())
			req := httptest.NewRequest(nethttp.MethodGet, "/"+tc.shortCode, nil)
			req.RemoteAddr = "127.0.0.1:12345"
			rec := httptest.NewRecorder()

			handler.Router().ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if tc.wantLocation != "" && rec.Header().Get("Location") != tc.wantLocation {
				t.Fatalf("location = %q, want %q", rec.Header().Get("Location"), tc.wantLocation)
			}
			if tc.wantBodySnippet != "" && !strings.Contains(rec.Body.String(), tc.wantBodySnippet) {
				t.Fatalf("body = %q, want %q", rec.Body.String(), tc.wantBodySnippet)
			}
			if clickRecorded != tc.wantClick {
				t.Fatalf("clickRecorded = %v, want %v", clickRecorded, tc.wantClick)
			}
		})
	}
}

func TestCreateLinkRateLimited(t *testing.T) {
	service := &stubService{
		createFn: func(context.Context, model.CreateLinkInput) (model.CreateLinkResult, error) {
			return model.CreateLinkResult{}, errors.New("should not be called")
		},
	}

	rateLimitMiddleware := func(next nethttp.Handler) nethttp.Handler {
		return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(nethttp.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":"rate limit exceeded"}`)
		})
	}

	handler := NewHandler(testLogger(), service, observability.NewMetrics(), nethttp.NotFoundHandler(), rateLimitMiddleware)
	req := httptest.NewRequest(nethttp.MethodPost, "/api/v1/links", strings.NewReader(`{"original_url":"https://example.com"}`))
	rec := httptest.NewRecorder()

	handler.Router().ServeHTTP(rec, req)

	if rec.Code != nethttp.StatusTooManyRequests {
		t.Fatalf("status = %d, want %d", rec.Code, nethttp.StatusTooManyRequests)
	}
	if !strings.Contains(rec.Body.String(), "rate limit exceeded") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

type readyFailingService struct {
	*stubService
}

func (s readyFailingService) Readiness(context.Context) (model.ReadinessStatus, error) {
	return model.ReadinessStatus{Status: "not_ready", Postgres: "error", Redis: "ok"}, fmt.Errorf("%w: postgres unavailable", model.ErrInternal)
}
