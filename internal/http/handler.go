package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	nethttp "net/http"
	"net/netip"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	appmiddleware "turbolink/internal/middleware"
	"turbolink/internal/model"
	"turbolink/internal/observability"
)

type Handler struct {
	logger               *slog.Logger
	service              Service
	metricsHandler       nethttp.Handler
	metrics              *observability.Metrics
	createLinkMiddleware []func(nethttp.Handler) nethttp.Handler
}

type Service interface {
	Health(context.Context) model.HealthStatus
	Readiness(context.Context) (model.ReadinessStatus, error)
	CreateShortLink(context.Context, model.CreateLinkInput) (model.CreateLinkResult, error)
	ResolveShortCode(context.Context, string) (model.RedirectResult, error)
	RecordClick(model.ClickEvent)
}

func NewHandler(
	logger *slog.Logger,
	shortenerService Service,
	metrics *observability.Metrics,
	metricsHandler nethttp.Handler,
	createLinkMiddleware ...func(nethttp.Handler) nethttp.Handler,
) *Handler {
	return &Handler{
		logger:               logger,
		service:              shortenerService,
		metricsHandler:       metricsHandler,
		metrics:              metrics,
		createLinkMiddleware: createLinkMiddleware,
	}
}

func (h *Handler) Router() nethttp.Handler {
	r := chi.NewRouter()
	r.Use(appmiddleware.RequestID)
	r.Use(chimiddleware.RealIP)
	r.Use(chimiddleware.Recoverer)
	r.Use(appmiddleware.AccessLog(h.logger))
	r.Use(appmiddleware.Metrics(h.metrics))

	r.Get("/health", h.health)
	r.Get("/ready", h.ready)
	r.Handle("/metrics", h.metricsHandler)
	r.With(h.createLinkMiddleware...).Post("/api/v1/links", h.createLink)
	r.Get("/{shortCode}", h.redirect)

	return r
}

func (h *Handler) health(w nethttp.ResponseWriter, r *nethttp.Request) {
	writeJSON(w, nethttp.StatusOK, h.service.Health(r.Context()))
}

func (h *Handler) ready(w nethttp.ResponseWriter, r *nethttp.Request) {
	status, err := h.service.Readiness(r.Context())
	if err != nil {
		h.logger.Warn("readiness check failed", "error", err)
		writeJSON(w, nethttp.StatusServiceUnavailable, status)
		return
	}

	writeJSON(w, nethttp.StatusOK, status)
}

func (h *Handler) createLink(w nethttp.ResponseWriter, r *nethttp.Request) {
	var input model.CreateLinkInput
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(w, nethttp.StatusBadRequest, "invalid JSON body")
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, nethttp.StatusBadRequest, "invalid JSON body")
		return
	}

	result, err := h.service.CreateShortLink(r.Context(), input)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}

	writeJSON(w, nethttp.StatusCreated, result)
}

func (h *Handler) redirect(w nethttp.ResponseWriter, r *nethttp.Request) {
	shortCode := chi.URLParam(r, "shortCode")
	result, err := h.service.ResolveShortCode(r.Context(), shortCode)
	if err != nil {
		h.writeServiceError(w, err)
		return
	}

	nethttp.Redirect(w, r, result.OriginalURL, nethttp.StatusFound)

	requestID := parseRequestID(appmiddleware.GetRequestID(r.Context()))
	event := model.ClickEvent{
		LinkID:    result.LinkID,
		ClickedAt: time.Now().UTC(),
		IP:        clientIP(r.RemoteAddr),
		UserAgent: optionalString(r.UserAgent()),
		Referer:   optionalString(r.Referer()),
		RequestID: requestID,
	}

	h.service.RecordClick(event)
}

func (h *Handler) writeServiceError(w nethttp.ResponseWriter, err error) {
	switch {
	case errors.Is(err, model.ErrInvalidInput):
		writeError(w, nethttp.StatusBadRequest, err.Error())
	case errors.Is(err, model.ErrConflict):
		writeError(w, nethttp.StatusConflict, err.Error())
	case errors.Is(err, model.ErrNotFound):
		writeError(w, nethttp.StatusNotFound, err.Error())
	default:
		h.logger.Error("request failed", "error", err)
		writeError(w, nethttp.StatusInternalServerError, "internal server error")
	}
}

func writeJSON(w nethttp.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w nethttp.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func clientIP(remoteAddr string) *netip.Addr {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return nil
	}

	addr, err := netip.ParseAddr(host)
	if err != nil {
		return nil
	}

	return &addr
}

func parseRequestID(value string) *uuid.UUID {
	if value == "" {
		return nil
	}

	id, err := uuid.Parse(value)
	if err != nil {
		return nil
	}

	return &id
}
