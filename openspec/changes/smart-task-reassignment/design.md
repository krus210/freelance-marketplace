## Context

The current matching flow is linear: `task.created` → matching-service picks the top-rated worker → `match.found` → notification-service sends an offer (stub). There is no rejection handling, no candidate list reuse, no geo-based ranking, and no client notification. The task-service has `ReassignmentCount` and `TaskStatusFailed` as unused constants. The geo-service has `GetDistance` and `GetDistancesBatch` RPCs available but not wired into any matching logic.

See `proposal.md` for the problem statement and scope.

## Goals / Non-Goals

**Goals:**
- Automated reassignment on freelancer rejection, using cached candidates
- Geo-based tiebreaking when candidate ratings are equal
- 3-attempt reassignment limit enforced by task-service
- Client notified on reassignment and on final failure

**Non-Goals:**
- Persisting candidate lists or task state beyond in-memory (no database changes)
- Re-running the full matching pipeline on rejection (cached list is reused)
- Worker availability checks beyond the cached candidate list
- Changing the notification delivery channels (still log-only stubs)

## Decisions

### 1. Rejection event origin: notification-service publishes `offer.rejected`

**Decision:** The `RejectOffer` RPC lives in notification-service (it already owns the offer lifecycle stub). When called, it publishes `offer.rejected` to NATS.

**Rationale:** notification-service is the only service that currently has any concept of "offers" (via `SendOffer`). Adding `RejectOffer` here keeps the offer lifecycle cohesive. The NATS event decouples the rejection from the reassignment logic.

**Alternatives considered:**
- A new `assignment-service` — overkill for this scope
- task-service publishes rejection — task-service has no NATS subscriptions and no offer concept

**Layer mapping:**
- `handler/grpc.go` — new `RejectOffer` RPC handler
- `usecase/notification.go` — new `RejectOffer` use case method
- `infra/subscriber.go` — no change (subscriber already exists for `match.found`)
- `domain/models.go` — new `OfferRejectedEvent` struct

### 2. Candidate list caching in matching-service repository

**Decision:** The matching-service repository stores the full ranked candidate list (up to 10) alongside the current `MatchResult`. A new `MatchCandidate` domain field `City` (string) is added for geo lookup.

**Rationale:** Re-running the full matching pipeline (skill analysis → worker search → rating fetch) on every rejection would be slow and wasteful. Caching the top-10 list at initial match time enables O(1) next-candidate selection.

**Layer mapping:**
- `repository/memory.go` — new `candidates map[string][]MatchCandidate` field; `StoreCandidates(taskID, candidates)` and `GetCandidates(taskID)` methods
- `domain/models.go` — `MatchCandidate` gains `City` field; new `RejectedWorkerIDs []string` on `MatchResult`
- `usecase/matching.go` — `ProcessTaskCreated` stores candidates after ranking; new `ProcessRejection(taskID, workerID)` method

### 3. Geo tiebreaking: matching-service calls geo-service via gateway

**Decision:** matching-service gets a new `GeoGateway` that calls `geo-service.GetDistancesBatch`. When candidates have equal ratings, distances to the task city are computed and used as secondary sort key.

**Rationale:** geo-service already has `GetDistancesBatch` — we just need to wire it in. Batch call is more efficient than per-candidate calls when multiple candidates share the same rating.

**Layer mapping:**
- `gateway/geo.go` — new gateway implementing `GeoUseCase` interface, calls `geo-service.GetDistancesBatch`
- `usecase/matching.go` — ranking logic calls `GeoGateway` when rating ties detected
- `main.go` — wire `GeoGateway` into `MatchingUseCase`

### 4. Reassignment count and limit: task-service enforces via `RecordRejection` RPC

**Decision:** matching-service calls `task-service.RecordRejection(taskID)` via a new gRPC RPC. task-service increments `ReassignmentCount`, checks if >= 3, and if so sets status to `failed` and publishes `task.match_failed` via outbox.

**Rationale:** task-service owns the `ReassignmentCount` field and `TaskStatusFailed` constant. Keeping the counter and limit enforcement in task-service avoids distributed state and keeps the single source of truth for task status.

**Layer mapping (task-service):**
- `handler/grpc.go` — new `RecordRejection` RPC handler
- `usecase/task.go` — new `RecordRejection` method; `TaskRepository` interface gains `IncrementReassignmentCount(taskID) (count int32, limitReached bool)` method
- `repository/memory.go` — `IncrementReassignmentCount` implementation; publishes `task.match_failed` outbox event when limit reached
- `domain/models.go` — no change (fields already exist)
- `infra/outbox.go` — no change (existing outbox publisher handles new subject)

### 5. Reassignment flow: matching-service publishes `task.reassigned` after selecting next candidate

**Decision:** After matching-service selects the next candidate and calls `task-service.RecordRejection`, it publishes `task.reassigned` to NATS (via outbox) with `task_id`, `new_worker_id`, `new_worker_name`, `reassignment_count`, and `client_id`.

**Rationale:** notification-service subscribes to `task.reassigned` to send client notifications. The outbox pattern ensures at-least-once delivery, consistent with existing `match.found` flow.

**Layer mapping (matching-service):**
- `repository/memory.go` — `CompleteWithEvent` already supports outbox; new subject `task.reassigned`
- `infra/outbox.go` — no change (existing publisher handles any subject)
- `usecase/matching.go` — after selecting next candidate, calls `CompleteWithEvent` with `task.reassigned` payload

### 6. Client notification: notification-service subscribes to `task.reassigned` and `task.match_failed`

**Decision:** notification-service adds two new NATS subscribers. On `task.reassigned`, it calls `SendClientNotification` to the client. On `task.match_failed`, it calls `SendClientNotification` with a failure message.

**Rationale:** notification-service already has the NATS subscriber pattern and `SendNotification` RPC. Adding two more subscriptions and a `SendClientNotification` RPC is a natural extension.

**Layer mapping (notification-service):**
- `infra/subscriber.go` — new `SubscribeTaskReassigned` and `SubscribeTaskMatchFailed` methods
- `usecase/notification.go` — new `HandleTaskReassigned` and `HandleTaskMatchFailed` methods; new `SendClientNotification` RPC handler
- `domain/models.go` — new `TaskReassignedEvent` and `TaskMatchFailedEvent` structs
- `handler/grpc.go` — new `SendClientNotification` RPC

### 7. Proto changes summary

| Service | New/Changed | Details |
|---------|-------------|---------|
| `matching/v1/matching.proto` | New RPC `GetNextCandidate` | Returns next best candidate from cached list |
| `matching/v1/matching.proto` | `FindMatchRequest` gains `reassignment_count` | For context on re-match calls |
| `notification/v1/notification.proto` | New RPC `RejectOffer` | Freelancer rejects an offer |
| `notification/v1/notification.proto` | New RPC `SendClientNotification` | Send notification to client |
| `task/v1/task.proto` | New RPC `RecordRejection` | Increment reassignment count, check limit |
| `task/v1/task.proto` | `Task` message already has `reassignment_count` | No change needed |

### 8. NATS subjects summary

| Subject | Publisher | Subscriber(s) | Payload |
|---------|-----------|---------------|---------|
| `offer.rejected` | notification-service | matching-service | `{task_id, worker_id, reason}` |
| `task.reassigned` | matching-service | notification-service | `{task_id, new_worker_id, new_worker_name, reassignment_count, client_id}` |
| `task.match_failed` | task-service | notification-service | `{task_id, client_id, reassignment_count}` |

### 9. End-to-end flow diagram

```
┌──────────────┐                    ┌──────────────────┐                    ┌───────────────────┐
│ task-service │                    │ matching-service │                    │ notification-svc  │
│              │                    │                  │                    │                   │
│  CreateTask  │───task.created───▶ │  ProcessMatch    │───match.found────▶ │  SendOffer        │
│              │                    │  CacheTop10      │                    │  (stub)           │
│              │                    │                  │                    │                   │
│              │                    │                  │◀──offer.rejected───│  RejectOffer      │
│              │                    │                  │                    │  (publishes event)│
│              │                    │  SelectNext      │                    │                   │
│              │◀──RecordRejection──│  (geo tiebreak)  │                    │                   │
│  Incr count  │                    │                  │                    │                   │
│  Check limit │                    │──task.reassigned─▶                    │  NotifyClient     │
│              │                    │                  │                    │                   │
│  If limit:   │                    │                  │                    │                   │
│  Set FAILED  │──task.match_failed─▶                    │  NotifyClient     │
│              │                    │                  │                    │  (failure msg)    │
└──────────────┘                    └──────────────────┘                    └───────────────────┘
```

## Risks / Trade-offs

| Risk | Mitigation |
|------|-----------|
| **Stale candidate data** — cached candidates may become unavailable between initial match and reassignment | Acceptable for current in-memory scope; future persistence layer can add availability checks |
| **Geo-service latency** — `GetDistancesBatch` call adds latency to reassignment path | Batch call minimizes round trips; only called when rating ties exist (not every rejection) |
| **Duplicate rejections** — same worker rejects twice for same task | `RejectedWorkerIDs` tracking on `MatchResult` prevents re-offering; idempotency check in `RejectOffer` |
| **NATS event ordering** — `offer.rejected` may arrive before `match.found` for edge cases | matching-service drops rejection for unknown task (logs warning); no crash |
| **In-memory data loss** — all state is lost on restart | Acceptable for current scope; future persistence layer addresses this |
| **No worker-facade city data** — worker search may not return city field | Worker-facade proto may need `city` field added to `WorkerInfo`; if unavailable, geo tiebreak skips for that candidate |
