# Smart Task Reassignment — Design Spec

**Date:** 2026-04-22

## Overview

When a freelancer rejects a task offer, the system automatically identifies the next best candidate and issues a new offer. Up to 3 reassignments are allowed (4 total offer attempts: 1 initial + 3 reassignments). If all 3 reassignments are rejected, the task is marked `failed` and the client is notified.

---

## Workflow Diagram

```mermaid
sequenceDiagram
    participant W as Worker App
    participant GW as api-gateway
    participant NATS
    participant MS as matching-service
    participant TS as task-service
    participant WP as worker-profile
    participant GS as geo-service
    participant NS as notification-service

    W->>GW: DeclineOffer(taskId, workerId)
    GW->>NATS: offer.declined {task_id, worker_id}
    GW-->>W: OK

    NATS->>MS: offer.declined
    MS->>TS: RecordRejection(taskId, workerId)
    TS-->>MS: {reassignment_count, status}

    alt count > 3 → task failed
        TS->>NATS: task.failed {taskId, clientId}
        NATS->>NS: task.failed
        NS-->>NS: log stub — client notified of failure
    else count <= 3 → reassign
        MS->>MS: GetByTaskID — load MatchResult
        MS->>MS: pick candidates[reassignment_count] from MatchResult
        MS->>WP: get CityID for each candidate
        MS->>GS: GetDistancesBatch(workerCityIDs → taskCityID)
        MS->>MS: sort: rating desc, distance_km asc (tie-break)
        MS->>NATS: match.found {taskId, workerId}
        NATS->>NS: match.found
        NS-->>NS: log stub — offer sent to worker
        NS-->>NS: log stub — client notified of reassignment
    end
```

---

## Architecture

**Entry point:** `DeclineOffer(taskId, workerId)` gRPC method on api-gateway. The handler publishes `offer.declined` to NATS and returns OK immediately. The rest of the flow is asynchronous.

**Event-driven pattern** is consistent with the existing `task.created → match.found` pipeline.

---

## New NATS Events

| Subject | Publisher | Payload |
|---|---|---|
| `offer.declined` | api-gateway | `{task_id, worker_id}` |
| `task.failed` | task-service (outbox) | `{task_id, client_id}` |

---

## Component Changes

### api-gateway
- Add `DeclineOffer(DeclineOfferRequest) returns (DeclineOfferResponse)` to `gateway.proto`
  - `DeclineOfferRequest`: `{task_id, worker_id}`
- Handler publishes `offer.declined {task_id, worker_id}` to NATS

### task-service
- Add `RecordRejection(RecordRejectionRequest) returns (RecordRejectionResponse)` to `task.proto`
  - Request: `{task_id string, worker_id string}`
  - Response: `{reassignment_count int32, status string}`
- Domain: add `RejectedWorkerIDs []string` to `Task` to enable idempotency (see below)
- Domain: add `Fail()` method setting `Status = "failed"`
- Repository: add `UpdateWithEvent(task, subject, payload)` — atomic write of task state + outbox event (same pattern as existing `CreateWithEvent`)
- Implementation of `RecordRejection`:
  1. Load task
  2. If `worker_id` already in `task.RejectedWorkerIDs` → return current state (idempotent, duplicate declined event)
  3. If `task.Status == "failed"` → return current state
  4. Append `worker_id` to `task.RejectedWorkerIDs`, increment `ReassignmentCount`
  5. If `ReassignmentCount > 3`: call `task.Fail()`, publish `task.failed` via `UpdateWithEvent`
  6. Otherwise: save task state
  7. Return `{reassignment_count, status}`

### matching-service
**Change 1 — distance tie-breaking (applied during initial `ProcessTaskCreated`):**
- After fetching ratings, fetch each worker's `CityID` from worker-profile
- Call `geo-service.GetDistancesBatch` for worker city IDs → task city ID
  - Note: `Task.City` is treated as a city ID (consistent with `WorkerProfile.CityID`). This is how both fields are used across the system.
- Sort candidates by `(rating desc, distance_km asc)`
- Store sorted candidates in `MatchResult` — index order is stable and used as a cursor

**Change 2 — new `offer.declined` subscriber:**
- Subscribe to `offer.declined`
- Call `task-service.RecordRejection(taskId, workerId)`
- If `status == "failed"`: stop — task-service handles the failure path via outbox
- Otherwise: call `repo.GetByTaskID(taskId)` to load `MatchResult`, pick `candidates[reassignment_count]`
- If index out of bounds (fewer candidates than reassignment attempts): log error, stop (task-service will have already failed the task if count > 3; this handles the case where the pool was small)
- Publish `match.found {task_id, worker_id, worker_name, match_id}`

**New repository method required:**
- `GetByTaskID(taskID string) (*domain.MatchResult, error)` — the existing `GetByID` takes a match ID; a task-keyed lookup is needed for the `offer.declined` handler

### notification-service
- On `match.found`: add log stub — `"[STUB] client notified: task %s reassigned to worker %s"`
- On `task.failed`: subscribe and add log stub — `"[STUB] client notified: task %s failed after 3 reassignments"`

---

## Ranking Logic

Primary sort: **rating descending**
Tie-breaker: **distance_km ascending** (worker city ID → task city ID via `geo-service.GetDistancesBatch`)

Applied once during initial matching in `ProcessTaskCreated`. The sorted `candidates` slice in `MatchResult` is the stable, ordered offer queue used for all subsequent reassignments.

---

## Reassignment Cursor

`Task.ReassignmentCount` serves as the cursor into the `MatchResult.Candidates` slice:

| ReassignmentCount | Action |
|---|---|
| 0 | Initial offer — `candidates[0]` sent via initial `match.found` |
| 1 | 1st reassignment — offer `candidates[1]` |
| 2 | 2nd reassignment — offer `candidates[2]` |
| 3 | 3rd reassignment — offer `candidates[3]` |
| > 3 | Task marked `failed` — no further offers |

`RejectedWorkerIDs` on `Task` is stored for idempotency deduplication only; it is not used for candidate selection.

---

## Error Handling & Edge Cases

| Scenario | Behavior |
|---|---|
| Duplicate `offer.declined` (NATS redelivery) | `RecordRejection` checks `RejectedWorkerIDs` — skips increment if `worker_id` already recorded |
| Fewer candidates than reassignment attempts | `candidates[reassignment_count]` is out of bounds → log error, stop; count will exceed 3 on next decline and task-service fails the task |
| task-service unreachable from matching-service | Log error, do not publish `match.found`; NATS redelivery will retry |
| geo-service unavailable during distance fetch | Fall back to rating-only sort, log warning — distance is a tie-breaker only |
| Worker `CityID` is empty | Treat distance as `+Inf` — worker sorts last among equal-rating peers |
| Task `City` field interpretation | Treated as a city ID (same convention as `WorkerProfile.CityID`) — passed directly to `GetDistancesBatch` |

---

## Proto Changes Summary

```protobuf
// gateway.proto
rpc DeclineOffer(DeclineOfferRequest) returns (DeclineOfferResponse);
message DeclineOfferRequest {
  string task_id = 1;
  string worker_id = 2;
}
message DeclineOfferResponse { bool success = 1; }

// task.proto
rpc RecordRejection(RecordRejectionRequest) returns (RecordRejectionResponse);
message RecordRejectionRequest {
  string task_id = 1;
  string worker_id = 2;
}
message RecordRejectionResponse {
  int32 reassignment_count = 1;
  string status = 2;
}
```

---

## Out of Scope

- Real client push notifications (log stubs only)
- Re-running the worker search on each reassignment (existing `MatchResult` candidates are reused)
- Exposing `RejectedWorkerIDs` via API or persisting beyond in-memory store
