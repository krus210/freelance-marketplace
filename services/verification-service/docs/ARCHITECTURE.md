<!-- archspec:managed-region:start -->
<!-- generated from SERVICE_MAP.yaml — do not edit by hand -->

# verification-service — Architecture

**Domain:** verification
**Team:** freelance-marketplace
**Language:** go
**Repo:** https://github.com/krus210/freelance-marketplace
**Owners:** primary @krus210 · oncall @krus210

## Responsibilities
- store and manage worker identity verification records
- verify a worker's identity given a document type and document ID
- return the current verification status for a given worker
- seed initial verification data for known workers on startup

## Invariants
- a worker's verified flag is only set to true after a successful Verify call with a non-empty document type and document ID
- no PII (document IDs) is persisted across restarts — storage is in-memory only
- GetVerificationStatus returns NotFound gRPC error for unknown workers

## API
Version: 1
| Endpoint | Protocol | Idempotent | SLA p99 |
| --- | --- | --- | --- |
| GetVerificationStatus | gRPC | no | not-measured |
| VerifyIdentity | gRPC | yes | not-measured |

## Dependencies
### Sync downstream
_None._

### Async downstream
_None._

### Storage
- **in-memory:verification-records** — owned by this service

## Events
**Published:**
_None._

**Consumed:**
_None._

## Consistency
- **Model:** eventual
- **Bounded aggregate:** verification-service
- **Write path:** direct
- **Read path:** eventual

## Concurrency
- **VerificationRecord** — pessimistic

## Diagrams
- [Context](diagrams/context.mmd)
- [Container](diagrams/container.mmd)
- [Sequence](diagrams/sequence.mmd)

<!-- archspec:managed-region:end -->
