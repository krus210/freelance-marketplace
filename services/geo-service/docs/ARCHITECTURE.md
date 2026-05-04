<!-- archspec:managed-region:start -->
<!-- generated from SERVICE_MAP.yaml — do not edit by hand -->

# geo-service — Architecture

**Domain:** geo
**Team:** freelance-team
**Language:** go
**Repo:** github.com/sskorolev/freelance-marketplace
**Owners:** primary @krus210 · oncall @krus210

## Responsibilities
- serve geo lookup queries for cities by identifier
- serve geo lookup queries for regions by identifier
- resolve timezone for a given city
- compute geodesic distance between two cities using Haversine formula
- compute geodesic distances for a batch of city pairs

## Invariants
- all endpoints are read-only — no mutations accepted
- no PII leaves this service
- city and region data is loaded at startup and never mutated at runtime

## API
Version: 1
| Endpoint | Protocol | Idempotent | SLA p99 |
| --- | --- | --- | --- |
| GetCity | gRPC | no | not-measured |
| GetDistance | gRPC | no | not-measured |
| GetDistancesBatch | gRPC | no | not-measured |
| GetRegion | gRPC | no | not-measured |
| GetTimezone | gRPC | no | not-measured |

## Dependencies
### Sync downstream
_None._

### Async downstream
_None._

### Storage
- **in-memory:geo-data-store** — owned by this service

## Events
**Published:**
_None._

**Consumed:**
_None._

## Consistency
- **Model:** eventual
- **Bounded aggregate:** city
- **Write path:** direct
- **Read path:** eventual

## Concurrency
_No aggregates declared._

## Diagrams
- [Context](diagrams/context.mmd)
- [Container](diagrams/container.mmd)
- [Sequence](diagrams/sequence.mmd)

<!-- archspec:managed-region:end -->
