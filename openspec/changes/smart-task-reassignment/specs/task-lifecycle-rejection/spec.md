## Purpose

Lets `task-service` accept worker rejections of assigned tasks and
transition the task back to `open` with an incremented
`ReassignmentCount`, and lets it transition to `failed` when a
`task.failed` event is published by `matching-service`.

## ADDED Requirements

### Requirement: RejectAssignment transitions an assigned task back to open

The system SHALL expose a `RejectAssignment` gRPC RPC that accepts
`task_id`, `worker_id`, and an optional `reason`. When the task's current
status is `assigned` AND `assigned_worker_id == worker_id`, the system
SHALL set the status to `open`, clear `assigned_worker_id`, increment
`ReassignmentCount` by one, atomically persist the task and a
`task.rejected` outbox event, and return success.

#### Scenario: Valid rejection succeeds
- **WHEN** `RejectAssignment` is called for a task that is `assigned` to the rejecting worker
- **THEN** the task becomes `open` with `assigned_worker_id` cleared and `ReassignmentCount` incremented by one
- **AND** a `task.rejected` outbox event is published carrying `task_id`, `rejected_worker_id`, the new `reassignment_count`, the cumulative `excluded_workers` list (this worker plus all prior rejects), `client_id`, and `city`

#### Scenario: Rejection with mismatched worker is rejected
- **WHEN** `RejectAssignment` is called with a `worker_id` that does not match the task's `assigned_worker_id`
- **THEN** the system returns an error and does not change the task

#### Scenario: Rejection of a non-assigned task is rejected
- **WHEN** `RejectAssignment` is called for a task whose status is `open` or `failed`
- **THEN** the system returns an error and does not change the task

### Requirement: task.failed event transitions the task to failed

The system SHALL subscribe to the NATS subject `task.failed`. On receipt,
the system SHALL set the task's status to `failed` and persist the change.
The transition MUST be terminal: subsequent `task.failed` events for the
same task SHALL be no-ops.

#### Scenario: task.failed transitions an open task to failed
- **WHEN** a `task.failed` event arrives for a task whose status is `open`
- **THEN** the task's status becomes `failed`

#### Scenario: task.failed on a failed task is idempotent
- **WHEN** a `task.failed` event arrives for a task whose status is already `failed`
- **THEN** the system makes no further state changes and does not error

### Requirement: Atomic update with outbox event

The system SHALL persist a task update and a corresponding outbox event
in the same atomic operation via a new `UpdateWithEvent(task, subject,
payload)` repository method. If the persistence succeeds but the outbox
write does not, the system SHALL NOT commit either.

#### Scenario: Task update and outbox succeed together
- **WHEN** `RejectAssignment` succeeds
- **THEN** both the task row and the outbox event are persisted before the gRPC response returns

### Requirement: Status machine forbids illegal transitions

The system SHALL continue to enforce the existing status machine
constraints. The transition `open → failed` and `assigned → failed` are
permitted. The transition `failed → anything` SHALL be rejected.

#### Scenario: failed tasks reject further assignments
- **WHEN** an attempt is made to transition a `failed` task to `assigned`
- **THEN** the system returns `ErrInvalidStatus`
