# TurboLink

TurboLink is a Go URL shortener focused on a fast redirect path, explicit infrastructure boundaries, and predictable operational behavior.

## Problem Statement

The service needs to do two things well:

- create short links with deterministic, index-friendly keys
- resolve short links with low latency under read-heavy traffic

That leads to a design with Postgres as the source of truth, Redis on the redirect path, and asynchronous analytics so click recording does not delay redirects.

## Architecture

Core packages:

- `cmd/api`: application bootstrap, migrations, dependency wiring, graceful shutdown
- `cmd/migrate`: explicit migration entrypoint
- `cmd/seed`: deterministic benchmark dataset loader
- `internal/config`: environment-driven configuration and validation
- `internal/http`: HTTP handlers and routing
- `internal/middleware`: request ID, logging, rate limiting, metrics middleware
- `internal/service`: business logic for create and redirect flows
- `internal/repository`: explicit Postgres access and migration runner
- `internal/cache`: explicit Redis cache access
- `internal/analytics`: buffered async click-event worker
- `internal/observability`: Prometheus metrics registry and handler
- `internal/util`: Base62, URL normalization, alias validation
- `migrations`: SQL schema migrations
- `k6`: load-test scripts

Persistence layout:

- `links`: source-of-truth redirect records
- `click_events`: append-only analytics records

## Tech Stack

- Go
- Chi
- Postgres
- Redis
- Prometheus client library
- Docker Compose for local dependencies
- k6 for load testing

## Request Flow

### Create Link

1. `POST /api/v1/links` accepts `original_url`, optional `expires_at`, and optional `custom_alias`.
2. The service validates and normalizes the URL.
3. Postgres allocates the next `links_id_seq` value.
4. If no alias is provided, the ID is Base62-encoded into `short_code`.
5. The full row is inserted into `links`.
6. Redis is warmed with:
   - `link:{short_code} -> original_url`
   - `link_id:{short_code} -> link_id`
7. Any stale negative-cache entry for the same short code is cleared.

### Redirect Path

1. `GET /{shortCode}` checks negative cache first.
2. It checks positive Redis cache next.
3. On cache miss, it falls back to Postgres with exact-match, active-only, expiry-aware lookup.
4. On success, Redis is repopulated.
5. The handler returns `302 Found`.
6. Click analytics are enqueued to an in-process worker without blocking the response.

## Performance Highlights

Current repository state:

- the benchmark harness exists and is runnable
- benchmark scenarios support:
  - baseline: redirect cache disabled
  - optimized: redirect cache and negative caching enabled
- measured benchmark result files are not committed yet because this repository does not currently include captured runtime outputs

Benchmark outputs are written to `benchmarks/results/` when run locally.

## Setup

### Docker Compose

1. Copy the environment file:

```bash
cp .env.example .env
```

2. Start the full stack:

```bash
docker compose up --build
```

3. Validate the service:

```bash
curl http://localhost:8080/health
curl http://localhost:8080/ready
curl http://localhost:8080/metrics
```

The API process runs migrations during startup, so a clean database is bootstrapped automatically.

### Local Run Without Docker

This requires reachable Postgres and Redis instances matching your `.env` values.

```bash
cp .env.example .env
make run
```

## Configuration

Required environment variables:

- `APP_PORT`
- `POSTGRES_DSN`
- `REDIS_ADDR`
- `BASE_URL`

Operational tuning:

- `REDIRECT_CACHE_ENABLED`
- `POSTGRES_MAX_CONNS`
- `POSTGRES_MIN_CONNS`
- `POSTGRES_MAX_CONN_LIFETIME_SECONDS`
- `POSTGRES_MAX_CONN_IDLE_TIME_SECONDS`
- `REDIS_POOL_SIZE`
- `REDIS_MIN_IDLE_CONNS`
- `REDIS_POOL_TIMEOUT_MS`
- `CACHE_TTL_SECONDS`
- `RATE_LIMIT_RPS`
- `RATE_LIMIT_BURST`

Defaults are defined in [.env.example](/Users/emiliostraubel/Desktop/TurboLink/.env.example).

## API Usage

Create a short link:

```bash
curl -X POST http://localhost:8080/api/v1/links \
  -H 'Content-Type: application/json' \
  -d '{"original_url":"https://example.com/products?id=42"}'
```

Create a short link with a custom alias:

```bash
curl -X POST http://localhost:8080/api/v1/links \
  -H 'Content-Type: application/json' \
  -d '{"original_url":"https://example.com/docs","custom_alias":"docs"}'
```

Resolve a short link:

```bash
curl -i http://localhost:8080/10
```

Inspect metrics:

```bash
curl http://localhost:8080/metrics
```

## Testing

Run the full test suite:

```bash
make test
```

Build the service:

```bash
make build
```

Run migrations only:

```bash
make migrate
```

## Benchmarking

Seed deterministic test data:

```bash
make seed ENV_FILE=benchmarks/optimized.env SEED_COUNT=100000
```

Run create benchmark:

```bash
make bench-create SCENARIO=optimized BASE_URL=http://host.docker.internal:8080 RATE=50 DURATION=30s VUS=20 MAX_VUS=200
```

Run redirect benchmark, baseline:

```bash
make run ENV_FILE=benchmarks/baseline.env
make bench-redirect SCENARIO=baseline BASE_URL=http://host.docker.internal:8080 SEED_COUNT=100000 SEED_START_ID=1 RATE=500 DURATION=30s VUS=50 MAX_VUS=500
```

Run redirect benchmark, optimized:

```bash
make run ENV_FILE=benchmarks/optimized.env
make bench-redirect SCENARIO=optimized BASE_URL=http://host.docker.internal:8080 SEED_COUNT=100000 SEED_START_ID=1 RATE=500 DURATION=30s VUS=50 MAX_VUS=500
```

Benchmark summaries are saved as:

- `benchmarks/results/create.<scenario>.json`
- `benchmarks/results/create.<scenario>.txt`
- `benchmarks/results/redirect.<scenario>.json`
- `benchmarks/results/redirect.<scenario>.txt`

## Documentation

- [performance.md](/Users/emiliostraubel/Desktop/TurboLink/docs/performance.md): performance model, benchmark method, and operational bottlenecks
- [decisions.md](/Users/emiliostraubel/Desktop/TurboLink/docs/decisions.md): engineering tradeoffs and design rationale

## Future Improvements

- add container-backed integration tests for Postgres and Redis
- replace the in-process analytics worker with Kafka or Redis Streams for durability
- batch click-event inserts under sustained load
- add migration rollback automation to developer workflows
- separate redirect-path metrics from API-path metrics with tighter SLO-oriented labels
