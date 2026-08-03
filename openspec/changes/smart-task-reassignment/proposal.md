## Why

Today, when `matching-service` produces the best candidate for a task, only the
top-ranked worker is ever offered the job. If that worker declines, the task
silently stalls: there is no rejection channel, no second-chance ranking, no
client communication, and no path to a `failed` outcome. Reassignment
infrastructure (the `ReassignmentCount` field on `Task`, the full ranked
`Candidates` list on `MatchResult`) is already in the data model but unused.

This change activates that infrastructure: a worker rejection triggers an
automatic re-match against the next-best candidate (with physical distance as
a tie-breaker), notifies the client on every reassignment, and caps the chain
at three retries before marking the task `failed`.

## What Changes

- **task-service** gains two gRPC RPCs — `RejectAssignment` and `MarkFailed` —
  and a NATS subscriber for `task.failed`. The task status machine grows two
  new transitions: `assigned → open` (with `ReassignmentCount++`) via
  `RejectAssignment`, and `open|assigned → failed` via the `task.failed`
  subscriber. A new `UpdateWithEvent` repo method writes the task and an
  outbox event atomically.
- **matching-service** persists `City` and `ClientID` on `MatchResult` and
  `City`/`Distance` on `MatchCandidate`. Initial ranking calls
  `geo-service.GetDistancesBatch` once and sorts by `rating DESC, distance
  ASC`. A new `HandleTaskRejected` use-case method consumes
  `task.rejected`, picks the next candidate excluding already-offered
  workers, and either emits a new `match.found` (with a fresh `match_id`),
  a `task.reassigned` event, or a `task.failed` event when the recursion
  cap or candidate list is exhausted.
- **notification-service** subscribes to `task.reassigned` and `task.failed`
  and sends a `SendNotification` to the task's `client_id` for each.
- **geo-service** is consumed but unchanged (`GetDistancesBatch` already
  returns pairwise distances).
- **worker-facade** is consumed but unchanged (`Worker.city_name` is already
  on the proto).

**Proto/gRPC contract change:** yes — `proto/task/v1/task.proto` gains
`RejectAssignment`, `RejectAssignmentRequest`, `RejectAssignmentResponse`,
`MarkFailed`, `MarkFailedRequest`, `MarkFailedResponse`. No other proto
changes.

## Capabilities

### New Capabilities

- `task-reassignment-orchestration`: matching-service behaviour — initial
  ranking with distance tie-break, rejection-triggered reassignment, the
  recursion cap, and emission of `match.found` / `task.reassigned` /
  `task.failed` events.
- `task-lifecycle-rejection`: task-service behaviour — the
  `RejectAssignment` RPC, the `assigned → open` transition with
  `ReassignmentCount++`, the `task.failed` subscriber that performs the
  `failed` transition, and the new `UpdateWithEvent` repository contract.
- `reassignment-notifications`: notification-service behaviour — the new
  subscribers on `task.reassigned` and `task.failed` that notify the task's
  client.

### Modified Capabilities

None. There are no existing specs in `openspec/specs/`.

## Impact

| Service | Change | Contract change |
|---|---|---|
| `task-service` | +2 RPCs, +1 NATS subscriber, +2 domain methods, +1 repo method, +1 use-case method | `task.proto` |
| `matching-service` | +1 use-case method (`HandleTaskRejected`), +1 gateway (`geo_client.go`), distance tie-break in ranking, +1 NATS subscriber, +City/ClientID on persisted domain types | none |
| `notification-service` | +2 NATS subscribers, +2 use-case handlers, +2 domain event types | none |
| `geo-service` | unchanged (called by matching-service for the first time) | none |
| `worker-facade` | unchanged (`Worker.city_name` already exists; matching-service now propagates it into `WorkerInfo`) | none |

Wire-level additions: new NATS subjects `task.rejected`, `task.reassigned`,
`task.failed`. New gRPC calls: `task-service.MarkFailed` (from matching-service
is no longer needed — chosen approach is NATS-only for state transitions).
