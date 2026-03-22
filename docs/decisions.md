# Decisions

## Scope

This document explains the main engineering decisions in TurboLink, why they were taken, and what alternatives were considered.

## 1. Postgres As Source Of Truth

Decision:

- store canonical link state and analytics in Postgres

Why:

- strong consistency for link creation
- simple operational model
- explicit SQL and transaction semantics
- good fit for indexed exact-match lookups and append-heavy click events

Alternatives considered:

- Redis-only persistence
  - rejected because durability and operational recovery become weaker
- document store
  - rejected because the access patterns are simple and relational indexing is sufficient

## 2. Sequence-Backed IDs With Base62 Encoding

Decision:

- allocate numeric IDs from `links_id_seq`
- derive `short_code` from Base62 by default

Why:

- collision-free without retry loops
- index-friendly write pattern
- simple implementation and reversibility
- avoids random-key generation on the critical write path

Alternatives considered:

- random strings
  - rejected because uniqueness needs retries or pre-checks
  - degrades index locality
- ULID/UUID-based public codes
  - rejected because codes are longer and less practical for a shortener

## 3. Optional Custom Aliases

Decision:

- support caller-provided aliases under validation rules

Why:

- necessary for human-readable and branded links
- implemented without changing the primary-key strategy

Tradeoff:

- aliases give up the default monotonic code-generation property
- uniqueness is still enforced by the existing `short_code` constraint

## 4. Redis On The Redirect Path

Decision:

- place Redis in front of Postgres for redirect lookups

Why:

- redirect traffic is the dominant latency-sensitive path
- repeated exact-match lookups are a strong cache fit
- reduces database load on hot links

Alternatives considered:

- Postgres-only redirects
  - simpler, but slower and less resilient under read-heavy traffic
- CDN-only caching
  - useful later, but not a replacement for authoritative application-layer lookup logic

## 5. Negative Caching

Decision:

- cache misses for nonexistent short codes

Why:

- protects Postgres from repeated misses
- useful under enumeration attempts and typo traffic

Tradeoff:

- requires careful invalidation when a previously missing code is later created
- the implementation explicitly clears stale miss entries on create and successful DB resolution

## 6. Async Analytics

Decision:

- record clicks through a buffered in-process worker

Why:

- click persistence should not delay redirects
- simple implementation with a clear replacement boundary

Tradeoff:

- if the process crashes or the buffer is full, some analytics events may be lost
- that is accepted for now because redirect latency is prioritized over guaranteed analytics durability

Alternatives considered:

- synchronous analytics writes
  - rejected because they directly increase redirect latency
- Kafka or Redis Streams immediately
  - deferred because they add infrastructure complexity not required for the current scope

## 7. Explicit Repository And Cache Layers

Decision:

- keep SQL and Redis access in dedicated packages with explicit methods

Why:

- keeps handlers thin
- makes service logic testable
- avoids hidden ORM behavior and generated query magic

Alternatives considered:

- ORM-heavy approach
  - rejected because the queries are small, explicit, and performance-sensitive

## 8. Redis-Based Rate Limiting For Link Creation

Decision:

- rate-limit only `POST /api/v1/links`
- use a Redis-backed token bucket keyed by client IP

Why:

- protects write-heavy create traffic without touching the redirect path
- maps naturally to `RATE_LIMIT_RPS` and `RATE_LIMIT_BURST`

Tradeoff:

- if Redis is unavailable, the limiter fails open by design
- availability is preferred over refusing all create traffic on limiter failure

## 9. Startup Migrations

Decision:

- run SQL migrations during service startup

Why:

- local and Compose startup work without a separate migration step
- reduces the chance of starting against an unmigrated database in development

Tradeoff:

- production deployments may eventually prefer a separate migration job for stricter rollout control

## 10. Benchmark Toggle For Honest Comparisons

Decision:

- introduce `REDIRECT_CACHE_ENABLED` so baseline and optimized redirect runs can be compared honestly

Why:

- disabling cache behavior is the simplest way to produce a real before/after measurement using the same codebase
- avoids benchmarking a “baseline” that still benefits from warmed Redis

## Summary

TurboLink is designed around a narrow principle:

- keep the redirect path simple, observable, and cheap
- push non-critical work off that path
- use explicit components instead of hidden abstractions

The result is not the most feature-rich design, but it is easy to reason about, test, benchmark, and extend.
