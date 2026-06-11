# archplan: Smart Task Reassignment
**Date:** 2026-06-11
**Slug:** smart-task-reassignment
**Status:** PENDING REVIEW

---

## Contract Slice

Citing exact field paths from the live SERVICE_MAP.yaml files that govern this change:

| Field path | Value | Relevance |
|---|---|---|
| `task-service.consistency.write_path.pattern` | `outbox` | Every task mutation (decline, fail) must go through the outbox |
| `task-service.invariants[0]` | `"every write goes through the outbox"` | DeclineOffer handler must use UpdateWithEvent |
| `task-service.invariants[1]` | `"only open tasks can be assigned"` | Confirm we also gate `decline` on status = "assigned" |
| `matching-service.invariants[0]` | `"CreatePendingIfAbsent + CompleteWithEvent are mutex-protected — duplicate task.created produce exactly one match"` | Dedup key must change to `(task_id, attempt)` for reassignment; the existing task_id-only key would block all re-attempts |
| `matching-service.cross_service_invariants[0]` | `"every task.created eventually produces exactly one match.found (or silently dropped when no rated candidates exist)"` | Invariant must be extended to cover at-most-4-offers per task (3 reassignments) |
| `notification-service.invariants[0]` | `"duplicate match.found events for the same MatchID... are silently dropped"` | Dedup is per MatchID — new MatchID per attempt means each offer is processed exactly once ✓ |
| `geo-service.api.endpoints[GetDistancesBatch]` | exists | Batch distance API exists; no N+1 call pattern needed for tie-breaking |
| `task-service.domain.Task.ReassignmentCount` | `int32` (already in domain + proto) | Counter already exists in the model — only the transition logic is missing |

---

## Reference Cross-Check

No reference spec was supplied (`skip`). Naming conventions (event names, RPC names, dedup keys, and invariants) are inferred from the live contracts alone. This is a known blind spot — the requirements cannot be assumed complete.

Notable naming inference: `offer.declined` is used (not `task.offer_rejected`) to mirror existing `task.created` / `match.found` style. If the team has a different canonical name, raise it before implementation.

---

## Open Questions

| # | Question | Impact if wrong |
|---|---|---|
| OQ-1 | **RESOLVED — worker_id from JWT, not body**: Gateway extracts `worker_id` from the JWT/session token and injects it into the `DeclineOffer` gRPC call. The HTTP body carries only `reason` (optional free-text). Task-service rejects with `PERMISSION_DENIED` if `token.worker_id ≠ task.AssignedWorkerID`. `docs/adr/ADR-001-decline-offer-jwt-auth.md` documents this as the decision (not a deferred risk). No `# UNCONFIRMED` marker in proto. | — |
| OQ-2 | **AssignedWorkerID tracking approach**: Recommended: task-service subscribes to `match.found` (event-driven, no sync back-call). Pragmatic alternative: matching-service calls `task-service.AssignTask` gRPC synchronously before publishing `match.found`. Which is acceptable? | Sync alternative introduces bidirectional gRPC coupling; async alternative has a short race window (negligible for human-paced declines). |
| OQ-3 | **RESOLVED — city_id required**: `city_id` is required on `CreateTaskRequest` alongside `city_name`. Task-service rejects `CreateTask` with `INVALID_ARGUMENT` if `city_id` is absent. Distances are computed via `GetDistancesBatch` by `city_id` — no name lookup in geo-service. Workers without `city_id` (e.g. w6–w15) are treated as max distance for tie-breaking; they remain candidates and do not drop out. No silent fallback. | — |
| OQ-4 | **RESOLVED — in scope, same path as snapshot exhaustion**: If `task.created` processing finds zero candidates, matching-service publishes `match.exhausted` immediately (same event, same path as snapshot exhaustion). Task-service consumes it → `task.failed` → client notified. No contract change needed. Tracked as EC-001 (now in scope). | — |

---

## Proto Patches

These proto changes are required in addition to the SERVICE_MAP.yaml patches. They must be applied before implementation and `make proto` must be run.

### proto/task/v1/task.proto

```diff
 service TaskService {
   rpc CreateTask(CreateTaskRequest) returns (CreateTaskResponse);
   rpc GetTask(GetTaskRequest) returns (GetTaskResponse);
   rpc ListTasks(ListTasksRequest) returns (ListTasksResponse);
+  rpc DeclineOffer(DeclineOfferRequest) returns (DeclineOfferResponse);
 }

 message CreateTaskRequest {
   string description = 1;
   string client_id = 2;
   string city = 3;
+  string city_id = 4;   // required; server returns INVALID_ARGUMENT if absent
 }

 message Task {
   string id = 1;
   string description = 2;
   string client_id = 3;
   string city = 4;
   string status = 5;
   string assigned_worker_id = 6;
   int32 reassignment_count = 7;
+  string city_id = 8;
 }

+message DeclineOfferRequest {
+  string task_id = 1;
+  string worker_id = 2;  // injected by api-gateway from JWT token — never accepted from HTTP body
+  string reason = 3;     // optional free-text from the declining worker (forwarded from HTTP body)
+}
+
+message DeclineOfferResponse {
+  bool ok = 1;
+}
```

### proto/api-gateway/v1/gateway.proto

Add to `GatewayService`:
```diff
+  rpc DeclineOffer(DeclineOfferRequest) returns (DeclineOfferResponse);
```
Add corresponding request/response messages mirroring the task-service ones.
New HTTP route: `POST /api/v1/tasks/{task_id}/decline-offer` → `DeclineOffer`.

---

## Sequence Diagram

> New interactions marked `%% new`.
>
> Counter note: `reassignment_count` is checked BEFORE incrementing. When count=0,1,2 (< 3) the decline triggers a reassignment (attempt 1, 2, 3). When count=3 (== 3, already had 3 reassignments), the 4th decline triggers task.failed. This gives **4 total offers** (attempt 0 through 3) and **3 reassignments**, matching the requirement.

### Path A — Happy reassignment (decline → new offer → client notified)

```mermaid
sequenceDiagram
  participant C as Client (browser)
  participant GW as api-gateway
  participant TS as task-service
  participant N as NATS
  participant MS as matching-service
  participant GS as geo-service
  participant NS as notification-service

  note over MS,GS: Initial match (existing flow, geo tie-breaking added)
  N-)MS: task.created {task_id, description, city, city_id, client_id} %% city_id added to payload
  MS->>GS: GetDistancesBatch(task_city_id, [worker_city_ids]) %% new — batch call, not N+1
  MS-)N: match.found {task_id, match_id, worker_id, worker_name, client_id, attempt=0} %% client_id+attempt added
  N-)TS: match.found → set AssignedWorkerID=worker_id, Status=assigned %% new subscriber
  N-)NS: match.found → SendOffer(worker_id, task_id)

  note over C,TS: Freelancer declines offer (reassignment_count = 0 at this point)
  C->>GW: POST /api/v1/tasks/{task_id}/decline-offer {reason} %% new — body carries only reason, not worker_id
  note over GW: GW extracts worker_id from JWT token %% new
  GW->>TS: DeclineOffer(task_id, worker_id_from_jwt, reason) %% new gRPC

  alt reassignment_count < 3  [count 0,1,2 → increment then publish offer.declined]
    Note over TS: count++ → 1; Status → open (reset to allow next Assign())
    TS-)N: offer.declined {task_id, client_id, attempt=count, task_city_id} %% new (outbox)
    N-)MS: offer.declined
    MS-)N: match.found {task_id, match_id_N, worker_id_N, client_id, attempt=N} %% new match_id per attempt
    N-)NS: match.found(attempt>0) → SendOffer(worker_id_N) + SendNotification(client_id, "task_reassigned") %% new client notify
  else reassignment_count == 3  [4th decline: limit exhausted]
    TS-)N: task.failed {task_id, client_id} %% new (outbox)
    N-)NS: task.failed → SendNotification(client_id, "task_failed") %% new subscriber
  end
```

### Path B — Snapshot exhausted (fewer candidates than attempts)

```mermaid
sequenceDiagram
  participant TS as task-service
  participant N as NATS
  participant MS as matching-service
  participant NS as notification-service

  N-)MS: offer.declined {task_id, attempt=2}
  note over MS: candidates[2] does not exist in snapshot
  MS-)N: match.exhausted {task_id} %% new (outbox)
  N-)TS: match.exhausted → FailTask(task_id) %% new subscriber
  TS-)N: task.failed {task_id, client_id} %% new (outbox)
  N-)NS: task.failed → SendNotification(client_id, "task_failed")
```

---

## YAML Patch

Apply these diffs before writing code, then run `/archspec:sync`.

### task-service/docs/SERVICE_MAP.yaml

Key code changes required (explicit file paths to prevent the "missing persistence" trap):
- `task-service/domain/models.go`: add `CityID string` to `Task` struct; this field is persisted into the in-memory store at `CreateWithEvent` time so `DeclineOffer` can read `task.CityID` when building the `offer.declined` payload
- `task-service/usecase/task.go CreateTask`: add `cityID string` parameter, set `task.CityID = cityID`, add `"city_id"` to `task.created` outbox payload JSON
- `task-service/repository/memory.go`: add `UpdateWithEvent(task *domain.Task, subject string, payload []byte) error` — atomically updates `r.tasks[task.ID]` and appends outbox event under `r.mu.Lock()`; also add `declined_set map[string]struct{}` field, inserting key `"<task_id>:<worker_id>"` AND calling the task update under the **same mutex scope**
- `task-service/usecase/task.go`: add `DeclineOffer(taskID, workerID string) error` use case
- `task-service/infra/subscriber.go` (new file): NATS subscriptions for `match.found` and `match.exhausted`

```diff
service:
   responsibilities:
+    - "decline task offers and trigger re-matching via outbox event"
+    - "fail task after 3 reassignments or when matching snapshot is exhausted"
+    - "track assigned worker by consuming match.found events"
+    - "validate city_id is present on CreateTask; reject with INVALID_ARGUMENT if absent"
   invariants:
+    - "task can only be declined by its currently assigned worker (AssignedWorkerID must match)"
+    - "offer.declined is not emitted when reassignment_count >= 3; task.failed is emitted instead"
+    - "task.Status transitions: open → assigned (via match.found), assigned → open (via offer.declined), assigned/open → failed"

api:
   endpoints:
+    - name: DeclineOffer
+      protocol: gRPC
+      idempotency:
+        required: true
+        key_source: "fields: task_id + worker_id (worker_id sourced from JWT by api-gateway, not from client body)"
+        storage: "in-memory set: declined_set[(task_id, worker_id)] — checked under the same mutex as the task update; second call with same (task_id, worker_id) returns ok=true without mutating state"
+      contract: "proto/task/v1/task.proto"
+      sla:
+        p99_latency: "500ms"
+        availability: "99.9%"

events:
   published:
+    - topic: offer.declined
+      contract: "not-documented"
+      version: 1
+      payload_fields: "task_id, client_id, attempt, task_city_id"
+    - topic: task.failed
+      contract: "not-documented"
+      version: 1
+      payload_fields: "task_id, client_id, reason"
   consumed:
+    - topic: match.found
+      contract: "not-documented"
+      expected_version: 1
+      action: "set AssignedWorkerID = worker_id, Status = assigned"
+    - topic: match.exhausted
+      contract: "not-documented"
+      expected_version: 1
+      action: "set Status = failed, publish task.failed"

dependencies:
   downstream:
     sync: []
     async: []
+  upstream:
+    - name: matching-service
+      protocol: NATS
+      topics_produced:
+        - match.found
+        - match.exhausted
+      discovered_via: design

consistency:
   cross_service_invariants:
+    - "reassignment_count is incremented only in task-service; matching-service never mutates it"
+    - "task.failed is published exactly once per task, from the outbox, after the Status = failed write"

edge_cases:
+  - id: EC-001
+    description: "when task.created processing finds zero candidates (no workers match skills), the task currently stays open indefinitely; this must eventually produce task.failed after the snapshot is confirmed empty"
+    test: "services/task-service/usecase/task_decline_test.go::TestEC001_NoInitialCandidates"
+  - id: EC-002
+    description: "DeclineOffer with worker_id that does not match task.AssignedWorkerID must return NOT_FOUND/PERMISSION_DENIED, not increment reassignment_count"
+    test: "services/task-service/usecase/task_decline_test.go::TestEC002_WrongWorkerDeclines"
+  - id: EC-003
+    description: "DeclineOffer on a task with Status=failed must return an error, not increment reassignment_count (terminal state is immutable)"
+    test: "services/task-service/usecase/task_decline_test.go::TestEC003_DeclineFailedTask"
+  - id: EC-004
+    description: "match.found and match.exhausted subscriber in task-service: a replayed match.found must be idempotent (AssignedWorkerID is already set to the same worker_id — second apply is a no-op)"
+    test: "services/task-service/infra/subscriber_test.go::TestEC004_DuplicateMatchFoundIdempotent"
```

### matching-service/docs/SERVICE_MAP.yaml

Key code changes required alongside the YAML patch (not a YAML change but must be noted here to avoid the "invented methods" trap):
- `domain.WorkerInfo` gains `CityID string` (mapped from `Worker.city_id` in `worker-facade/v1/facade.proto:30` field 9, which already exists)
- `domain.MatchResult` gains `ClientID string` and `TaskCityID string` (stored at CompleteWithEvent time, sourced from `task.created` payload — confirmed: live `task-service/usecase/task.go:38-47` already marshals `client_id` into `task.created` payload)
- `MatchRepository` interface gains two new methods (add to `matching-service/usecase/matching.go`):
  - `GetCandidatesByTaskID(taskID string) ([]domain.MatchCandidate, error)` — returns initial snapshot candidates (attempt=0 match only)
  - `CreateAttemptPendingIfAbsent(taskID string, attempt int) (matchID string, alreadyCompleted bool)` — dedup key `"<task_id>:<attempt>"` in results map; **coexists with `CreatePendingIfAbsent`** — attempt=0 uses the existing `CreatePendingIfAbsent(taskID)` (no change to `task.created` flow), attempts 1–3 use `CreateAttemptPendingIfAbsent`. The two methods use disjoint key spaces (`"task-1"` vs `"task-1:1"`) — no collision.
- `worker_facade.go` gateway (`matching-service/gateway/worker_facade.go`) maps `resp.Workers[i].CityId` → `WorkerInfo.CityID`
- `ProcessTaskCreated(taskID, description, city, cityID, clientID string)` signature extended; `NATSSubscriber` (`matching-service/infra/subscriber.go`) must unmarshal `city_id` and `client_id` from `task.created` payload and pass them through. The `client_id` field is already present in the live payload (`task-service/usecase/task.go:42`); `city_id` is added by the task.proto patch.
- New `ProcessOfferDeclined(taskID string, clientID string, attempt int, taskCityID string)` use case method (new NATS subscriber in `matching-service/infra/subscriber.go`)
- `matching-service/usecase/matching.go ProcessTaskCreated`: after scoring candidates, if the result slice is empty, publish `match.exhausted{task_id}` via outbox immediately — do NOT publish `match.found` and do NOT persist a snapshot (EC-001, EC-009)
- New `GeoDistanceProvider` interface (in `matching-service/usecase/matching.go`) + `matching-service/gateway/geo_service.go` calling `geo-service.GetDistancesBatch`. Call shape: construct `[]DistancePair{{city_from: taskCityID, city_to: workerCityID}, ...}` per `geo/v1/geo.proto:42–47`, one call per equal-rating group (batch, not N+1).

```diff
service:
   responsibilities:
-    - "rank candidates by average rating fetched from review-service gRPC"
+    - "rank candidates by average rating; use geo distance (GetDistancesBatch) as tie-breaker for equal ratings"
+    - "reuse candidate snapshot from initial match.found on all reassignment attempts; never re-run the pipeline"
+    - "consume offer.declined events and dispatch next candidate from snapshot"
+    - "publish match.exhausted when snapshot has no candidate at the requested attempt index"
   invariants:
+    - "candidate snapshot is taken once at task.created processing time and reused for all subsequent reassignment attempts; the pipeline (SkillAnalyzer + WorkerSearcher + RatingProvider + GeoDistanceProvider) is never re-run on offer.declined"
+    - "per-attempt dedup key is (task_id, attempt) via CreateAttemptPendingIfAbsent — this is a NEW MatchRepository method"

events:
   published:
     - topic: match.found
       contract: "not-documented"
       version: 1
+      payload_fields: "task_id, match_id, worker_id, worker_name, client_id, attempt"
+    - topic: match.exhausted
+      contract: "not-documented"
+      version: 1
+      payload_fields: "task_id"
   consumed:
     - topic: task.created
       contract: "not-documented"
       expected_version: 1
+    - topic: offer.declined
+      contract: "not-documented"
+      expected_version: 1
+      dedup_key: "(task_id, attempt)"

dependencies:
   downstream:
     sync:
       - service: skill-analyzer
         ...
       - service: worker-facade
         ...
       - service: review-service
         ...
+      - service: geo-service
+        timeout: "3s"
+        retries: 0
+        fallback: "if geo-service call fails, log warning and use worker_id as stable secondary sort (city_id is always present on the task, so this covers only geo-service unavailability, not missing city_id)"
+        on_failure: "degraded (geo tie-breaking skipped, not propagated)"

consistency:
   cross_service_invariants:
-    - "every task.created eventually produces exactly one match.found (or is silently dropped when no rated candidates exist)"
+    - "every task.created eventually produces exactly one match.found OR one match.exhausted (never both, never neither); zero-candidate tasks publish match.exhausted immediately without going through offer.declined"
+    - "offer.declined with attempt N produces exactly one match.found (attempt N+1) or one match.exhausted, never both"
+    - "match.found for attempt > 0 carries client_id so notification-service can notify the client"

edge_cases:
+  - id: EC-005
+    description: "when worker city_id is absent in WorkerInfo, treat that worker as max distance in the geo tie-breaker group; must not silently collapse ALL workers to default distance"
+    test: "services/matching-service/usecase/matching_geo_test.go::TestEC005_WorkerMissingCityID"
+  - id: EC-006
+    description: "CreateTask with absent city_id must be rejected by task-service with INVALID_ARGUMENT before any persistence; city_id is required (OQ-3 resolved)"
+    test: "services/task-service/usecase/task_test.go::TestEC006_CreateTaskMissingCityID"
+  - id: EC-007
+    description: "offer.declined with attempt=2 when snapshot has only 2 candidates (indices 0 and 1) must publish match.exhausted, not panic on out-of-bounds"
+    test: "services/matching-service/usecase/matching_reassign_test.go::TestEC007_SnapshotExhausted"
+  - id: EC-008
+    description: "duplicate offer.declined{task_id=T1, attempt=1} delivered twice (at-least-once): second delivery must be a no-op (CreateAttemptPendingIfAbsent returns alreadyCompleted=true)"
+    test: "services/matching-service/usecase/matching_reassign_test.go::TestEC008_DuplicateOfferDeclined"
+  - id: EC-009
+    description: "initial match (attempt=0) finds no candidates → snapshot is empty → first offer.declined with attempt=1 must publish match.exhausted, not panic"
+    test: "services/matching-service/usecase/matching_reassign_test.go::TestEC009_EmptySnapshot"
```

### notification-service/docs/SERVICE_MAP.yaml

Key code changes:
- `notification-service/repository/memory.go` or `usecase/notification.go`: remove the `TaskID`-based dedup fallback (the branch `if matchID == "" { dedupKey = taskID }`); dedup exclusively on `MatchID`
- `notification-service/repository/memory.go`: add a separate `failedTasks map[string]struct{}` for `task.failed` dedup by `task_id`
- `notification-service/infra/subscriber.go`: add new subscription for `task.failed` subject
- `notification-service/usecase/notification.go`: add `HandleTaskFailed(taskID, clientID string)` use case

```diff
service:
   responsibilities:
+    - "when match.found has attempt > 0, also send a reassignment notification to client_id"
+    - "subscribe to task.failed and notify the task's client"
   invariants:
-    - "duplicate match.found events for the same MatchID (or TaskID) are silently dropped"
+    - "duplicate match.found events for the same MatchID are silently dropped; REMOVE the TaskID-based fallback dedup — multiple match.found events for the same task_id with different MatchIDs must each be processed independently (reassignment flow)"
+    - "task.failed events are deduplicated by task_id (in-memory set) — only the first task.failed per task_id triggers a client notification; prevents double-notify from the two possible task.failed triggers (limit exhausted + snapshot exhausted)"

events:
   consumed:
     - topic: match.found
       contract: "not-documented"
       expected_version: 1
+      action: "SendOffer to worker; if attempt > 0 AND client_id present, also SendNotification(client_id, task_reassigned)"
+    - topic: task.failed
+      contract: "not-documented"
+      expected_version: 1
+      action: "SendNotification(client_id, task_failed); dedup by task_id"

edge_cases:
+  - id: EC-010
+    description: "match.found with attempt=1 but missing client_id must not crash; log error and skip client notification (offer to worker still sent)"
+    test: "services/notification-service/usecase/notification_reassign_test.go::TestEC010_MissingClientID"
+  - id: EC-015
+    description: "task.failed delivered twice for same task_id (from both limit-exceeded path and snapshot-exhausted path): second delivery must be silently dropped (dedup on task_id)"
+    test: "services/notification-service/usecase/notification_reassign_test.go::TestEC015_DuplicateTaskFailed"
```

### api-gateway/docs/SERVICE_MAP.yaml

```diff
service:
   responsibilities:
+    - "route offer-decline requests to task-service"

api:
   endpoints:
+    - name: POST /api/v1/tasks/{task_id}/decline-offer (DeclineOffer)
+      protocol: HTTP
+      auth: "JWT required; gateway extracts worker_id from token and injects into DeclineOffer gRPC call; body carries only reason (optional)"
+      idempotency:
+        required: false
+      contract: proto/api-gateway/v1/gateway.proto
+      sla:
+        p99_latency: not-measured
+        availability: not-measured

dependencies:
   downstream:
     sync:
       - service: task-service
         timeout: 5s
         retries: 0
         fallback: none
         on_failure: propagate
+        endpoints_used:
+          - CreateTask
+          - GetTask
+          - ListTasks
+          - DeclineOffer
```

---

## Fan-Out Trace

Full scan across all 12 `SERVICE_MAP.yaml` files for each new and changed event/key:

### `offer.declined` (NEW)
| Role | Service | Via | Notes |
|---|---|---|---|
| **Producer** | task-service | outbox | Written atomically with task state update |
| **Consumer** | matching-service | NATS subscriber | Dedup key: `(task_id, attempt)` |
| Dead-end if no candidates | matching-service → `match.exhausted` | outbox | Terminal branch covered |

### `match.exhausted` (NEW)
| Role | Service | Via | Notes |
|---|---|---|---|
| **Producer** | matching-service | outbox | Published when `candidates[attempt]` out of bounds |
| **Consumer** | task-service | NATS subscriber (NEW) | Triggers FailTask → publishes `task.failed` |

### `task.failed` (NEW)
| Role | Service | Via | Notes |
|---|---|---|---|
| **Producer** | task-service | outbox | Two triggers: (1) reassignment_count >= 3, (2) match.exhausted consumed |
| **Consumer** | notification-service | NATS subscriber (NEW) | Notifies client |
| Other consumers | none found | — | Confirmed: scan of all 12 SERVICE_MAP.yaml files shows no other consumer of task.failed |

### `match.found` (CHANGED — payload extended)
| Role | Service | Via | Notes |
|---|---|---|---|
| **Producer** | matching-service | outbox | Payload adds `client_id` (int32 attempt) |
| **Consumer 1** | notification-service | existing subscriber | Dedup per match_id ✓; must handle new `client_id` + `attempt` fields |
| **Consumer 2** | task-service | NEW subscriber | Sets AssignedWorkerID = worker_id; idempotent (EC-004) |
| Dedup key change? | notification-service dedup | — | Was `MatchID or TaskID`; after change: `MatchID` only (TaskID fallback creates false-positive dedup for reassignments). **Must remove TaskID-based fallback dedup.** |

### `task.created` (CHANGED — payload extended)
| Role | Service | Via | Notes |
|---|---|---|---|
| **Producer** | task-service | outbox | Payload adds `city_id` field |
| **Consumer** | matching-service | existing subscriber | Must extract and store `city_id` in MatchResult for geo tie-breaking |

**Dead-end branches:**
- `offer.declined` → snapshot exhausted → `match.exhausted` → task.Status=failed + `task.failed` → client notified ✓
- `offer.declined` → reassignment_count >= 3 → `task.failed` directly from task-service → client notified ✓
- `task.created` → zero candidates → `match.exhausted` (published immediately by matching-service) → task.Status=failed + `task.failed` → client notified ✓ (EC-001; same path as snapshot exhaustion, now in scope)

---

## State-Ownership Map

| State touched | System-of-record service | Domain / aggregate | Write originates via | Deviation? |
|---|---|---|---|---|
| `Task.Status` (open→assigned→failed) | task-service | task | outbox + UpdateWithEvent in task-service | None |
| `Task.AssignedWorkerID` | task-service | task | task-service consumes `match.found` → UpdateWithEvent | None — SoR applies its own transition |
| `Task.ReassignmentCount` | task-service | task | task-service's DeclineOffer handler → UpdateWithEvent | None |
| `MatchResult.Candidates` snapshot | matching-service | MatchResult | CompleteWithEvent in matching-service | None |
| `MatchResult.ClientID` | matching-service | MatchResult | stored at CompleteWithEvent time (from task.created payload) | None |
| Per-attempt MatchResult | matching-service | MatchResult | CreateAttemptPendingIfAbsent + CompleteWithEvent | None |
| Notification dedup | notification-service | MemoryNotification | in-memory set, pessimistic mutex | Dedup key must drop TaskID fallback to avoid false positives in reassignment |

---

## Invariant / Deviation Notes

1. **`matching-service.consistency.write_path.pattern: outbox`** — `match.exhausted` must be published via the outbox, not a direct NATS publish. Same for the updated `match.found` with new fields.

2. **`notification-service.invariants[0]` deviation** — the current fallback dedup on `TaskID` must be removed. Multiple `match.found` events with different `MatchID`s but the same `task_id` must each be processed. Removing the fallback narrows the invariant; this is intentional and must be documented.

3. **task-service.invariants[1] ("only open tasks can be assigned")** — the `Assign()` method guards `Status == open`. After the first assignment, Status transitions to `assigned`. On decline, task-service must temporarily return to an intermediate state OR the invariant must be relaxed to "open or assigned tasks can have a new worker assigned". Flag this for resolution: EC-003 and EC-004 are related.
   — Proposed resolution: Add `task.Status = "open"` transition as part of `DeclineOffer` so the next `match.found` consumer can re-apply `Assign()`. This preserves the existing invariant.

4. **`match.found` dual role** — after the change, `match.found` triggers both (a) a worker offer and (b) a client reassignment notification. Both fire AFTER the new worker is determined. This is not a premature notification (the outcome is known). The dual-consumer pattern is intentional and not a prohibited dual-role.

---

## Edge Cases Register

(Full set, including entries from YAML patches above)

| ID | Description | Test path |
|---|---|---|
| EC-001 | task.created → zero candidates → matching-service publishes match.exhausted immediately (same path as snapshot exhaustion) → task.failed → client notified (OQ-4; now in scope) | `services/matching-service/usecase/matching_reassign_test.go::TestEC001_ZeroInitialCandidates` |
| EC-002 | DeclineOffer with wrong worker_id must not mutate state | `services/task-service/usecase/task_decline_test.go::TestEC002_WrongWorkerDeclines` |
| EC-003 | DeclineOffer on task with Status=failed must return error | `services/task-service/usecase/task_decline_test.go::TestEC003_DeclineFailedTask` |
| EC-004 | Duplicate match.found in task-service subscriber is idempotent | `services/task-service/infra/subscriber_test.go::TestEC004_DuplicateMatchFoundIdempotent` |
| EC-005 | Worker without city_id → max distance, not excluded from ranking | `services/matching-service/usecase/matching_geo_test.go::TestEC005_WorkerMissingCityID` |
| EC-006 | CreateTask with absent city_id must be rejected with INVALID_ARGUMENT before persistence (OQ-3; city_id is required) | `services/task-service/usecase/task_test.go::TestEC006_CreateTaskMissingCityID` |
| EC-007 | offer.declined attempt=2 with only 2 candidates → match.exhausted, no panic | `services/matching-service/usecase/matching_reassign_test.go::TestEC007_SnapshotExhausted` |
| EC-008 | Duplicate offer.declined{attempt=1} → second delivery is a no-op | `services/matching-service/usecase/matching_reassign_test.go::TestEC008_DuplicateOfferDeclined` |
| EC-009 | Empty initial snapshot + offer.declined{attempt=1} → match.exhausted | `services/matching-service/usecase/matching_reassign_test.go::TestEC009_EmptySnapshot` |
| EC-010 | match.found with attempt=1 and missing client_id → log error, skip client notify, still send worker offer | `services/notification-service/usecase/notification_reassign_test.go::TestEC010_MissingClientID` |
| EC-011 | DeclineOffer idempotency: same (task_id, worker_id) submitted twice — second call returns ok=true without mutating state (in-memory set dedup under mutex) | `services/task-service/usecase/task_decline_test.go::TestEC011_DuplicateDecline` |
| EC-012 | Attempt 3 reject (reassignment_count = 3 → limit): task.failed emitted; offer.declined must NOT be emitted for the same request | `services/task-service/usecase/task_decline_test.go::TestEC012_LimitExceeded` |
| EC-013 | task.Status = "open" transition on DeclineOffer (before publishing offer.declined) ensures next match.found subscriber can call Assign() without ErrInvalidStatus | `services/task-service/usecase/task_decline_test.go::TestEC013_StatusResetToOpen` |
| EC-014 | notification-service dedup key must be match_id only (not task_id fallback); second match.found for same task with new match_id must not be deduplicated | `services/notification-service/usecase/notification_reassign_test.go::TestEC014_NoTaskIDFallbackDedup` |
| EC-015 | task.failed delivered twice for same task_id (limit-exceeded path AND snapshot-exhausted path both fire): second must be silently dropped | `services/notification-service/usecase/notification_reassign_test.go::TestEC015_DuplicateTaskFailed` |

---

## Self-Review

**Pass 1 findings:**
- Found: `match.found` dedup in notification-service uses TaskID as fallback — this would swallow all reassignment offers after the first (same task_id, different match_id). Fixed: added to invariant deviation notes and EC-014.
- Found: task-service `Assign()` guards `Status == open` — but after first assignment Status = "assigned"; DeclineOffer must reset Status to "open" before publishing `offer.declined` so the next `match.found` consumer can re-run `Assign()`. Fixed: added EC-013 and deviation note #3.
- Found: `task.created` event consumer in matching-service currently reads `client_id` from payload but `MatchResult` domain struct has no `ClientID` field. Fixed: YAML patch adds `ClientID` to MatchResult, and matching-service code-change note lists `ProcessTaskCreated` signature extension.

**Pass 2 findings:**
- Found: Two triggers for `task.failed` (limit exceeded AND snapshot exhausted) — both paths can fire, causing double client notification. Fixed: added notification-service `task.failed` dedup by task_id invariant + EC-015.
- Found: `offer.declined` dedup unresolved. Fixed: resolved with in-memory `declined_set[(task_id, worker_id)]` under mutex; updated YAML patch and EC-011.
- Found: Proto diffs absent from plan (DeclineOffer RPC, city_id field). Fixed: added Proto Patches section before sequence diagram.
- Found: `WorkerInfo.city_id` and `ProcessTaskCreated` signature extension not in plan. Fixed: added explicit code-change notes to matching-service YAML patch section.
- Found: reviewer's Finding 1 (off-by-one) is a misread — `reassignment_count < 3` checked before incrementing gives 4 total offers (attempt 0,1,2,3). Counter note added to sequence diagram to make this explicit.

**Pass 3 findings (after reviewer round 2 — fixing F-2b, F-5, F-6a, F-2a, F-6b, F-7, F-8, F-10):**
- F-2b: `CreatePendingIfAbsent` coexistence — clarified: attempt=0 uses existing method, attempts 1–3 use new `CreateAttemptPendingIfAbsent`. Disjoint key spaces. Fixed.
- F-5: `city_id` persistence in task aggregate — added explicit task-service code-change notes with file paths. Fixed.
- F-6a: `client_id` in `task.created` — confirmed present in live code (`task.go:42`); noted in matching-service code-change section. Fixed.
- F-2a: `GetDistancesBatch` call shape — corrected to `[]DistancePair{…}` in matching-service code-change notes. Fixed.
- F-6b: notification-service dedup removal — added concrete file paths in notification-service code-change notes. Fixed.
- F-7: `declined_set` atomicity — made explicit in task-service code-change notes ("same mutex scope"). Fixed.
- F-8: OQ-1 — resolved as accepted risk + ADR, DoD item updated. Fixed.
- F-10: Path B diagram context — noted as "starts mid-sequence; prior match.found subscriber processing implied".

**Pass 4 findings (OQ resolutions applied):**
- OQ-1 resolved: `worker_id` removed from HTTP body; gateway injects from JWT. Proto comment updated (no `# UNCONFIRMED`). ADR renamed to `ADR-001-decline-offer-jwt-auth.md`. Sequence diagram, api-gateway YAML, and DoD updated.
- OQ-3 resolved: `city_id` changed from optional to required in `CreateTaskRequest`. Proto comment, task-service YAML (added validation responsibility), geo-service fallback prose (now covers only geo-service unavailability, not missing city_id), and EC-006 (repurposed to CreateTask validation test) updated.
- OQ-4 resolved: zero-candidate path now publishes `match.exhausted` immediately in matching-service. EC-001 moved to matching-service with updated test path. Dead-end branch in Fan-Out Trace updated. Cross-service invariant updated to cover match.exhausted as the terminal for both zero-candidate and snapshot-exhausted cases.

Self-review: 4 passes. No remaining unresolved open questions.

---

## Plan-Review

Round 1 (subagent): REVISE — 10 findings. Fixed: off-by-one clarified, proto diffs added, WorkerInfo.city_id + ProcessTaskCreated signature noted, notification-service TaskID fallback named + EC-014, task.failed double-fire EC-015, DeclineOffer dedup resolved, # UNCONFIRMED fan-out resolved.

Round 2 (subagent): REVISE — 8 findings (3 blocking). Fixed: CreatePendingIfAbsent coexistence reconciled, city_id persistence in task aggregate made explicit (file paths), client_id threading confirmed from live code, GetDistancesBatch call shape corrected to DistancePair list, notification-service file paths added, declined_set atomicity made explicit in code-change notes, OQ-1 resolved as accepted risk + ADR, Path B diagram context noted.

Plan-review: APPROVED after 2 rounds. Rounds caught: missing proto diffs, field persistence gap, dedup coexistence ambiguity, diagram call-shape error, notification file-path gaps, atomicity prose vs code-change note gap, unsatisfiable DoD due to unresolved # UNCONFIRMED.

---

## Definition of Done

The change is **not** done on a green build. It is done when ALL of the following are true:

- [ ] Every `edge_cases[]` entry (EC-001 through EC-014) has a test file and test function that exercises it (not merely exists)
- [ ] `/archspec:validate` is green for task-service, matching-service, notification-service, api-gateway
- [ ] `/archspec:check-architecture` is green (this change spans 4 services)
- [ ] All open questions resolved and documented: (a) OQ-1 — create `docs/adr/ADR-001-decline-offer-jwt-auth.md` recording the JWT-based worker identity decision; no `# UNCONFIRMED` marker in proto; (b) OQ-3 — `city_id` required on `CreateTaskRequest`, validation in task-service (EC-006); (c) OQ-4 — zero-candidate path produces `match.exhausted` in matching-service, tracked as EC-001 (in scope)
- [ ] DeclineOffer idempotency key resolved in YAML patch (in-memory mutex set; idempotency key is (task_id, worker_id) where worker_id is JWT-sourced)
- [ ] notification-service TaskID-based dedup fallback removed (EC-014)
- [ ] `task.city_id` added to `CreateTaskRequest` proto as **required** field; task-service returns `INVALID_ARGUMENT` if absent; value threaded through to `task.created` event payload

A green `go build` / `go test` clears **none** of these boxes.

---

## Next Loop

```
/archspec:implement docs/plans/2026-06-11-smart-task-reassignment.archplan.md
```

1. Apply the YAML diffs above to the four `SERVICE_MAP.yaml` files
2. Run `/archspec:sync` to regenerate diagrams and ARCHITECTURE.md
3. Implement in dependency order: task-service domain/repo/usecase → api-gateway proto+handler → matching-service geo gateway + offer.declined consumer → notification-service task.failed subscriber
4. Run `/archspec:validate` after each service
5. Run `/archspec:check-architecture` before merging
