## Context

Today, `matching-service` only ever offers the top-ranked candidate of a
task. If that candidate declines, nothing happens — there is no
rejection channel, the client is not informed, and the task never moves
to `failed`. The data model already carries `Task.ReassignmentCount` and
the full ranked `MatchResult.Candidates`, so the change wires up
existing infrastructure rather than redesigning storage.

The work touches three services (`task-service`, `matching-service`,
`notification-service`) and one proto (`proto/task/v1/task.proto`).
`geo-service` and `worker-facade` are consumed but unchanged.

## Goals / Non-Goals

**Goals**
- Worker rejection automatically triggers a re-offer to the next-best
  candidate, with physical distance as a tie-breaker.
- The client is notified on every successful reassignment.
- After at most three retries, the task moves to `failed` and the
  client is notified.
- Every state transition flows through the existing outbox → NATS
  pattern; no synchronous gRPC mutations from one service to another's
  internal state.

**Non-Goals**
- No changes to how candidates are sourced (still skill-search + rating
  lookup); distance is purely a tie-breaker, not a primary filter.
- No retry with broader search criteria; if the candidate list of 10 is
  exhausted, the task fails.
- No persistence of rejection reason beyond the event payload.
- No new service. All changes extend existing services.

## Decisions

### Decision: Recursion limit is checked in matching-service, not task-service

**Choice:** matching-service decides whether to retry or fail by inspecting
the `reassignment_count` field of the `task.rejected` event payload. When
the value exceeds 3 (or the candidate list is exhausted), it emits
`task.failed` to NATS. task-service subscribes and applies the
transition.

**Alternatives considered:**
- task-service could host the rule and refuse to publish `task.rejected`
  when the cap is reached. Rejected: task-service has no view of the
  remaining candidate pool, so it can't decide alone.
- matching-service could gRPC-call `task-service.MarkFailed` synchronously.
  Rejected: this introduces a sync state mutation from one service to
  another where every other transition is async via NATS — breaks the
  pattern.

**Rationale:** keeps the failure rule co-located with the data it needs
(candidate pool + counter) and keeps state transitions flowing through
NATS, matching the existing outbox pattern.

### Decision: State transitions stay in task-service

**Choice:** every task status change (`assigned → open`, `open|assigned
→ failed`) is applied by task-service, either via its own gRPC
(`RejectAssignment`) or via its `task.failed` NATS subscriber.
matching-service never mutates the task directly.

**Rationale:** preserves a single owner for the task aggregate.

### Decision: Distance is fetched in one batched gRPC call

**Choice:** matching-service calls
`geo-service.GetDistancesBatch` once with up to 10 `(task_city, worker_city)`
pairs after the candidate list is built. Distances are sorted
client-side. The `WorkerInfo.City` field is propagated from
`worker-facade`'s `Worker.city_name` (already on the proto).

**Alternatives considered:**
- Per-worker `GetDistance` calls. Rejected: 10× the gRPC roundtrips.
- Pulling distances in `worker-facade` ahead of time. Rejected: keeps
  worker-facade unaware of the task and the matching use case.

**Rationale:** the batched endpoint already exists; one roundtrip per
match attempt is cheap and keeps geo-service as the single source of
geographic truth.

### Decision: Notification dedup key stays at match_id

**Choice:** the dedup store in notification-service continues to key on
`match_id`. matching-service generates a fresh `match_id` per attempt so
retry offers are not silently dropped.

**Alternatives considered:** switch the dedup key to `(task_id, attempt)`.
Rejected: more invasive, and the new-match_id-per-attempt approach
already sidesteps the dedup collision cleanly without touching
notification dedup logic.

**Rationale:** minimal change to notification-service; the dedup record
is still meaningful per offer.

### Decision: Domain fields extended, not replaced

**Choice:** `MatchCandidate` gains `City string` and `Distance float64`;
`MatchResult` gains `ClientID string` and `City string`. No field is
renamed. The proto wire shape of `GetMatchResultResponse` is unchanged
because `MatchCandidate` proto only exposes `worker_id`, `score`, `name`
today — we do not surface city/distance to API consumers in this change.

**Rationale:** internal sort keys are domain concerns; surfacing them on
the API is a separate decision.

### Decision: Reassignment events are emitted via matching-service outbox

**Choice:** `task.reassigned` and `task.failed` are published by
matching-service through its existing `OutboxPublisher`. The payloads
include `client_id` (read from the persisted `MatchResult.ClientID`).

**Rationale:** matching-service already owns the outbox that publishes
`match.found`; reusing it for the new events keeps publishing uniform.

## Architecture mapping

| Layer | New logic |
|---|---|
| `matching-service/domain/` | `MatchCandidate.City`, `MatchCandidate.Distance`, `MatchResult.ClientID`, `MatchResult.City`, new event types `TaskRejectedEvent`, `TaskReassignedEvent`, `TaskFailedEvent` |
| `matching-service/usecase/` | new `GeoProvider` interface, new `HandleTaskRejected(event)` method on `MatchingUseCase`, distance sort, attempt counter, exclusion-list filtering |
| `matching-service/repository/` | new `GetByTaskID(taskID)` method; `CreatePendingIfAbsent` persists `ClientID` + `City`; `CompleteWithEvent` persists per-candidate `City`/`Distance` |
| `matching-service/gateway/` | new `geo_client.go` implementing `GeoProvider`; `worker_facade.go` maps `Worker.city_name` → `WorkerInfo.City` |
| `matching-service/infra/` | `NATSSubscriber` adds `task.rejected` handler; `OutboxPublisher` already publishes arbitrary subjects — used for `task.reassigned` and `task.failed` |
| `task-service/domain/` | new `Task.Reject(workerID, reason)` method (`assigned → open`, `++ReassignmentCount`); new `Task.Fail()` method (`open|assigned → failed`); reuse `ErrInvalidStatus` for illegal transitions |
| `task-service/repository/` | new `UpdateWithEvent(task, subject, payload)` method (atomic write + outbox enqueue) |
| `task-service/usecase/` | new `RejectAssignment(taskID, workerID, reason)` method; new `HandleTaskFailed(event)` method |
| `task-service/handler/` | new RPC handler for `RejectAssignment` |
| `task-service/infra/` | new `NATSSubscriber` registration on `task.failed` |
| `notification-service/domain/` | new `TaskReassignedEvent`, `TaskFailedEvent` types |
| `notification-service/usecase/` | new `HandleTaskReassigned(event)` and `HandleTaskFailed(event)` methods |
| `notification-service/infra/` | `NATSSubscriber` adds handlers for `task.reassigned` and `task.failed` |
| `proto/task/v1/task.proto` | new RPCs `RejectAssignment` and `MarkFailed` (note: `MarkFailed` RPC is defined for API symmetry even though the transition is driven by NATS — see Risks) |

## Wire-level additions

- New NATS subject `task.rejected` — published by task-service, consumed
  by matching-service. Payload: `task_id, rejected_worker_id,
  reassignment_count (post-increment), excluded_workers[], client_id,
  city`.
- New NATS subject `task.reassigned` — published by matching-service,
  consumed by notification-service. Payload: `task_id, client_id,
  new_worker_id, attempt`.
- New NATS subject `task.failed` — published by matching-service,
  consumed by task-service and notification-service. Payload:
  `task_id, client_id, reason`.
- New gRPC method `TaskService.RejectAssignment(task_id, worker_id,
  reason) → (accepted, reassignment_count)` on task-service.
- New gRPC method `TaskService.MarkFailed(task_id, reason) → (success)`
  on task-service (declared for API completeness; the `failed` transition
  is driven by NATS in this design, see Risks).

## Risks / Trade-offs

- **[Risk] `MarkFailed` gRPC is declared but unused in the happy path.**
  → Mitigation: keep it for an operator-driven kill switch and for
  parity with the existing RPC surface. Document clearly that the
  reassignment-failure path uses NATS.
- **[Risk] In-memory storage means `ReassignmentCount` and candidate
  lists are lost on restart.** → Mitigation: in line with the rest of
  the repo, document as a known limitation; durable storage is a
  separate change.
- **[Risk] Recursion rule lives in matching-service but the counter lives
  in task-service.** A misbehaving matching-service instance could
  retry beyond the cap. → Mitigation: the cap is enforced purely from
  the `reassignment_count` field in the event payload, which
  task-service writes; matching-service cannot forge a lower value
  because it does not write the event.
- **[Risk] `notification-service` dedup is per `match_id`, not per
  `(task_id, worker_id)`.** A worker could in theory be offered the same
  task twice if matching-service were buggy and reused the match_id.
  → Mitigation: matching-service uses a new `match_id` per attempt;
  verified by unit tests in the matching use case.
- **[Risk] No broader-search fallback when the initial 10 candidates are
  exhausted.** → Mitigation: documented as a non-goal; future change
  can add an expanded search criteria pool.

## Migration Plan

- `make proto` first (task.proto gains two RPCs); commit `proto/` and
  `gen/` together.
- Domain and use-case changes in matching-service, then gateway wiring
  in `main.go` (new `GeoProvider`).
- Domain and use-case changes in task-service, then handler and infra
  wiring in `main.go`.
- notification-service changes last, since it depends on the new
  subjects.
- Deploy in any order; the new subjects are ignored until subscribers
  exist on each side.
- Rollback: revert the deploys. Since no service emits a `task.rejected`
  before matching-service subscribes, no in-flight rejections can leak.

## Open Questions

None. The spec-driven `design.md` is marked optional by the spec-driven
schema; we kept it because the change spans multiple services and has
real architectural decisions to record.
