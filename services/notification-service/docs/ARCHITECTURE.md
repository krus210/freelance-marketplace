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
- deduplicate incoming match.found events using MatchID/TaskID as dedup key
- expose a gRPC API for direct notification dispatch by other services

## Invariants
- duplicate match.found events for the same MatchID (or TaskID) are silently dropped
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
