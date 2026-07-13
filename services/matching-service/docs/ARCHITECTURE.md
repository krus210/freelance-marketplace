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
- rank candidates by average rating fetched from review-service gRPC
- persist match results and publish match.found events via in-memory outbox

## Invariants
- CreatePendingIfAbsent + CompleteWithEvent are mutex-protected — duplicate task.created events produce exactly one match
- match.found is only published after the match record is marked completed in the outbox
- no PII leaves this service — only worker_id, worker_name, and match_id are published

## API
Version: 1
| Endpoint | Protocol | Idempotent | SLA p99 |
| --- | --- | --- | --- |
| FindMatch | gRPC | yes | not-measured |
| GetMatchResult | gRPC | no | not-measured |

## Dependencies
### Sync downstream
- **review-service** — timeout TODO, retries 0, fallback `none`
- **skill-analyzer** — timeout TODO, retries 0, fallback `none`
- **worker-facade** — timeout TODO, retries 0, fallback `none`

### Async downstream
_None._

### Storage
- **in-memory:match-store** — owned by this service

## Events
**Published:**
- match.found (v1)

**Consumed:**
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
