package repository

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"turbolink/internal/model"
)

type LinksRepository interface {
	Ping(context.Context) error
	GetNextLinkID(context.Context) (int64, error)
	CreateLink(context.Context, model.Link) (model.Link, error)
	GetLinkByShortCode(context.Context, string) (model.LinkLookup, error)
	GetLinkByURLHash(context.Context, []byte) (model.Link, error)
	DisableLink(context.Context, string) error
	Close()
}

type AnalyticsRepository interface {
	InsertClickEvent(context.Context, model.ClickEvent) error
}

type PostgresRepository struct {
	pool *pgxpool.Pool
}

type PoolConfig struct {
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
}

func NewPostgresRepository(ctx context.Context, dsn string, cfg PoolConfig) (*PostgresRepository, error) {
	pgxCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	pgxCfg.MaxConns = cfg.MaxConns
	pgxCfg.MinConns = cfg.MinConns
	pgxCfg.MaxConnLifetime = cfg.MaxConnLifetime
	pgxCfg.MaxConnIdleTime = cfg.MaxConnIdleTime

	pool, err := pgxpool.NewWithConfig(ctx, pgxCfg)
	if err != nil {
		return nil, err
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}

	return &PostgresRepository{pool: pool}, nil
}

func (r *PostgresRepository) Ping(ctx context.Context) error {
	if err := r.pool.Ping(ctx); err != nil {
		return fmt.Errorf("%w: ping postgres: %v", model.ErrInternal, err)
	}
	return nil
}

func (r *PostgresRepository) GetNextLinkID(ctx context.Context) (int64, error) {
	const query = `SELECT nextval('links_id_seq')`

	var id int64
	if err := r.pool.QueryRow(ctx, query).Scan(&id); err != nil {
		return 0, fmt.Errorf("%w: next link id: %v", model.ErrInternal, err)
	}

	return id, nil
}

func (r *PostgresRepository) CreateLink(ctx context.Context, link model.Link) (model.Link, error) {
	const query = `
		INSERT INTO links (
			id,
			short_code,
			original_url,
			normalized_url,
			url_hash,
			expires_at,
			is_active,
			custom_alias
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING created_at`

	err := r.pool.QueryRow(
		ctx,
		query,
		link.ID,
		link.ShortCode,
		link.OriginalURL,
		link.NormalizedURL,
		link.URLHash,
		link.ExpiresAt,
		link.IsActive,
		link.CustomAlias,
	).Scan(&link.CreatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return model.Link{}, fmt.Errorf("%w: short code already exists", model.ErrConflict)
		}
		return model.Link{}, fmt.Errorf("%w: create link: %v", model.ErrInternal, err)
	}

	return link, nil
}

func (r *PostgresRepository) GetLinkByShortCode(ctx context.Context, shortCode string) (model.LinkLookup, error) {
	const query = `
		SELECT id, short_code, original_url, expires_at, is_active
		FROM links
		WHERE short_code = $1
		  AND is_active = TRUE
		  AND (expires_at IS NULL OR expires_at > NOW())
		LIMIT 1`

	var link model.LinkLookup
	err := r.pool.QueryRow(ctx, query, shortCode).Scan(
		&link.ID,
		&link.ShortCode,
		&link.OriginalURL,
		&link.ExpiresAt,
		&link.IsActive,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.LinkLookup{}, fmt.Errorf("%w: short code %q", model.ErrNotFound, shortCode)
		}
		return model.LinkLookup{}, fmt.Errorf("%w: lookup short code: %v", model.ErrInternal, err)
	}

	return link, nil
}

func (r *PostgresRepository) GetLinkByURLHash(ctx context.Context, urlHash []byte) (model.Link, error) {
	const query = `
		SELECT id, short_code, original_url, normalized_url, url_hash, created_at, expires_at, is_active, custom_alias
		FROM links
		WHERE url_hash = $1
		ORDER BY id ASC
		LIMIT 1`

	var link model.Link
	err := r.pool.QueryRow(ctx, query, urlHash).Scan(
		&link.ID,
		&link.ShortCode,
		&link.OriginalURL,
		&link.NormalizedURL,
		&link.URLHash,
		&link.CreatedAt,
		&link.ExpiresAt,
		&link.IsActive,
		&link.CustomAlias,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.Link{}, fmt.Errorf("%w: url hash", model.ErrNotFound)
		}
		return model.Link{}, fmt.Errorf("%w: lookup url hash: %v", model.ErrInternal, err)
	}

	if !bytes.Equal(link.URLHash, urlHash) {
		return model.Link{}, fmt.Errorf("%w: url hash", model.ErrNotFound)
	}

	return link, nil
}

func (r *PostgresRepository) DisableLink(ctx context.Context, shortCode string) error {
	const query = `
		UPDATE links
		SET is_active = FALSE
		WHERE short_code = $1`

	tag, err := r.pool.Exec(ctx, query, shortCode)
	if err != nil {
		return fmt.Errorf("%w: disable link: %v", model.ErrInternal, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: short code %q", model.ErrNotFound, shortCode)
	}

	return nil
}

func (r *PostgresRepository) InsertClickEvent(ctx context.Context, event model.ClickEvent) error {
	const query = `
		INSERT INTO click_events (
			link_id,
			clicked_at,
			ip,
			user_agent,
			referer,
			country_code,
			request_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7)`

	_, err := r.pool.Exec(
		ctx,
		query,
		event.LinkID,
		event.ClickedAt,
		event.IP,
		event.UserAgent,
		event.Referer,
		event.CountryCode,
		event.RequestID,
	)
	if err != nil {
		return fmt.Errorf("%w: insert click event: %v", model.ErrInternal, err)
	}

	return nil
}

func (r *PostgresRepository) Close() {
	r.pool.Close()
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
