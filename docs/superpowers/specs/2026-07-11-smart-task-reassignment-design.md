# Smart Task Reassignment Design

**Date:** 2026-07-11
**Status:** Approved
**Approach:** A — Event-Driven (extends existing NATS event flow)

## Problem Statement

When a freelancer rejects a task offer, the system should automatically identify the next best freelancer and trigger a new offer. The current system has no rejection mechanism, no reassignment logic, and no path to task failure — despite having scaffolding for these concepts (`Task.ReassignmentCount`, `TaskStatusFailed`, `Task.Assign()`).

## Requirements

1. **Trigger:** A rejection event initiates an automated re-matching process.
2. **Ranking Logic:** If multiple freelancers have identical ratings, use the physical distance between the freelancer and the task location as a tie-breaker.
3. **Stakeholder Communication:** The client must receive a notification regarding the reassignment.
4. **Recursion Limit:** A maximum of 3 total offers (original + 2 reassignments). If all fail, the task status must be updated to "Failed."
5. **Visualization:** Mermaid diagram of the new workflow (included below).

## Architecture Overview

The feature extends the existing NATS event-driven flow with two new events and a rejection entry point.

### Current event flow

```
task-service --[task.created]--> matching-service --[match.found]--> notification-service
```

### New event flow (reassignment cycle)

```
notification-service --[offer.rejected]--> matching-service --[match.found]--> notification-service
                                        \--[task.failed]--> notification-service
```

matching-service subscribes to `offer.rejected`, picks the next best candidate from the cached `MatchResult.Candidates` list, and either publishes a new `match.found` (reassignment) or calls task-service to fail the task and publishes `task.failed` (limit reached).

### Services touched (4 of 12)

| Service | Role | Changes |
|---------|------|---------|
| notification-service | Receives rejections, sends offers + client notifications | New `RejectOffer` RPC, subscribe to `task.failed`, enhanced `match.found` handler |
| matching-service | Re-matching logic, distance tie-breaker, limit enforcement | Subscribe to `offer.rejected`, new geo-service + task-service gateways, ranking update, outbox for `task.failed` |
| task-service | Task state management | New `IncrementReassignment` + `FailTask` RPCs, `Fail()` domain method |
| geo-service | Distance calculation for tie-breaker | New `GetCityByName` RPC (resolve city name to city ID) |

### Key design decisions

- matching-service remains the matching brain — it owns the cached candidate list and decides re-match vs. fail.
- task-service remains the source of truth for task state — matching-service calls it via gRPC to increment count and fail tasks.
- notification-service remains the communication hub — it receives worker responses and sends all notifications (offers + client updates).
- `match.found` is reused for reassignment offers. Notification-service detects reassignment via `reassignment_count` in the payload.
- Re-matching uses the cached candidate list from the original `MatchResult` — no re-computation of skill analysis, worker search, or rating fetch.

## API/Proto Changes

### New gRPC RPCs

**notification.proto — rejection entry point:**

```protobuf
rpc RejectOffer(RejectOfferRequest) returns (RejectOfferResponse);

message RejectOfferRequest {
  string worker_id = 1;
  string task_id = 2;
  string reason = 3;
}
message RejectOfferResponse {
  bool accepted = 1;
}
```

**task.proto — state management:**

```protobuf
rpc IncrementReassignment(IncrementReassignmentRequest) returns (IncrementReassignmentResponse);
rpc FailTask(FailTaskRequest) returns (FailTaskResponse);

message IncrementReassignmentRequest {
  string task_id = 1;
}
message IncrementReassignmentResponse {
  int32 reassignment_count = 1;
}

message FailTaskRequest {
  string task_id = 1;
}
message FailTaskResponse {
  bool success = 1;
}
```

**geo.proto — city name resolution:**

```protobuf
rpc GetCityByName(GetCityByNameRequest) returns (GetCityByNameResponse);

message GetCityByNameRequest {
  string name = 1;
}
message GetCityByNameResponse {
  City city = 1;
}
```

### New NATS Events

| Subject | Publisher | Subscriber | Payload (JSON) |
|---------|-----------|------------|----------------|
| `offer.rejected` | notification-service | matching-service | `{"task_id":"...", "worker_id":"...", "reason":"..."}` |
| `task.failed` | matching-service | notification-service | `{"task_id":"...", "client_id":"...", "reason":"all_reassignments_exhausted"}` |

### `match.found` payload extension (backward-compatible)

```json
{
  "task_id": "...",
  "worker_id": "...",
  "worker_name": "...",
  "match_id": "...",
  "reassignment_count": 1,
  "client_id": "..."
}
```

`reassignment_count`: 0 = original offer, 1+ = reassignment. `client_id`: used by notification-service to send client notifications on reassignment. Both fields are new and optional — existing consumers that don't read them are unaffected.

## Per-Service Changes

### task-service

**Domain (`domain/models.go`):**
- Add `Fail()` method on `Task`: sets `Status = TaskStatusFailed`.

**Usecase (`usecase/task.go`):**
- Add `IncrementReassignment(taskID string) (int32, error)` — increments `ReassignmentCount` on the task, returns the new count. Returns error if task not found or already failed.
- Add `FailTask(taskID string) error` — calls `task.Fail()`, persists via repository. Returns error if task not found.

**Repository (`repository/memory.go`):**
- Add `IncrementReassignment(taskID string) (*domain.Task, error)` — atomic increment under mutex. Returns updated task.
- Add `Update(task *domain.Task) error` — persists a task (for status updates).

**Handler (`handler/grpc.go`):**
- Wire up `IncrementReassignment` and `FailTask` gRPC RPCs.

### matching-service

**Domain (`domain/models.go`):**
- Add `Distance float64` field to `MatchCandidate` struct (used for ranking, persisted in MatchResult).
- Add `RejectedWorkers []string` field to `MatchResult` struct (tracks who rejected, for exclusion and idempotency).

**Usecase (`usecase/matching.go`):**
- Add `ProcessOfferRejection(taskID, workerID string)` method:
  1. Fetch `MatchResult` by taskID. If not found, log warning and return.
  2. Check if `workerID` is already in `RejectedWorkers` — if so, skip (idempotency).
  3. Add `workerID` to `RejectedWorkers`.
  4. Call task-service `IncrementReassignment(taskID)` via gRPC gateway.
  5. If count <= 2: find next best candidate (excluding rejected workers). If candidates remain, publish `match.found` with `reassignment_count` and `client_id`. If no candidates remain, go to step 6.
  6. If count > 2 or no candidates remain: call task-service `FailTask(taskID)` via gRPC gateway, publish `task.failed` with `client_id`.
- Update `ProcessTaskCreated`: add distance calculation via geo-service for tie-breaker. Add `client_id` to the `match.found` event payload (sourced from the `task.created` event).

**New interfaces in usecase:**
```go
type DistanceProvider interface {
    GetCityByName(ctx context.Context, name string) (string, float64, float64, error) // returns cityID, lat, lon
    GetDistancesBatch(ctx context.Context, pairs []CityPair) ([]float64, error)
}

type TaskStateManager interface {
    IncrementReassignment(ctx context.Context, taskID string) (int32, error)
    FailTask(ctx context.Context, taskID string) error
}
```

**Gateway (`gateway/`):**
- New `gateway/geo.go`: gRPC client to geo-service (:50060), implements `DistanceProvider`.
- New `gateway/task.go`: gRPC client to task-service (:50052), implements `TaskStateManager`.

**Infra (`infra/subscriber.go`):**
- New subscription to `offer.rejected` → calls `ProcessOfferRejection`.
- Add outbox support for `task.failed` event (matching-service already has outbox infra for `match.found`).

**Repository (`repository/memory.go`):**
- Add `AddRejectedWorker(matchID, workerID string)` method.
- Add `GetByTaskID(taskID string) (*domain.MatchResult, error)` method — scans stored MatchResults for a matching TaskID.

### notification-service

**Domain (`domain/models.go`):**
- Add `OfferRejectedEvent` struct: `TaskID`, `WorkerID`, `Reason`.
- Add `TaskFailedEvent` struct: `TaskID`, `ClientID`, `Reason`.

**Usecase (`usecase/notification.go`):**
- Add `RejectOffer(workerID, taskID, reason string) (string, bool)` — dedup by `(worker_id, task_id)` pair. If not duplicate, publishes `offer.rejected` to NATS. Returns `(notifID, true)`.
- Add `HandleTaskFailed(event TaskFailedEvent)` — sends failure notification to client via `SendNotification`.
- Update `HandleMatchFound`: if `reassignment_count > 0`, also send client notification about reassignment via `SendNotification` before sending the offer to the new worker.

**Infra (`infra/subscriber.go`):**
- New subscription to `task.failed` → calls `HandleTaskFailed`.
- Update `MatchFoundEvent` parsing to read `reassignment_count` and `client_id` from payload.

**Handler (`handler/grpc.go`):**
- Wire up `RejectOffer` gRPC RPC.

**Repository (`repository/memory.go`):**
- Extend dedup store to track `(worker_id, task_id)` pairs for rejection dedup (separate from the existing MatchID-based dedup for `match.found`).

### geo-service

**Domain (`domain/models.go`):** No changes.

**Usecase (`usecase/geo.go`):**
- Add `GetCityByName(name string) (*domain.City, error)` — delegates to repository.

**Repository (`repository/memory.go`):**
- Add `GetCityByName(name string) (*domain.City, error)` — scan in-memory cities, `strings.EqualFold` match. Returns error if not found.

**Handler (`handler/grpc.go`):**
- Wire up `GetCityByName` gRPC RPC.

## Ranking Logic with Distance Tie-Breaker

### Step 1 — Resolve task city to city ID

matching-service calls geo-service `GetCityByName(taskCity)` once per match. If city not found or geo-service unavailable, distance tie-breaker is skipped (all candidates get `Distance = math.MaxFloat64`). Task city comes from the `task.created` event payload (`city` field).

### Step 2 — Fetch worker city IDs

Worker city IDs are available from the `worker-facade.SearchBySkills` response. The proto `Worker` message already has `city_id` at tag 9. Workers without `CityID` get `Distance = math.MaxFloat64` (they rank last in ties).

### Step 3 — Batch distance calculation

Build `[]CityPair{{FromID: taskCityID, ToID: workerCityID}}` for all candidates with a valid city ID. Call geo-service `GetDistancesBatch(pairs)` — single gRPC call for all candidates. Workers without city ID or with distance lookup errors get `math.MaxFloat64`.

### Step 4 — Sort with tie-breaker

```go
sort.Slice(candidates, func(i, j int) bool {
    if candidates[i].rating != candidates[j].rating {
        return candidates[i].rating > candidates[j].rating
    }
    return candidates[i].distance < candidates[j].distance
})
```

### Internal struct

```go
type ratedCandidate struct {
    MatchCandidate
    rating   float64
    distance float64
}
```

### When distance is calculated

Only during the initial `ProcessTaskCreated` matching. Reassignments use the cached candidate list from `MatchResult`, so distances are already computed and stored.

## Reassignment State Machine & Recursion Limit

### Recursion limit semantics: 3 total offers (original + 2 reassignments)

| Offer # | ReassignmentCount before | Rejection triggers | Action after rejection |
|---------|-------------------------|--------------------|-----------------------|
| 1 (original) | 0 | Increment to 1 | count (1) <= 2 → make Offer 2 |
| 2 (reassignment 1) | 1 | Increment to 2 | count (2) <= 2 → make Offer 3 |
| 3 (reassignment 2) | 2 | Increment to 3 | count (3) > 2 → **Fail task** |

**Decision point:** After incrementing, if `count > 2` (i.e., count == 3), fail the task. Otherwise, make the next offer.

### Next candidate selection from cached list

1. Fetch `MatchResult` by taskID.
2. Get `RejectedWorkers` list.
3. Filter `Candidates` to exclude rejected workers.
4. Pick the first remaining candidate (already sorted by rating then distance).
5. If no candidates remain (all rejected) → fail task immediately, regardless of count.

### Idempotency

- `offer.rejected` events may be redelivered by NATS. The `RejectedWorkers` list acts as a dedup: if `workerID` is already in the list, skip processing.
- `IncrementReassignment` on task-service is called once per rejection. If the same rejection is processed twice, the second one is short-circuited by the `RejectedWorkers` check before the increment.
- `match.found` events for reassignments use the `match_id` for dedup in notification-service (existing pattern).

## Client Notification

### Three notification scenarios

1. **Reassignment notification** (on each rejection that leads to a new offer):
   - Triggered by: `match.found` event with `reassignment_count > 0`.
   - Sent to: client (`client_id` from the `match.found` payload).
   - Message: "Worker X declined the task. We're now offering it to Worker Y."
   - Implementation: notification-service `HandleMatchFound` checks `reassignment_count > 0`. If so, calls `SendNotification("reassignment", clientID, ...)` before sending the offer to the new worker.

2. **Final failure notification** (when all 3 offers rejected):
   - Triggered by: `task.failed` event.
   - Sent to: client (`client_id` in the `task.failed` payload).
   - Message: "All available workers have declined your task. The task has been marked as failed."
   - Implementation: notification-service subscribes to `task.failed`, calls `SendNotification("task_failed", clientID, ...)`.

3. **Worker offer** (on each new offer including reassignments):
   - Triggered by: `match.found` event (existing behavior, unchanged).
   - Sent to: worker (the new candidate).
   - No change from existing behavior — just with the new worker from reassignment.

## Error Handling

### matching-service — rejection processing

- **MatchResult not found** for taskID: log warning, drop event (no match was ever computed for this task).
- **No remaining candidates** (all rejected): fail task immediately via task-service gRPC, publish `task.failed` — even if recursion limit not reached.
- **task-service gRPC unavailable**: log error, the outbox for `match.found`/`task.failed` is not written. The rejection is not processed. The current codebase uses NATS Core (not JetStream), so there is no automatic redelivery. The `RejectedWorkers` idempotency check prevents double-processing if the rejection is republished manually or if a duplicate `offer.rejected` arrives.
- **geo-service gRPC unavailable** during initial matching: skip distance tie-breaker, use `math.MaxFloat64` for all candidates (graceful degradation — rating-only ranking).
- **City not found** in geo-service: same as geo unavailable — `math.MaxFloat64` for all candidates.

### notification-service — rejection handling

- **NATS unavailable**: `RejectOffer` returns `(id, false)` — worker gets a failure response, can retry.
- **Duplicate rejection** (same worker, same task): dedup by `(worker_id, task_id)` pair — return `(id, true)` but don't re-publish.

### task-service — state management

- **Task not found** for `IncrementReassignment` or `FailTask`: return error (gRPC `codes.NotFound`).
- **Task already failed**: `IncrementReassignment` returns error (gRPC `codes.FailedPrecondition`) — no increment on a failed task.
- **Concurrent increments**: mutex in memory repo ensures atomic increment.

## Testing Strategy

### Unit tests (per service, testing domain/usecase in isolation)

| Service | Test cases |
|---------|-----------|
| task-service | `Task.Fail()` sets status; `IncrementReassignment` increments count; fails on non-existent task; fails on already-failed task; concurrent increments are safe |
| matching-service | Distance tie-breaker: equal ratings then closer worker wins; different ratings then rating wins; missing city ID then max distance; rejection with remaining candidates then next best; rejection with no candidates then fail; rejection limit reached then fail; idempotent rejection (same worker twice) |
| notification-service | `RejectOffer` publishes event; duplicate rejection does not re-publish; `HandleMatchFound` with `reassignment_count > 0` sends client notification; `HandleTaskFailed` sends client notification |
| geo-service | `GetCityByName` finds city (case-insensitive); returns error for unknown city |

### Integration tests (NATS + gRPC between services)

- Full reassignment cycle: create task then match then offer then reject then reassign then reject then reassign then reject then task failed.
- Successful reassignment: create task then match then offer then reject then reassign then accept (task assigned).
- Distance tie-breaker with seed data: two workers with same rating, different cities then closer one gets offered first.
- Client receives notification on each reassignment and on final failure.

### Test infrastructure

Go standard `testing` package with table-driven tests. Mocks for gRPC gateways (interfaces already defined by usecase consumers per codebase convention). NATS integration tests using `nats-server` in-process or test container.

## Mermaid Diagram

```mermaid
sequenceDiagram
    participant C as Client
    participant TS as Task Service
    participant MS as Matching Service
    participant NS as Notification Service
    participant GS as Geo Service
    participant WF as Worker Facade
    participant RS as Review Service
    participant W as Freelancer

    Note over C,NS: Phase 1: Initial Match (existing + distance tie-breaker)
    C->>TS: CreateTask(description, city)
    TS->>TS: Save task (status=open)
    TS-->>MS: NATS: task.created {task_id, city, client_id}
    MS->>MS: AnalyzeText(description)
    MS->>WF: SearchBySkills(requirements)
    WF-->>MS: WorkerInfo[] (with city_id)
    MS->>RS: GetAverageRating(worker_id) per worker
    RS-->>MS: ratings[]
    MS->>GS: GetCityByName(task.city)
    GS-->>MS: City {id, lat, lon}
    MS->>GS: GetDistancesBatch(taskCityID, workerCityIDs[])
    GS-->>MS: distances[]
    MS->>MS: Rank by rating DESC, distance ASC (tie-breaker)
    MS->>MS: Save MatchResult (candidates + distances)
    MS-->>NS: NATS: match.found {task_id, worker_id, reassignment_count=0, client_id}

    Note over NS,W: Phase 2: Initial Offer
    NS->>NS: HandleMatchFound (count=0, no client notif)
    NS->>W: Send offer to Worker 1

    Note over W,MS: Phase 3: Rejection and Reassignment Cycle
    W->>NS: RejectOffer(worker_id, task_id, reason)
    NS->>NS: Dedup check (worker_id, task_id)
    NS-->>MS: NATS: offer.rejected {task_id, worker_id}

    MS->>MS: Check RejectedWorkers (idempotency)
    MS->>TS: IncrementReassignment(task_id)
    TS->>TS: count = 1
    TS-->>MS: reassignment_count=1

    alt count <= 2
        MS->>MS: Pick next candidate (exclude rejected)
        MS-->>NS: NATS: match.found {worker_id=next, reassignment_count=1, client_id}
        NS->>C: SendNotification("reassignment", clientID)
        NS->>W: Send offer to Worker 2
    else count > 2 (limit reached)
        MS->>TS: FailTask(task_id)
        TS->>TS: status = "failed"
        TS-->>MS: success=true
        MS-->>NS: NATS: task.failed {task_id, client_id}
        NS->>C: SendNotification("task_failed", clientID)
    end

    Note over W,MS: Repeat for 2nd and 3rd rejections
    W->>NS: RejectOffer (2nd rejection)
    NS-->>MS: NATS: offer.rejected
    MS->>TS: IncrementReassignment then count=2
    MS-->>NS: NATS: match.found {reassignment_count=2}
    NS->>C: Notification("reassignment")
    NS->>W: Send offer to Worker 3

    W->>NS: RejectOffer (3rd rejection)
    NS-->>MS: NATS: offer.rejected
    MS->>TS: IncrementReassignment then count=3
    MS->>TS: FailTask(task_id)
    MS-->>NS: NATS: task.failed
    NS->>C: Notification("task_failed")
```
