<!-- archspec:managed-region:start -->
<!-- generated from SERVICE_MAP.yaml — do not edit by hand -->

# matching-service — Architecture

**Domain:** matching
**Team:** platform
**Language:** go
**Repo:** https://github.com/krus210/freelance-marketplace/tree/master/services/matching-service
**Owners:** primary @krus210 · oncall @krus210

## Responsibilities
- consume task.created NATS events and trigger worker matching pipeline
- extract required skills from task description via skill-analyzer gRPC
- search candidate workers by skills via worker-facade gRPC (limit 10)
- rank candidates by average rating; use geo distance (GetDistancesBatch) as tie-breaker for equal ratings
- persist match results and publish match.found events via in-memory outbox
- reuse candidate snapshot from initial match.found on all reassignment attempts; never re-run the pipeline
- consume offer.declined events and dispatch next candidate from snapshot
- publish match.exhausted when snapshot has no candidate at the requested attempt index

## Invariants
- CreatePendingIfAbsent + CompleteWithEvent are mutex-protected — duplicate task.created events produce exactly one match
- match.found is only published after the match record is marked completed in the outbox
- no PII leaves this service — only worker_id, worker_name, and match_id are published
- candidate snapshot is taken once at task.created processing time and reused for all subsequent reassignment attempts; the pipeline (SkillAnalyzer + WorkerSearcher + RatingProvider + GeoDistanceProvider) is never re-run on offer.declined
- per-attempt dedup key is (task_id, attempt) via CreateAttemptPendingIfAbsent — this is a NEW MatchRepository method

## API
Version: 1
| Endpoint | Protocol | Idempotent | SLA p99 |
| --- | --- | --- | --- |
| FindMatch | gRPC | yes | not-measured |
| GetMatchResult | gRPC | no | not-measured |

## Dependencies
### Sync downstream
- **geo-service** — timeout 3s, retries 0, fallback `if geo-service call fails, log warning and use worker_id as stable secondary sort (city_id is always present on the task, so this covers only geo-service unavailability, not missing city_id)`
- **review-service** — timeout 5s, retries 0, fallback `none`
- **skill-analyzer** — timeout 5s, retries 0, fallback `none`
- **worker-facade** — timeout 5s, retries 0, fallback `none`

### Async downstream
_None._

### Storage
- **in-memory:match-store** — owned by this service

## Events
**Published:**
- match.exhausted (v1)
- match.found (v1)

**Consumed:**
- offer.declined (≥ v1)
- task.created (≥ v1)

## Consistency
- **Model:** eventual
- **Bounded aggregate:** matching-service
- **Write path:** outbox
- **Read path:** eventual

## Concurrency
- **MemoryMatch** — optimistic

## Diagrams
- [Context](diagrams/context.mmd)
- [Container](diagrams/container.mmd)
- [Sequence](diagrams/sequence.mmd)

<!-- archspec:managed-region:end -->
