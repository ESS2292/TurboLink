package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"turbolink/internal/repository"
	"turbolink/internal/util"
)

const defaultSeedCount = 100000

func main() {
	dsn := os.Getenv("POSTGRES_DSN")
	if dsn == "" {
		log.Fatal("POSTGRES_DSN is required")
	}

	count := defaultSeedCount
	if value := os.Getenv("SEED_COUNT"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed <= 0 {
			log.Fatalf("invalid SEED_COUNT: %q", value)
		}
		count = parsed
	}

	ctx := context.Background()
	if err := repository.RunMigrations(ctx, dsn, "./migrations"); err != nil {
		log.Fatalf("run migrations: %v", err)
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()

	ids, err := nextIDs(ctx, pool, count)
	if err != nil {
		log.Fatalf("allocate ids: %v", err)
	}

	batch := &pgx.Batch{}
	now := time.Now().UTC()

	for _, id := range ids {
		originalURL := fmt.Sprintf("https://example.com/items/%d?src=seed", id)
		normalizedURL, err := util.NormalizeURL(originalURL)
		if err != nil {
			log.Fatalf("normalize url: %v", err)
		}

		batch.Queue(`
			INSERT INTO links (
				id,
				short_code,
				original_url,
				normalized_url,
				url_hash,
				created_at,
				expires_at,
				is_active,
				custom_alias
			) VALUES ($1, $2, $3, $4, $5, $6, NULL, TRUE, FALSE)
			ON CONFLICT (short_code) DO NOTHING`,
			id,
			util.EncodeBase62(uint64(id)),
			originalURL,
			normalizedURL,
			util.HashNormalizedURL(normalizedURL),
			now,
		)
	}

	results := pool.SendBatch(ctx, batch)
	defer results.Close()

	for range ids {
		if _, err := results.Exec(); err != nil {
			log.Fatalf("seed insert: %v", err)
		}
	}

	firstCode := util.EncodeBase62(uint64(ids[0]))
	lastCode := util.EncodeBase62(uint64(ids[len(ids)-1]))
	log.Printf("seeded %d links, first_short_code=%s last_short_code=%s", len(ids), firstCode, lastCode)
}

func nextIDs(ctx context.Context, pool *pgxpool.Pool, count int) ([]int64, error) {
	rows, err := pool.Query(ctx, `SELECT nextval('links_id_seq') FROM generate_series(1, $1)`, count)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make([]int64, 0, count)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}

	return ids, rows.Err()
}
