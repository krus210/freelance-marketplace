<!-- archspec:managed-region:start -->
<!-- generated from SERVICE_MAP.yaml — do not edit by hand -->

# review-service — Architecture

**Domain:** reviews
**Team:** marketplace
**Language:** go
**Repo:** https://github.com/krus210/freelance-marketplace
**Owners:** primary @krus210 · oncall @krus210

## Responsibilities
- serve gRPC queries for worker reviews by worker_id
- compute and return average rating and review count per worker
- return review list enriched with author info per worker
- validate that review ratings are within the accepted range (1–5)
- seed in-memory review store at startup for test/demo data

## Invariants
- rating value must be in range [1, 5] — validated by domain.ValidateRating
- all endpoints are read-only — no write operations are exposed
- no PII leaves this service (author names are display names only)

## API
Version: 1
| Endpoint | Protocol | Idempotent | SLA p99 |
| --- | --- | --- | --- |
| GetAverageRating | gRPC | no | not-measured |
| GetReviews | gRPC | no | not-measured |
| GetReviewsWithAuthorInfo | gRPC | no | not-measured |

## Dependencies
### Sync downstream
_None._

### Async downstream
_None._

### Storage
- **in-memory:review-store** — owned by this service

## Events
**Published:**
_None._

**Consumed:**
_None._

## Consistency
- **Model:** eventual
- **Bounded aggregate:** review-service
- **Write path:** direct
- **Read path:** eventual

## Concurrency
- **MemoryReview** — pessimistic

## Diagrams
- [Context](diagrams/context.mmd)
- [Container](diagrams/container.mmd)
- [Sequence](diagrams/sequence.mmd)

<!-- archspec:managed-region:end -->
