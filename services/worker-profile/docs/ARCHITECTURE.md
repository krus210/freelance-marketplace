<!-- archspec:managed-region:start -->
<!-- generated from SERVICE_MAP.yaml — do not edit by hand -->

# worker-profile — Architecture

**Domain:** worker-identity
**Team:** freelance-team
**Language:** go
**Repo:** https://github.com/krus210/freelance-marketplace
**Owners:** primary @krus210 · oncall @krus210

## Responsibilities
- store and serve canonical worker identity data (name, skills, location, contact info)
- retrieve worker profiles by ID
- search workers by city and region (case-insensitive, empty-means-match-all semantics)
- update worker profiles via upsert
- seed fixture profiles for local development and testing

## Invariants
- Skills slice is always deep-copied on read and write to prevent shared-state mutation
- SearchByPersonalData treats empty city/region as match-all (not as filter-out-unset)
- HasSkill comparison is case-sensitive by design (domain purity)
- Update is an upsert — no not-found error is returned for missing IDs
- No PII leaves this service boundary except via the declared gRPC API

## API
Version: 1
| Endpoint | Protocol | Idempotent | SLA p99 |
| --- | --- | --- | --- |
| GetProfile | gRPC | no | not-measured |
| SearchByPersonalData | gRPC | no | not-measured |
| UpdateProfile | gRPC | yes | not-measured |

## Dependencies
### Sync downstream
_None._

### Async downstream
_None._

### Storage
- **in-memory:worker-profile-store** — owned by this service

## Events
**Published:**
_None._

**Consumed:**
_None._

## Consistency
- **Model:** eventual
- **Bounded aggregate:** WorkerProfile
- **Write path:** direct
- **Read path:** eventual

## Concurrency
- **WorkerProfile** — pessimistic

## Diagrams
- [Context](diagrams/context.mmd)
- [Container](diagrams/container.mmd)
- [Sequence](diagrams/sequence.mmd)

<!-- archspec:managed-region:end -->
