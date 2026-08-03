## Context

See `proposal.md` for motivation. Today `matching-service` only reacts to `task.created`, sorts candidates by rating, and emits `match.found`. `notification-service` only consumes `match.found` to send a worker offer, while `task-service` owns `status`, `assigned_worker_id`, and `reassignment_count` but does not yet react to assignment or rejection events. `worker-facade` already exposes worker `city_id`, and `geo-service` already computes distances by city id, but `matching-service` does not currently use either field.

## Goals / Non-Goals

**Goals:**
- Add an end-to-end rejection flow that starts from an explicit offer rejection entrypoint and ends in either a new offer or a failed task.
- Keep task state ownership in `task-service` while keeping candidate ranking ownership in `matching-service`.
- Reuse existing `worker-facade` and `geo-service` responsibilities instead of duplicating worker geo data or distance math.
- Make each reassignment visible to the client through `notification-service`.

**Non-Goals:**
- Persist task or match state outside the current in-memory repositories.
- Redesign the initial task creation flow beyond the fields needed for reassignment.
- Introduce a new standalone orchestration service.

## Decisions

### 1. `task-service` owns reassignment state and emits rejection/failure events

`task-service` remains the source of truth for task lifecycle data. It will add a new gRPC method, `RejectTaskOffer`, exposed through `api-gateway`, to record a freelancer rejection. The task aggregate will track:
- `assigned_worker_id`
- `reassignment_count`
- attempted worker ids for exclusion during future ranking

The `task-service` usecase will:
- validate that the rejecting worker matches the currently assigned worker
- increment `reassignment_count`
- emit `task.offer-rejected` when another attempt is allowed
- mark the task as `failed` and emit `task.reassignment-failed` when the limit is exceeded or the matching result later reports no remaining eligible worker

Why this over storing attempt state in `matching-service`:
- the task lifecycle already belongs to `task-service`
- the limit is a business invariant on the task, not on one match computation
- the rejection entrypoint already needs task validation

Clean Architecture mapping:
- `domain`: task status transitions, rejection validation, attempt tracking
- `usecase`: `RejectTaskOffer`, assignment/failure orchestration
- `repository`: atomic task + outbox updates
- `handler`: gRPC handler for `RejectTaskOffer`
- `infra`: NATS publisher/subscriber for assignment, rejection, and failure events

Changed gRPC methods:
- `task.v1.TaskService/RejectTaskOffer` new
- `gateway.v1.GatewayService/RejectTaskOffer` new

New or changed NATS subjects:
- `task.offer-rejected` new
- `task.reassignment-failed` new
- `match.found` payload extended

### 2. `task-service` subscribes to `match.found` to keep assignment state current

`match.found` is already the point where a specific freelancer becomes the selected offer recipient. `task-service` will subscribe to that event and update `assigned_worker_id`, keep the task active, and append the selected worker to the attempted-worker set before the notification is sent.

Why this over having `notification-service` or `matching-service` update the task:
- assignment is task state
- it keeps one service responsible for validation of later rejections
- it avoids making notification delivery the trigger for domain state changes

Clean Architecture mapping:
- `infra`: NATS subscriber for `match.found`
- `usecase`: apply assignment event
- `repository`: persist assignment state

### 3. `matching-service` handles both initial matching and rematching

`matching-service` will subscribe to both `task.created` and `task.offer-rejected`. The new rejection payload will include the task description, task city, client id, current reassignment count, and the list of already attempted worker ids so that rematching can be recomputed without querying another service for task history.

The matching usecase will:
- analyze task requirements as it does today
- search workers by skills through `worker-facade`
- exclude attempted worker ids before ranking
- compute average rating through `review-service`
- break rating ties by distance through `geo-service`
- emit `match.found` for the next selected worker
- emit `match.none-found` when no eligible worker remains before the task-service limit is reached

Why this over performing incremental “pick the next entry from old ranking”:
- rating and candidate availability may have changed since the previous offer
- rematching should use the same scoring rules as initial matching
- exclusion and tie-breaking stay in one service

Clean Architecture mapping:
- `gateway`: extend worker facade gateway to return `city_id`; add geo gateway for city resolution and distance batch lookup
- `usecase`: shared ranking pipeline for create and reject flows
- `domain`: candidate structure gains geo inputs used for ranking
- `infra`: subscriber for `task.offer-rejected`, outbox publisher for `match.found` and `match.none-found`

Changed or new gRPC methods:
- `geo.v1.GeoService/ResolveCityByName` new
- existing `geo.v1.GeoService/GetDistancesBatch` reused

New or changed NATS subjects:
- `task.offer-rejected` new subscriber
- `match.found` changed publisher payload
- `match.none-found` new publisher

### 4. Distance tie-breaking uses normalized task city ids

The task currently stores a display-oriented city string, while `geo-service` calculates distances by city id. To avoid duplicating a name-to-id lookup table in `matching-service`, `geo-service` will add `ResolveCityByName`, and `matching-service` will normalize task city input before requesting distances.

Why this over changing every task API to require `city_id` immediately:
- it keeps the existing task creation surface compatible
- it localizes city normalization inside the service already responsible for geo data
- it avoids forcing unrelated clients to migrate first

Trade-off:
- city-name resolution becomes another external dependency in matching
- ambiguous city names must fail deterministically instead of guessing

Clean Architecture mapping:
- `geo-service/domain` and `repository`: case-insensitive city-name lookup
- `geo-service/usecase` and `handler`: `ResolveCityByName`
- `matching-service/gateway`: geo resolver and batch distance client

### 5. `notification-service` handles worker and client communication from events

`notification-service` continues to own delivery side effects. It will:
- keep sending worker offers from `match.found`
- notify the client on reassignment when `match.found.reassignment_count > 0`
- notify the client on `task.reassignment-failed`

Why this over task-service calling notification-service synchronously:
- the repository already uses NATS for workflow progress
- it keeps user-facing delivery concerns in one service
- failure to send a notification does not block task lifecycle changes

Clean Architecture mapping:
- `domain`: event payload structs for reassignment and failure notifications
- `infra`: subscribers for `match.found` and `task.reassignment-failed`
- `usecase`: branching notification logic based on event type and attempt count

## Risks / Trade-offs

- [Task and match state can diverge if one event is missed] → Keep every state transition behind the existing outbox pattern and make subscribers idempotent by task id plus reassignment count.
- [City-name resolution may fail for tasks whose city string does not map to geo data] → Treat unresolved task city as a matching failure for distance tie-breaking and fail deterministically with logs and tests for seeded city names.
- [Reassignment loops can resend an offer to the same worker if attempted-worker tracking is incomplete] → Store attempted worker ids in `task-service` and include them in both rejection and assignment-driven flows.
- [Adding several new event types increases coupling across services] → Keep event payloads small, version them by subject name, and document them in proto-adjacent domain structs and tests.

## Migration Plan

1. Add proto contracts and generated code for the new rejection RPC and geo lookup RPC.
2. Implement `task-service` state tracking and outbox events before enabling rematching subscribers.
3. Extend `matching-service` to consume rejection events and publish enriched match results.
4. Extend `notification-service` to send reassignment and failure notifications.
5. Roll forward with `make build` and `go test ./...`; rollback by reverting the new subscribers and subjects because all storage is in-memory and non-persistent.

## Open Questions

- None. The remaining uncertainty is implementation detail, not scope or behavior.

## Workflow Diagram

```mermaid
flowchart TD
    A[Freelancer rejects offer] --> B[task-service RejectTaskOffer]
    B --> C{reassignment_count < 3?}
    C -- No --> D[task-service marks task failed]
    D --> E[Publish task.reassignment-failed]
    E --> F[notification-service notifies client of failure]

    C -- Yes --> G[Publish task.offer-rejected]
    G --> H[matching-service recomputes candidates]
    H --> I[Exclude attempted workers]
    I --> J[Rank by rating desc]
    J --> K{Ratings tied?}
    K -- No --> L[Select top candidate]
    K -- Yes --> M[Resolve task city and compare distances via geo-service]
    M --> L
    L --> N{Candidate found?}
    N -- No --> D
    N -- Yes --> O[Publish match.found]
    O --> P[task-service updates assigned_worker_id and attempted workers]
    O --> Q[notification-service sends new worker offer]
    O --> R[notification-service notifies client about reassignment]
```
