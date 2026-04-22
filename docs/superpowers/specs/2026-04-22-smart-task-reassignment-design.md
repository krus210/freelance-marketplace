# Smart Task Reassignment — Design Spec

**Date:** 2026-04-22

## Overview

When a freelancer rejects a task offer, the system automatically identifies the next best candidate and issues a new offer. A maximum of 3 reassignments is allowed; if all fail, the task is marked `failed` and the client is notified.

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

    W->>GW: DeclineOffer(taskId)
    GW->>NATS: offer.declined {taskId}
    GW-->>W: OK

    NATS->>MS: offer.declined
    MS->>TS: RecordRejection(taskId)
    TS-->>MS: {reassignment_count, status}

    alt count >= 3 → task failed
        TS->>NATS: task.failed {taskId, clientId}
        NATS->>NS: task.failed
        NS-->>NS: log stub — client notified of failure
    else count < 3 → reassign
        MS->>MS: pick candidates[reassignment_count] from MatchResult
        MS->>WP: get CityID for each candidate
        MS->>GS: GetDistancesBatch(workerCities → taskCity)
        MS->>MS: sort: rating desc, distance_km asc (tie-break)
        MS->>NATS: match.found {taskId, workerId}
        NATS->>NS: match.found
        NS-->>NS: log stub — offer sent to worker
        NS-->>NS: log stub — client notified of reassignment
    end
```

---

## Architecture

**Entry point:** `DeclineOffer(taskId)` gRPC method on api-gateway. The handler publishes `offer.declined` to NATS and returns OK immediately. The rest of the flow is asynchronous.

**Event-driven pattern** is consistent with the existing `task.created → match.found` pipeline.

---

## New NATS Events

| Subject | Publisher | Payload |
|---|---|---|
| `offer.declined` | api-gateway | `{task_id}` |
| `task.failed` | task-service (outbox) | `{task_id, client_id}` |

---

## Component Changes

### api-gateway
- Add `DeclineOffer(DeclineOfferRequest) returns (DeclineOfferResponse)` to `gateway.proto`
- Handler publishes `offer.declined {task_id}` to NATS

### task-service
- Add `RecordRejection(RecordRejectionRequest) returns (RecordRejectionResponse)` to `task.proto`
  - Response: `{reassignment_count int32, status string}`
- Implementation: increment `ReassignmentCount`; if count reaches 3, set `Status = "failed"` and publish `task.failed` via outbox
- Idempotent: if task is already `failed` or not in a re-assignable state, return current state without mutation

### matching-service
**Change 1 — distance tie-breaking (applied during initial `ProcessTaskCreated`):**
- After fetching ratings, fetch each worker's `CityID` from worker-profile
- Call `geo-service.GetDistancesBatch` for all worker cities → task city
- Sort candidates by `(rating desc, distance_km asc)`
- Store sorted candidates in `MatchResult` — index order is stable and used as a cursor

**Change 2 — new `offer.declined` subscriber:**
- Subscribe to `offer.declined`
- Call `task-service.RecordRejection(taskId)`
- If `status == "failed"`: stop — task-service handles the failure path
- Otherwise: read `MatchResult` for the task, pick `candidates[reassignment_count]`
- Publish `match.found {task_id, worker_id, worker_name, match_id}`

### notification-service
- On `match.found`: add log stub — `"[STUB] client notified: task %s reassigned to worker %s"`
- On `task.failed`: add log stub — `"[STUB] client notified: task %s failed after 3 reassignments"`

---

## Ranking Logic

Primary sort: **rating descending**
Tie-breaker: **distance_km ascending** (worker city → task city via geo-service)

Applied once during initial matching. The sorted `candidates` slice in `MatchResult` is the stable, ordered offer queue.

---

## Reassignment Cursor

`Task.ReassignmentCount` serves as the cursor into the `MatchResult.Candidates` slice:
- Count 0 → candidates[0] was offered (initial offer)
- Count 1 → candidates[1] is next
- Count 2 → candidates[2] is next
- Count 3 → mark task `failed`

No separate "rejected workers" list is needed.

---

## Error Handling & Edge Cases

| Scenario | Behavior |
|---|---|
| Duplicate `offer.declined` (NATS redelivery) | `RecordRejection` is idempotent — returns current state if already failed |
| Fewer than 3 candidates found initially | If `candidates[reassignment_count]` is out of bounds, treat as limit reached — mark task `failed` |
| task-service unreachable from matching-service | Log error, do not publish `match.found`; NATS redelivery will retry |
| geo-service unavailable during distance fetch | Fall back to rating-only sort, log warning — distance is a tie-breaker only |
| Worker `CityID` is empty | Treat distance as `+Inf` — worker sorts last among equal-rating peers |

---

## Proto Changes Summary

```protobuf
// gateway.proto
rpc DeclineOffer(DeclineOfferRequest) returns (DeclineOfferResponse);
message DeclineOfferRequest { string task_id = 1; }
message DeclineOfferResponse { bool success = 1; }

// task.proto
rpc RecordRejection(RecordRejectionRequest) returns (RecordRejectionResponse);
message RecordRejectionRequest { string task_id = 1; }
message RecordRejectionResponse {
  int32 reassignment_count = 1;
  string status = 2;
}
```

---

## Out of Scope

- Persisting rejected worker IDs explicitly (cursor approach is sufficient)
- Real client push notifications (stubs only)
- Re-running the worker search on each reassignment (existing `MatchResult` candidates are reused)
