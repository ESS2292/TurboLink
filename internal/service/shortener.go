package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"turbolink/internal/analytics"
	"turbolink/internal/cache"
	"turbolink/internal/model"
	"turbolink/internal/observability"
	"turbolink/internal/repository"
	"turbolink/internal/util"
)

const negativeCacheTTL = 30 * time.Second

type ShortenerService struct {
	logger       *slog.Logger
	linksRepo    repository.LinksRepository
	analytics    analytics.Recorder
	cache        cache.RedirectCache
	metrics      *observability.Metrics
	baseURL      string
	cacheTTL     time.Duration
	cacheEnabled bool
}

func NewShortenerService(
	logger *slog.Logger,
	linksRepo repository.LinksRepository,
	analyticsRecorder analytics.Recorder,
	redirectCache cache.RedirectCache,
	metrics *observability.Metrics,
	baseURL string,
	cacheTTL time.Duration,
	cacheEnabled bool,
) *ShortenerService {
	return &ShortenerService{
		logger:       logger,
		linksRepo:    linksRepo,
		analytics:    analyticsRecorder,
		cache:        redirectCache,
		metrics:      metrics,
		baseURL:      strings.TrimRight(baseURL, "/"),
		cacheTTL:     cacheTTL,
		cacheEnabled: cacheEnabled,
	}
}

func (s *ShortenerService) Health(_ context.Context) model.HealthStatus {
	return model.HealthStatus{Status: "ok"}
}

func (s *ShortenerService) Readiness(ctx context.Context) (model.ReadinessStatus, error) {
	status := model.ReadinessStatus{
		Status:   "ready",
		Postgres: "ok",
		Redis:    "ok",
	}

	if err := s.linksRepo.Ping(ctx); err != nil {
		status.Status = "not_ready"
		status.Postgres = "error"
		return status, err
	}

	if s.cacheEnabled {
		if err := s.cache.Ping(ctx); err != nil {
			status.Status = "not_ready"
			status.Redis = "error"
			return status, err
		}
	}

	return status, nil
}

func (s *ShortenerService) CreateShortLink(ctx context.Context, input model.CreateLinkInput) (model.CreateLinkResult, error) {
	if input.ExpiresAt != nil && !input.ExpiresAt.After(time.Now().UTC()) {
		return model.CreateLinkResult{}, fmt.Errorf("%w: expires_at must be in the future", model.ErrInvalidInput)
	}
	if err := util.ValidateURL(input.OriginalURL); err != nil {
		return model.CreateLinkResult{}, err
	}

	normalized, err := util.NormalizeURL(input.OriginalURL)
	if err != nil {
		return model.CreateLinkResult{}, err
	}
	urlHash := util.HashNormalizedURL(normalized)

	shortCode := ""
	customAlias := false
	if input.CustomAlias != nil {
		if err := util.ValidateCustomAlias(*input.CustomAlias); err != nil {
			return model.CreateLinkResult{}, err
		}
		shortCode = *input.CustomAlias
		customAlias = true
	}

	id, err := s.linksRepo.GetNextLinkID(ctx)
	if err != nil {
		return model.CreateLinkResult{}, err
	}

	if !customAlias {
		shortCode = util.EncodeBase62(uint64(id))
	}

	link := model.Link{
		ID:            id,
		ShortCode:     shortCode,
		OriginalURL:   input.OriginalURL,
		NormalizedURL: normalized,
		URLHash:       urlHash,
		ExpiresAt:     input.ExpiresAt,
		IsActive:      true,
		CustomAlias:   customAlias,
	}

	created, err := s.linksRepo.CreateLink(ctx, link)
	if err != nil {
		return model.CreateLinkResult{}, err
	}

	if s.cacheEnabled {
		if cacheErr := s.cache.SetOriginalURL(ctx, created.ShortCode, created.OriginalURL, s.cacheTTL); cacheErr != nil {
			s.logger.Warn("cache warm failed", "short_code", created.ShortCode, "error", cacheErr)
		}
		if cacheErr := s.cache.ClearMiss(ctx, created.ShortCode); cacheErr != nil {
			s.logger.Warn("cache clear miss failed", "short_code", created.ShortCode, "error", cacheErr)
		}
		if redisCache, ok := s.cache.(interface {
			SetLinkID(context.Context, string, int64, time.Duration) error
		}); ok {
			if cacheErr := redisCache.SetLinkID(ctx, created.ShortCode, created.ID, s.cacheTTL); cacheErr != nil {
				s.logger.Warn("cache warm link id failed", "short_code", created.ShortCode, "error", cacheErr)
			}
		}
	}

	return model.CreateLinkResult{
		ShortCode:   created.ShortCode,
		ShortURL:    s.baseURL + "/" + created.ShortCode,
		OriginalURL: created.OriginalURL,
		CreatedAt:   created.CreatedAt,
		ExpiresAt:   created.ExpiresAt,
	}, nil
}

func (s *ShortenerService) ResolveShortCode(ctx context.Context, shortCode string) (model.RedirectResult, error) {
	if shortCode == "" {
		return model.RedirectResult{}, fmt.Errorf("%w: short code is required", model.ErrInvalidInput)
	}

	if s.cacheEnabled {
		missed, err := s.cache.IsMarkedMiss(ctx, shortCode)
		if err != nil {
			s.logger.Warn("negative cache lookup failed", "short_code", shortCode, "error", err)
		} else if missed {
			return model.RedirectResult{}, fmt.Errorf("%w: short code %q", model.ErrNotFound, shortCode)
		}

		originalURL, err := s.cache.GetOriginalURL(ctx, shortCode)
		if err == nil {
			if s.metrics != nil {
				s.metrics.IncRedirectCacheHit()
			}
			var linkID int64
			if redisCache, ok := s.cache.(interface {
				GetLinkID(context.Context, string) (int64, error)
			}); ok {
				if cachedLinkID, cacheErr := redisCache.GetLinkID(ctx, shortCode); cacheErr == nil {
					linkID = cachedLinkID
				} else if !errors.Is(cacheErr, model.ErrNotFound) {
					s.logger.Warn("link id cache lookup failed", "short_code", shortCode, "error", cacheErr)
				}
			}
			if linkID == 0 {
				if decodedLinkID, decodeErr := util.DecodeBase62(shortCode); decodeErr == nil {
					linkID = int64(decodedLinkID)
				}
			}
			return model.RedirectResult{
				LinkID:      linkID,
				ShortCode:   shortCode,
				OriginalURL: originalURL,
			}, nil
		}
		if err != nil && !errors.Is(err, model.ErrNotFound) {
			s.logger.Warn("positive cache lookup failed", "short_code", shortCode, "error", err)
		}
		if s.metrics != nil {
			s.metrics.IncRedirectCacheMiss()
			s.metrics.IncDBFallback()
		}
	} else if s.metrics != nil {
		s.metrics.IncDBFallback()
	}

	link, err := s.linksRepo.GetLinkByShortCode(ctx, shortCode)
	if err != nil {
		if s.cacheEnabled && errors.Is(err, model.ErrNotFound) {
			if cacheErr := s.cache.MarkMiss(ctx, shortCode, negativeCacheTTL); cacheErr != nil {
				s.logger.Warn("negative cache set failed", "short_code", shortCode, "error", cacheErr)
			}
		}
		return model.RedirectResult{}, err
	}

	if s.cacheEnabled {
		if cacheErr := s.cache.SetOriginalURL(ctx, shortCode, link.OriginalURL, s.cacheTTL); cacheErr != nil {
			s.logger.Warn("redirect cache set failed", "short_code", shortCode, "error", cacheErr)
		}
		if cacheErr := s.cache.ClearMiss(ctx, shortCode); cacheErr != nil {
			s.logger.Warn("redirect clear miss failed", "short_code", shortCode, "error", cacheErr)
		}
		if redisCache, ok := s.cache.(interface {
			SetLinkID(context.Context, string, int64, time.Duration) error
		}); ok {
			if cacheErr := redisCache.SetLinkID(ctx, shortCode, link.ID, s.cacheTTL); cacheErr != nil {
				s.logger.Warn("redirect link id cache set failed", "short_code", shortCode, "error", cacheErr)
			}
		}
	}

	return model.RedirectResult{
		LinkID:      link.ID,
		ShortCode:   link.ShortCode,
		OriginalURL: link.OriginalURL,
	}, nil
}

func (s *ShortenerService) RecordClick(event model.ClickEvent) {
	if s.analytics == nil {
		return
	}
	s.analytics.Enqueue(event)
}
