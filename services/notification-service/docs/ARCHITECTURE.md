<!-- archspec:managed-region:start -->
<!-- generated from SERVICE_MAP.yaml — do not edit by hand -->

# notification-service — Architecture

**Domain:** notification
**Team:** freelance-marketplace
**Language:** go
**Repo:** https://github.com/krus210/freelance-marketplace/tree/master/services/notification-service
**Owners:** primary @krus210 · oncall @krus210

## Responsibilities
- send job-offer notifications to workers when a match is found
- send arbitrary notifications (by type) to any recipient
- deduplicate incoming match.found events using MatchID as dedup key
- expose a gRPC API for direct notification dispatch by other services
- when match.found has attempt > 0, also send a reassignment notification to client_id
- subscribe to task.failed and notify the task's client

## Invariants
- duplicate match.found events for the same MatchID are silently dropped; REMOVE the TaskID-based fallback dedup — multiple match.found events for the same task_id with different MatchIDs must each be processed independently (reassignment flow)
- task.failed events are deduplicated by task_id (in-memory set) — only the first task.failed per task_id triggers a client notification; prevents double-notify from the two possible task.failed triggers (limit exhausted + snapshot exhausted)
- no PII is persisted — all state is in-memory and lost on restart

## API
Version: 1
| Endpoint | Protocol | Idempotent | SLA p99 |
| --- | --- | --- | --- |
| SendNotification | gRPC | no | not-measured |
| SendOffer | gRPC | no | not-measured |

## Dependencies
### Sync downstream
_None._

### Async downstream
_None._

### Storage
- **in-memory:notification-dedup-store** — owned by this service

## Events
**Published:**
_None._

**Consumed:**
- match.found (≥ v1)
- task.failed (≥ v1)

## Consistency
- **Model:** eventual
- **Bounded aggregate:** notification-service
- **Write path:** direct
- **Read path:** eventual

## Concurrency
- **MemoryNotification** — pessimistic

## Diagrams
- [Context](diagrams/context.mmd)
- [Container](diagrams/container.mmd)
- [Sequence](diagrams/sequence.mmd)

<!-- archspec:managed-region:end -->
