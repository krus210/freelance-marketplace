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

## Invariants
- every write goes through the outbox
- only open tasks can be assigned
- task IDs are unique and immutable

## API
Version: 1
| Endpoint | Protocol | Idempotent | SLA p99 |
| --- | --- | --- | --- |
| CreateTask | gRPC | yes | 500ms |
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
- task.created (v1)

**Consumed:**
_None._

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
