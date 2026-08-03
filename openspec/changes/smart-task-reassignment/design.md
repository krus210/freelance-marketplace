## Context

The current event chain is one-directional and terminates at notification:

```
task-service ──(task.created)──▶ matching-service ──(match.found)──▶ notification-service
```

task-service has unused domain placeholders (`TaskStatusFailed`, `Task.Assign()`, `AssignedWorkerID`, `ReassignmentCount`) and no `gateway/` layer (zero outbound gRPC). worker-facade has no `infra/` layer (no NATS integration). matching-service has a `city` parameter in `ProcessTaskCreated` that is received but never used — a dead parameter. The `WorkerInfo` domain type drops `CityID` during gateway mapping even though the worker-facade proto response includes it. geo-service exposes `GetDistancesBatch` which is not called by any service. notification-service drops the `body` field from `SendNotificationRequest` in its handler-to-usecase mapping.

See proposal.md for motivation and scope.

## Goals / Non-Goals

**Goals:**
- Close the feedback loop: rejection → re-match → re-offer, fully event-driven via NATS
- Add distance as a tie-breaker for equal ratings in reassignment matching only
- Enforce a maximum of 3 reassignments with a clean failure state
- Detect candidate exhaustion and treat it as terminal failure
- Notify the client on every reassignment and on terminal failure
- Stay within the existing Clean Architecture / DDD layer boundaries

**Non-Goals:**
- Offer acceptance flow (freelancer accepting a task) — future work
- Introducing an "offered" task status — the task remains "open" throughout
- Distance-based ranking for initial matching — initial matching stays rating-only
- Persisting state across restarts — in-memory stores remain as-is
- Real notification delivery (email/push/SMS) — logging remains the delivery mechanism
- Batch average rating retrieval from review-service — one call per worker remains

## Decisions

### D1: worker-facade owns RejectOffer RPC and publishes offer.rejected via new infra layer

**Layer mapping:**
- `proto/worker-facade/v1/facade.proto` — add `RejectOffer` RPC, `RejectOfferRequest{task_id, worker_id}`, `RejectOfferResponse{success}`
- `domain/models.go` — no new types needed; rejection is a thin command
- `usecase/facade.go` — add `RejectOffer(taskID, workerID string) bool` method; `RejectOfferer` interface declared in usecase for the infra dependency
- `handler/grpc.go` — add `RejectOffer` handler, extend `FacadeUseCase` interface
- `infra/outbox_publisher.go` (NEW) — NATS publisher for `offer.rejected`; `OutboxWriter` interface declared in usecase
- `repository/memory.go` — add outbox queue for worker-facade (first outbox usage in this service)
- `main.go` — connect to NATS, wire outbox publisher goroutine

**Rationale:** worker-facade is the freelancer-facing service. Rejecting an offer is a freelancer action. The alternative (putting `RejectOffer` on task-service) mixes freelancer-facing concerns into the task lifecycle service and would require task-service to have a public API for freelancer actions.

**Alternative considered:** A new `offer-service` to own the offer lifecycle. Rejected because the repo convention is to extend existing services, and worker-facade is the natural home for freelancer-facing operations.

**NATS subject:** `offer.rejected` — payload: `{"task_id": "...", "worker_id": "..."}`

**gRPC method:** `RejectOffer(R RejectOfferRequest) returns (RejectOfferResponse)` on `WorkerFacadeService`

### D2: task-service subscribes to offer.rejected and owns reassignment state

**Layer mapping:**
- `domain/models.go` — add `RejectedWorkerIDs []string` field to `Task`; add `Reject(workerID string) error` method that appends to `RejectedWorkerIDs`, increments `ReassignmentCount`, and returns an error if the worker was already rejected (duplicate detection); add `Fail() error` method that sets status to `failed` with guard `status == "open"`
- `usecase/task.go` — add `HandleOfferRejected(taskID, workerID string)` method; add `HandleMatchNotFound(taskID string)` method; `EventPublisher` interface (wrapping the outbox write) declared in usecase
- `handler/grpc.go` — no new gRPC methods (rejection handling is event-driven, not RPC-driven)
- `gateway/` — NOT needed (task-service still makes zero outbound gRPC calls)
- `infra/subscriber.go` (NEW) — NATS subscriber for `offer.rejected` and `match.not_found`; defines `OfferRejectedHandler` and `MatchNotFoundHandler` interfaces
- `repository/memory.go` — add `Update(task *domain.Task) error` method (currently only has `CreateWithEvent` and reads); add `UpdateWithEvent(task, subject, payload)` for atomic update + outbox write
- `main.go` — wire NATS subscriber alongside existing outbox publisher

**Rationale:** The reassignment count and failure transition are task domain rules. They belong in the task aggregate. task-service already has the outbox pattern and NATS connection for publishing; adding a subscription is the minimal extension.

**NATS subjects consumed:** `offer.rejected`, `match.not_found`

**NATS subjects published:** `task.rejected` — payload: `{"task_id", "description", "city", "rejected_worker_ids", "reassignment_count"}`; `task.failed` — payload: `{"task_id", "client_id", "reason"}`

**Domain logic for `Reject(workerID)`:**
1. If `workerID` already in `RejectedWorkerIDs` → return error (duplicate, caller ignores)
2. Append `workerID` to `RejectedWorkerIDs`
3. Increment `ReassignmentCount`
4. If `ReassignmentCount > maxReassignments (3)` → set `Status = "failed"`, caller publishes `task.failed`
5. Else → caller publishes `task.rejected`

**No new gRPC methods on task-service.**

### D3: matching-service subscribes to task.rejected and runs reassignment matching with geo distance

**Layer mapping:**
- `domain/models.go` — add `CityID` field to `WorkerInfo`; add `ReassignmentEvent` struct (`TaskID`, `Description`, `City`, `RejectedWorkerIDs`, `ReassignmentCount`); add `MatchNotFoundEvent` struct (`TaskID`, `Reason`)
- `usecase/matching.go` — add `DistanceProvider` interface to the usecase's dependencies; add `ProcessReassignment(taskID, description, city string, rejectedWorkerIDs []string)` method; modify ranking sort to use distance tie-breaker only in the reassignment path
- `gateway/geo.go` (NEW) — gRPC client to geo-service `:50060`; implements `DistanceProvider` interface; calls `GetDistancesBatch` with `[]CityPair{taskCity, workerCity}` for all candidates
- `gateway/worker_facade.go` — fix `WorkerInfo` mapping to include `CityID` from the proto `Worker.city_id` field
- `infra/subscriber.go` — add subscription for `task.rejected` alongside existing `task.created` subscription
- `infra/outbox.go` — extend to publish `match.not_found` in addition to `match.found`
- `repository/memory.go` — modify `CreatePendingIfAbsent` to support reassignment rounds (use `task_id + reassignment_count` as the key, or add a `CreateReassignment` path)
- `main.go` — dial geo-service `:50060`, wire geo gateway, pass to usecase

**Rationale:** The distance tie-breaker is a reassignment-only concern. By keeping it in a separate `ProcessReassignment` method, the initial `ProcessTaskCreated` path remains untouched and does not incur geo-service calls. The `DistanceProvider` interface follows the same dependency-inversion pattern as `RatingProvider` and `SkillAnalyzer`.

**Alternative considered:** Adding distance to initial matching as well. Rejected per user decision — initial matching stays rating-only.

**Alternative considered:** Using `GetDistance` (single pair) in a loop vs. `GetDistancesBatch` (all pairs at once). Chose batch to reduce gRPC round-trips from N to 1.

**NATS subjects consumed:** `task.created` (existing), `task.rejected` (new)

**NATS subjects published:** `match.found` (existing), `match.not_found` (new) — payload: `{"task_id", "reason"}`

**gRPC methods called (new):** `GeoService.GetDistancesBatch` on geo-service `:50060`

**No new gRPC methods exposed on matching-service.**

### D4: notification-service subscribes to task.rejected and task.failed for client notifications

**Layer mapping:**
- `domain/models.go` — add `TaskRejectedEvent` struct (`TaskID`, `ClientID`, `ReassignmentCount`); add `TaskFailedEvent` struct (`TaskID`, `ClientID`, `Reason`)
- `usecase/notification.go` — add `HandleTaskRejected(event)` and `HandleTaskFailed(event)` methods; fix `SendNotification` signature to accept `body` parameter
- `handler/grpc.go` — fix `SendNotification` handler to pass `body` from proto request to usecase; extend `NotificationUseCase` interface
- `infra/subscriber.go` — add subscriptions for `task.rejected` and `task.failed` alongside existing `match.found`
- `main.go` — no new wiring beyond passing the usecase to the new subscriber handlers

**Rationale:** notification-service already subscribes to `match.found` and has the `SendNotification` RPC. Adding two more subscriptions is the minimal extension. The `body` field fix is a bug fix that makes the existing `SendNotification` usable for meaningful client messages.

**NATS subjects consumed:** `match.found` (existing), `task.rejected` (new), `task.failed` (new)

**No new gRPC methods exposed or called.**

### D5: api-gateway exposes HTTP route for RejectOffer

**Layer mapping:**
- `handler/http.go` — add `POST /api/tasks/reject` handler that parses `task_id` and `worker_id` from the request body, calls worker-facade's `RejectOffer` via the existing gRPC client
- `gateway/facade.go` — add `RejectOffer(taskID, workerID string) (bool, error)` method wrapping the gRPC call
- `main.go` — register the new HTTP route

**Rationale:** api-gateway already has a gRPC client to worker-facade and an HTTP layer. Adding one route is minimal.

**No proto change on api-gateway** — uses the existing `WorkerFacadeServiceClient` which will pick up the new `RejectOffer` method after proto regeneration.

### D6: Duplicate rejection detection via RejectedWorkerIDs list in task domain

The `Task.Reject(workerID)` method checks if `workerID` is already in `RejectedWorkerIDs`. If so, it returns a sentinel error that the usecase catches and logs without taking further action. This prevents double-counting from duplicate NATS events or double-clicks.

**Alternative considered:** Using a `status` field transition (e.g., "rejecting"). Rejected — adds complexity without value. The list check is simpler and sufficient.

### D7: Candidate exhaustion via match.not_found event from matching-service

When matching-service filters out all rejected workers and zero candidates remain, it publishes `match.not_found` instead of `match.found`. task-service subscribes to `match.not_found` and transitions the task to `failed` regardless of `ReassignmentCount`.

**Alternative considered:** matching-service publishes `match.found` with an empty candidate list. Rejected — a separate event is clearer and allows task-service to distinguish "no match" from "match with empty data" (which would be a bug).

## Complete NATS Subject Map

| Subject | Publisher | Subscriber | Payload Fields |
|---|---|---|---|
| `task.created` | task-service (existing) | matching-service (existing) | `task_id`, `description`, `client_id`, `city` |
| `match.found` | matching-service (existing) | notification-service (existing) | `task_id`, `worker_id`, `worker_name`, `match_id` |
| `offer.rejected` | worker-facade (new) | task-service (new) | `task_id`, `worker_id` |
| `task.rejected` | task-service (new) | matching-service (new), notification-service (new) | `task_id`, `description`, `city`, `rejected_worker_ids`, `reassignment_count` |
| `task.failed` | task-service (new) | notification-service (new) | `task_id`, `client_id`, `reason` |
| `match.not_found` | matching-service (new) | task-service (new) | `task_id`, `reason` |

## Complete gRPC Method Map

| Method | Service | Direction | Status |
|---|---|---|---|
| `RejectOffer` | worker-facade | Inbound (new RPC) | NEW |
| `GetDistancesBatch` | geo-service | Outbound from matching-service | Existing, newly called |
| `SendNotification` | notification-service | Inbound (existing) | Bug fix (body field) |

## Risks / Trade-offs

- **[No guaranteed event ordering]** → NATS delivers events in subscription order per subject, but cross-subject ordering is not guaranteed. The client may see a "task reassigned" notification after the new "match.found" offer notification. Acceptable for a log-based notification system.
- **[Unknown city in geo-service]** → Only 5 hardcoded cities exist. Workers or tasks with unrecognized cities get `math.MaxFloat64` distance, losing all tie-breakers but preserving rating-based ranking. This degrades gracefully.
- **[In-memory state loss on restart]** → All repositories are in-memory. A restart mid-reassignment loses `RejectedWorkerIDs` and `ReassignmentCount`. Known limitation of the architecture; not a blocker.
- **[Sequential rating fetches]** → matching-service calls `GetAverageRating` per worker (N sequential gRPC calls). For reassignment rounds with many candidates, this adds latency. Not addressed in this change; a batch RPC could be a future optimization.
- **[No validation that rejecting worker was actually offered the task]** → task-service accepts any `offer.rejected` event without checking that the worker was a match candidate. This is a known gap; validating would require task-service to know about matches (sync coupling or another event), which is out of scope.
- **[match.not_found and task.failed race]** → If `match.not_found` arrives at task-service while a `task.failed` from the count-limit path is already being processed, the second event finds the task already `failed` and is a no-op. The `Fail()` method guards on `status == "open"`.
