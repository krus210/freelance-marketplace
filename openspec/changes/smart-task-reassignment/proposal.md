## Why

When a freelancer rejects a task offer, the system currently has no automated response — the task sits idle with no further matching attempt. This change introduces automatic reassignment: on rejection, the system identifies the next best freelancer from the cached candidate list and triggers a new offer, repeating up to 3 times before marking the task as failed.

## What Changes

- **Rejection event flow**: A new `offer.rejected` NATS event is published (by notification-service) when a freelancer declines an offer, and consumed by matching-service to trigger re-matching.
- **Candidate list caching**: matching-service stores the full ranked candidate list (top 10) instead of only the top match, enabling fast re-selection without re-running the full matching pipeline.
- **Geo-based tiebreaking**: When candidates have identical ratings, physical distance between the freelancer's city and the task location (via geo-service) breaks the tie.
- **Reassignment counter enforcement**: task-service tracks `ReassignmentCount` and enforces the 3-attempt limit; on exhaustion the task status transitions to `failed`.
- **Client notifications**: notification-service sends a notification to the client when a reassignment occurs and when a task is marked as failed.
- **New NATS subjects**: `offer.rejected` (freelancer → system), `task.reassigned` (matching → notification), `task.match_failed` (task-service → notification).

## Capabilities

### New Capabilities

- `offer-rejection`: Freelancer can reject an offer, triggering the reassignment pipeline.
- `smart-reassignment`: Automatic re-matching from cached candidates with geo tiebreaking, bounded by a 3-attempt limit.
- `client-notification`: Client receives notifications about reassignment events and task failure.

### Modified Capabilities

<!-- No existing specs to modify -->

## Impact

**Affected services:**

- **matching-service** (50053): New NATS subscriber for `offer.rejected`; candidate list caching in repository; geo-service gateway for distance-based tiebreaking; new NATS publisher for `task.reassigned`.
- **task-service** (50052): `ReassignmentCount` enforcement logic; new `AssignWithRejection` use case; new NATS publisher for `task.match_failed`; status transition to `failed`.
- **notification-service** (50062): New NATS subscribers for `task.reassigned` and `task.match_failed`; `SendOffer` RPC gains rejection callback trigger; new `SendClientNotification` RPC.
- **geo-service** (50060): No changes — existing `GetDistance` and `GetDistancesBatch` RPCs are reused.

**Proto/gRPC contract changes:**

- **matching-service proto**: New RPC `GetNextCandidate` to retrieve the next best candidate from the cached list; `FindMatchRequest` gains `reassignment_count` field.
- **notification-service proto**: New RPC `SendClientNotification` for client-facing notifications; `SendOffer` response gains `offer_id` for rejection correlation.
- **task-service proto**: New RPC `RecordRejection` to increment reassignment count and check limit; `Task` message exposes `reassignment_count` field (already exists in domain).

**NATS subjects (new):**

| Subject | Publisher | Subscriber(s) |
|---------|-----------|---------------|
| `offer.rejected` | notification-service | matching-service |
| `task.reassigned` | matching-service | notification-service |
| `task.match_failed` | task-service | notification-service |
