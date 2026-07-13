<!-- archspec:managed-region:start -->
<!-- generated from SERVICE_MAP.yaml — do not edit by hand -->

# portfolio-service — Architecture

**Domain:** portfolio
**Team:** freelance-marketplace
**Language:** go
**Repo:** https://github.com/krus210/freelance-marketplace
**Owners:** primary @krus210 · oncall @krus210

## Responsibilities
- serve portfolio items for a given worker by worker ID
- search portfolio items by skills (case-insensitive, with configurable limit)
- return completed tasks with a total count for a given worker

## Invariants
- all endpoints are read-only — no writes or mutations are performed
- skill search is case-insensitive
- search results are capped by caller-supplied limit (default 50)

## API
Version: 1
| Endpoint | Protocol | Idempotent | SLA p99 |
| --- | --- | --- | --- |
| GetCompletedTasks | gRPC | no | not-measured |
| GetPortfolio | gRPC | no | not-measured |
| SearchBySkills | gRPC | no | not-measured |

## Dependencies
### Sync downstream
_None._

### Async downstream
_None._

### Storage
- **in-memory:portfolio-memory-store** — owned by this service

## Events
**Published:**
_None._

**Consumed:**
_None._

## Consistency
- **Model:** eventual
- **Bounded aggregate:** portfolio-service
- **Write path:** direct
- **Read path:** eventual

## Concurrency
_No aggregates declared._

## Diagrams
- [Context](diagrams/context.mmd)
- [Container](diagrams/container.mmd)
- [Sequence](diagrams/sequence.mmd)

<!-- archspec:managed-region:end -->
