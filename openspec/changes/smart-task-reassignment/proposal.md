## Why

The current task assignment pipeline is a one-way pipe: `task.created` → matching → `match.found` → notification (logs only). There is no way for a freelancer to reject an offer, and no mechanism to automatically re-match and offer the task to the next best candidate. The `ReassignmentCount` and `TaskStatusFailed` placeholders in task-service are defined but never exercised. This change closes the feedback loop, making the platform resilient to freelancer rejections without manual intervention.

## What Changes

- **RejectOffer RPC on worker-facade** — new gRPC method allowing a freelancer to reject a task offer. worker-facade gains an `infra/` layer (NATS publisher) to emit `offer.rejected` events. **Requires proto/gRPC contract change** on `proto/worker-facade/v1/facade.proto`.
- **Rejection handling in task-service** — new `infra/` NATS subscriber for `offer.rejected`; domain `Reject()` method that increments `ReassignmentCount`, tracks `RejectedWorkerIDs`, and transitions to `failed` when the count exceeds 3 or no candidates remain. Repository gains an `Update` method. Outbox publishes `task.rejected` (trigger re-match) or `task.failed` (terminal).
- **Reassignment matching in matching-service** — new `infra/` NATS subscriber for `task.rejected`; new `gateway/geo.go` calling `geo-service.GetDistancesBatch`; `WorkerInfo` mapping fixed to preserve `CityID`; reassignment ranking sorts by rating DESC then distance ASC (tie-breaker); excluded workers filtered from candidates. Initial matching remains rating-only (no distance). Emits `match.found` (candidates found) or `match.not_found` (no candidates after exclusion). **No proto change** — reassignment is triggered via NATS, not a new RPC.
- **Client notifications in notification-service** — new NATS subscriptions for `task.rejected` and `task.failed`; uses existing `SendNotification` RPC to notify the client. Fix: `SendNotification` usecase currently drops the `body` field from the proto request.
- **api-gateway** — new HTTP route and gRPC passthrough for `RejectOffer` to worker-facade. **No proto change** — uses the existing worker-facade client.
- **geo-service, review-service** — no changes needed. `GetDistancesBatch` and `GetAverageRating` already exist.

## Capabilities

### New Capabilities

- `offer-rejection`: Freelancer-facing offer rejection via a new `RejectOffer` gRPC RPC on worker-facade, publishing an `offer.rejected` NATS event with task and worker identifiers.
- `task-reassignment`: Automated re-matching loop triggered by offer rejection. Includes recursion limit (max 3 reassignments), distance-based tie-breaker for equal ratings (reassignment only, not initial matching), candidate exhaustion detection, task failure state, and client notification on both reassignment and failure.

### Modified Capabilities

(None — no existing specs in `openspec/specs/`.)

## Impact

**Services affected (5):**
- `worker-facade` — new `RejectOffer` RPC, new `infra/` layer (NATS publisher), proto change
- `task-service` — new `infra/` layer (NATS subscriber), domain `Reject()` method + `RejectedWorkerIDs` field, repository `Update` method, new outbox events (`task.rejected`, `task.failed`)
- `matching-service` — new `infra/` subscription (`task.rejected`), new `gateway/geo.go`, `WorkerInfo.CityID` mapping fix, reassignment ranking with distance tie-breaker, `match.not_found` event
- `notification-service` — new NATS subscriptions (`task.rejected`, `task.failed`), `SendNotification` body field fix
- `api-gateway` — new HTTP route for `RejectOffer`

**Services unchanged (7):** geo-service, review-service, skill-analyzer, worker-profile, portfolio-service, verification-service, config-service

**Proto/gRPC contract changes:** Yes — `proto/worker-facade/v1/facade.proto` gets a new `RejectOffer` RPC and `RejectOfferRequest`/`RejectOfferResponse` messages. No other proto files change.

**New NATS subjects (4):** `offer.rejected`, `task.rejected`, `task.failed`, `match.not_found`
