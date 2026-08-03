## Purpose

Enables freelancers to reject task offers, triggering the automated reassignment pipeline so the task can be matched to the next best candidate.

## ADDED Requirements

### Requirement: Freelancer can reject an offer
The system SHALL provide a mechanism for a freelancer to reject a task offer. The rejection SHALL include the task ID, the worker ID, and an optional rejection reason.

#### Scenario: Freelancer rejects an offer
- **WHEN** a freelancer submits a rejection for a task offer
- **THEN** the system records the rejection and publishes an `offer.rejected` NATS event containing `task_id`, `worker_id`, and `reason`

#### Scenario: Rejection includes required fields
- **WHEN** a rejection is submitted
- **THEN** the `task_id` and `worker_id` fields SHALL be non-empty; `reason` MAY be empty

### Requirement: Rejection event is published to NATS
The notification-service SHALL publish an `offer.rejected` NATS event when a freelancer rejects an offer. The event payload SHALL be JSON with keys `task_id`, `worker_id`, and `reason`.

#### Scenario: Rejection event published
- **WHEN** a freelancer rejects an offer via the `RejectOffer` RPC
- **THEN** an `offer.rejected` event is published to NATS with the correct payload

#### Scenario: Rejection event is idempotent
- **WHEN** the same rejection is submitted twice for the same task and worker
- **THEN** only one `offer.rejected` event is published

### Requirement: Rejection RPC endpoint
The notification-service SHALL expose a `RejectOffer` gRPC RPC that accepts `worker_id`, `task_id`, and optional `reason`, and returns `(success bool, notification_id string)`.

#### Scenario: Valid rejection accepted
- **WHEN** `RejectOffer` is called with valid `worker_id` and `task_id`
- **THEN** the RPC returns `success: true` and a generated `notification_id`

#### Scenario: Rejection with missing worker_id
- **WHEN** `RejectOffer` is called with an empty `worker_id`
- **THEN** the RPC returns `success: false` and an error
