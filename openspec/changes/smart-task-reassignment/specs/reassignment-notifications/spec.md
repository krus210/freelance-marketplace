## Purpose

Lets `notification-service` inform the task's client when a task is
reassigned to a new worker or when a task is declared failed after
exhausting reassignments.

## ADDED Requirements

### Requirement: task.reassigned event notifies the client

The system SHALL subscribe to the NATS subject `task.reassigned`. On
receipt, the system SHALL send a notification to the task's `client_id`
with type `task.reassigned` and a body that includes the task id and the
new worker id.

#### Scenario: Successful reassignment sends a client notification
- **WHEN** a `task.reassigned` event arrives with a valid `client_id`, `task_id`, and `new_worker_id`
- **THEN** the system calls `SendNotification` with `recipient_id = client_id` and `type = "task.reassigned"`

#### Scenario: Missing client_id is logged and dropped
- **WHEN** a `task.reassigned` event arrives without a `client_id`
- **THEN** the system logs the missing field and does not call `SendNotification`

### Requirement: task.failed event notifies the client

The system SHALL subscribe to the NATS subject `task.failed`. On receipt,
the system SHALL send a notification to the task's `client_id` with type
`task.failed`.

#### Scenario: Failure sends a client notification
- **WHEN** a `task.failed` event arrives with a valid `client_id` and `task_id`
- **THEN** the system calls `SendNotification` with `recipient_id = client_id` and `type = "task.failed"`

### Requirement: Worker offers continue to be deduplicated by match_id

The system SHALL continue to deduplicate `match.found` events by their
`match_id`. Because matching-service now generates a fresh `match_id` per
retry, an offer sent for the retry SHALL NOT be dropped as a duplicate.

#### Scenario: Retry offer is delivered
- **WHEN** a `match.found` event for retry arrives with `match_id = B` after a prior event with `match_id = A`
- **THEN** the system delivers the offer (it does not collide with the dedup record of `match_id = A`)
