<!-- archspec:managed-region:start -->
<!-- generated from SERVICE_MAP.yaml — do not edit by hand -->

# worker-facade — Architecture

**Domain:** worker
**Team:** marketplace-platform
**Language:** go
**Repo:** https://github.com/krus210/freelance-marketplace/tree/master/services/worker-facade
**Owners:** primary @krus210 · oncall @krus210

## Responsibilities
- aggregate profile, portfolio, and verification data from downstream gRPC services into a single worker response
- serve worker lookup by ID (GetWorker, GetWorkerWithRating)
- serve batch worker lookup by a list of IDs (GetWorkersBatch), applying partial-success semantics on failures
- serve worker search by skills (SearchBySkills), delegating search to portfolio-service and enriching results
- expose a unified gRPC API on port 50054 for all worker data queries

## Invariants
- this service holds no persistent state — all data is fetched live from downstream services
- failed individual workers in batch/search operations are silently skipped (partial-success); no partial error is surfaced to callers
- rating data (average, review count) in GetWorkerWithRating is always returned as zero until rating integration is implemented

## API
Version: 1
| Endpoint | Protocol | Idempotent | SLA p99 |
| --- | --- | --- | --- |
| GetWorker | gRPC | no | not-measured |
| GetWorkersBatch | gRPC | no | not-measured |
| GetWorkerWithRating | gRPC | no | not-measured |
| SearchBySkills | gRPC | no | not-measured |

## Dependencies
### Sync downstream
- **portfolio-service** — timeout TODO, retries 0, fallback `none`
- **verification-service** — timeout TODO, retries 0, fallback `none`
- **worker-profile** — timeout TODO, retries 0, fallback `none`

### Async downstream
_None._

### Storage
_None._

## Events
**Published:**
_None._

**Consumed:**
_None._

## Consistency
- **Model:** eventual
- **Bounded aggregate:** worker-facade
- **Write path:** direct
- **Read path:** eventual

## Concurrency
_No aggregates declared._

## Diagrams
- [Context](diagrams/context.mmd)
- [Container](diagrams/container.mmd)
- [Sequence](diagrams/sequence.mmd)

<!-- archspec:managed-region:end -->
