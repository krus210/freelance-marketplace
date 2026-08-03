## Purpose

Allows a freelancer to reject a task offer they have received, emitting a rejection event that triggers the automated reassignment workflow.

## ADDED Requirements

### Requirement: Freelancer can reject a task offer

The system SHALL expose a `RejectOffer` gRPC RPC on worker-facade that accepts a `task_id` and `worker_id` and returns a success indicator. The RPC MUST validate that both fields are non-empty and return `InvalidArgument` if either is missing.

#### Scenario: Successful rejection

- **WHEN** a freelancer calls `RejectOffer` with a valid `task_id` and `worker_id`
- **THEN** the system returns `success: true` with a confirmation

#### Scenario: Missing task_id

- **WHEN** `RejectOffer` is called with an empty `task_id`
- **THEN** the system returns `InvalidArgument` with an error message indicating `task_id` is required

#### Scenario: Missing worker_id

- **WHEN** `RejectOffer` is called with an empty `worker_id`
- **THEN** the system returns `InvalidArgument` with an error message indicating `worker_id` is required

### Requirement: Rejection publishes an offer.rejected event

The system SHALL publish an `offer.rejected` event to NATS containing the `task_id` and `worker_id` whenever a `RejectOffer` call is processed successfully. The event MUST be published via the transactional outbox pattern to ensure delivery.

#### Scenario: Event published on rejection

- **WHEN** a freelancer rejects an offer via `RejectOffer`
- **THEN** an `offer.rejected` event is published to NATS with the `task_id` and `worker_id`

#### Scenario: Event not published on validation failure

- **WHEN** `RejectOffer` is called with missing fields and returns `InvalidArgument`
- **THEN** no `offer.rejected` event is published

### Requirement: Rejection is exposed via HTTP through api-gateway

The system SHALL expose the `RejectOffer` functionality through an HTTP endpoint on api-gateway that proxies the request to worker-facade's gRPC `RejectOffer` RPC. The endpoint MUST accept `task_id` and `worker_id` as request parameters.

#### Scenario: HTTP rejection succeeds

- **WHEN** a client sends an HTTP request to the rejection endpoint with valid `task_id` and `worker_id`
- **THEN** api-gateway proxies the request to worker-facade and returns the rejection result

#### Scenario: HTTP rejection with missing fields

- **WHEN** a client sends an HTTP request to the rejection endpoint with missing `task_id` or `worker_id`
- **THEN** api-gateway returns a `400 Bad Request` error
