<!-- archspec:managed-region:start -->
<!-- generated from SERVICE_MAP.yaml — do not edit by hand -->

# task-service — Architecture

**Domain:** tasks
**Team:** freelance-team
**Language:** go
**Repo:** https://github.com/krus210/freelance-marketplace
**Owners:** primary @krus210 · oncall @krus210

## Responsibilities
- create and persist freelance tasks
- retrieve tasks by ID
- list all tasks
- publish task.created events via outbox
- enforce task status transitions
- decline task offers and trigger re-matching via outbox event
- fail task after 3 reassignments or when matching snapshot is exhausted
- track assigned worker by consuming match.found events
- validate city_id is present on CreateTask; reject with INVALID_ARGUMENT if absent

## Invariants
- every write goes through the outbox
- only open tasks can be assigned
- task IDs are unique and immutable
- task can only be declined by its currently assigned worker (AssignedWorkerID must match)
- offer.declined is not emitted when reassignment_count >= 3; task.failed is emitted instead
- task.Status transitions: open → assigned (via match.found), assigned → open (via offer.declined), assigned/open → failed

## API
Version: 1
| Endpoint | Protocol | Idempotent | SLA p99 |
| --- | --- | --- | --- |
| CreateTask | gRPC | yes | 500ms |
| DeclineOffer | gRPC | yes | 500ms |
| GetTask | gRPC | no | not-measured |
| ListTasks | gRPC | no | 100ms |

## Dependencies
### Sync downstream
_None._

### Async downstream
_None._

### Storage
- **in-memory:task-store** — owned by this service

## Events
**Published:**
- offer.declined (v1)
- task.created (v1)
- task.failed (v1)

**Consumed:**
- match.exhausted (≥ v1)
- match.found (≥ v1)

## Consistency
- **Model:** eventual
- **Bounded aggregate:** task
- **Write path:** outbox
- **Read path:** eventual

## Concurrency
- **task** — optimistic

## Diagrams
- [Context](diagrams/context.mmd)
- [Container](diagrams/container.mmd)
- [Sequence](diagrams/sequence.mmd)

<!-- archspec:managed-region:end -->
