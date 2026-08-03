## Purpose

Automatically re-matches a task to the next best freelancer when an offer is rejected, with a distance-based tie-breaker for equal ratings, a maximum reassignment limit, candidate exhaustion detection, and client notification on both reassignment and terminal failure.

## ADDED Requirements

### Requirement: Rejection triggers automated re-matching

The system SHALL subscribe to `offer.rejected` NATS events on task-service. When an `offer.rejected` event is received, task-service SHALL record the rejecting worker's ID in the task's `RejectedWorkerIDs` list, increment `ReassignmentCount`, and decide whether to trigger re-matching or mark the task as failed.

#### Scenario: First rejection triggers re-matching

- **WHEN** task-service receives an `offer.rejected` event for a task with `ReassignmentCount = 0`
- **THEN** task-service increments `ReassignmentCount` to 1, adds the worker ID to `RejectedWorkerIDs`, and publishes a `task.rejected` event

#### Scenario: Duplicate rejection from same worker is ignored

- **WHEN** task-service receives an `offer.rejected` event for a task where the `worker_id` is already in `RejectedWorkerIDs`
- **THEN** task-service ignores the event without incrementing `ReassignmentCount` or publishing a new event

### Requirement: Maximum 3 reassignments before failure

The system SHALL enforce a maximum of 3 reassignment attempts. When `ReassignmentCount` exceeds 3, task-service SHALL set the task status to `failed` and publish a `task.failed` event instead of a `task.rejected` event.

#### Scenario: Third rejection triggers fourth reassignment attempt

- **WHEN** task-service receives an `offer.rejected` event and `ReassignmentCount` is 3
- **THEN** task-service increments `ReassignmentCount` to 4, which exceeds the limit of 3

#### Scenario: Reassignment count exceeds limit

- **WHEN** `ReassignmentCount` exceeds 3 after incrementing
- **THEN** task-service sets the task status to `failed` and publishes a `task.failed` event with the `task_id`, `client_id`, and reason `max_reassignments_exceeded`

### Requirement: Candidate exhaustion triggers failure

The system SHALL transition a task to `failed` when matching-service reports that no candidates remain after excluding rejected workers, regardless of the reassignment count. matching-service SHALL publish a `match.not_found` event when all skill-matching workers have been rejected.

#### Scenario: All candidates exhausted

- **WHEN** matching-service runs reassignment matching and all skill-matching workers are in the `RejectedWorkerIDs` list
- **THEN** matching-service publishes a `match.not_found` event with the `task_id` and reason `no_candidates`

#### Scenario: Task fails on candidate exhaustion

- **WHEN** task-service receives a `match.not_found` event
- **THEN** task-service sets the task status to `failed` and publishes a `task.failed` event with the `task_id`, `client_id`, and reason `no_candidates`

### Requirement: Reassignment matching uses distance as tie-breaker for equal ratings

The system SHALL rank reassignment candidates by average rating descending, and when two or more candidates have identical ratings, the candidate with the shorter physical distance to the task location SHALL rank higher. Distance SHALL be calculated using geo-service's `GetDistancesBatch` RPC between the task's city and each candidate worker's city. This tie-breaker applies to reassignment matching only; initial matching SHALL remain rating-only without distance.

#### Scenario: Two candidates with equal ratings ranked by distance

- **WHEN** two reassignment candidates have the same average rating and one is closer to the task city
- **THEN** the closer candidate is ranked higher and offered the task first

#### Scenario: Candidate with higher rating always wins over closer candidate

- **WHEN** one candidate has a higher rating than another but is farther from the task city
- **THEN** the higher-rated candidate is ranked higher regardless of distance

#### Scenario: Worker city unknown to geo-service

- **WHEN** a candidate worker's city is not recognized by geo-service
- **THEN** the worker's distance is treated as maximum (infinity) so they lose all distance tie-breakers but remain ranked by rating

#### Scenario: Initial matching does not use distance

- **WHEN** matching-service processes a `task.created` event (initial matching)
- **THEN** candidates are ranked by rating descending only, without any distance calculation or geo-service call

### Requirement: Reassignment matching excludes rejected workers

The system SHALL exclude all workers listed in `RejectedWorkerIDs` from the candidate set during reassignment matching. The `task.rejected` event payload SHALL include the full `rejected_worker_ids` list so that matching-service can filter without querying task-service.

#### Scenario: Rejected worker excluded from re-matching

- **WHEN** matching-service processes a `task.rejected` event with `rejected_worker_ids` containing worker W1
- **THEN** worker W1 is not included in the candidate set, even if they would otherwise be the highest-rated match

#### Scenario: Multiple rejected workers all excluded

- **WHEN** three workers have rejected offers and matching-service processes the next `task.rejected` event
- **THEN** all three rejected worker IDs are excluded from the candidate set

### Requirement: Reassignment matching publishes match result

The system SHALL publish a `match.found` event when reassignment matching finds at least one candidate after exclusions, and a `match.not_found` event when zero candidates remain. The `match.found` event SHALL contain the `task_id`, `worker_id`, `worker_name`, and `match_id` of the best-ranked candidate.

#### Scenario: Reassignment finds a new candidate

- **WHEN** matching-service runs reassignment matching and at least one candidate remains after exclusions
- **THEN** matching-service publishes a `match.found` event with the best-ranked candidate's details

#### Scenario: Reassignment finds no candidates

- **WHEN** matching-service runs reassignment matching and zero candidates remain after exclusions
- **THEN** matching-service publishes a `match.not_found` event with the `task_id` and reason `no_candidates`

### Requirement: Client is notified on reassignment

The system SHALL notify the task's client when a reassignment is triggered. notification-service SHALL subscribe to `task.rejected` NATS events and send a notification to the client using the existing `SendNotification` mechanism with the client's ID as the recipient.

#### Scenario: Client receives reassignment notification

- **WHEN** notification-service receives a `task.rejected` event
- **THEN** notification-service sends a notification to the client identified by `client_id` indicating the task is being reassigned

### Requirement: Client is notified on task failure

The system SHALL notify the task's client when a task transitions to `failed` status. notification-service SHALL subscribe to `task.failed` NATS events and send a notification to the client.

#### Scenario: Client receives failure notification on max reassignments

- **WHEN** a task fails because the reassignment count exceeded 3 and notification-service receives the `task.failed` event
- **THEN** notification-service sends a notification to the client indicating the task has failed due to no available worker

#### Scenario: Client receives failure notification on candidate exhaustion

- **WHEN** a task fails because no candidates remained after exclusions and notification-service receives the `task.failed` event
- **THEN** notification-service sends a notification to the client indicating the task has failed due to no available worker

### Requirement: SendNotification preserves body field

The system SHALL include the `body` field from `SendNotificationRequest` in the notification delivery. The current implementation that drops the `body` field MUST be fixed so that client notifications on reassignment and failure contain meaningful message content.

#### Scenario: Notification includes body text

- **WHEN** `SendNotification` is called with `type`, `recipient_id`, `title`, and `body`
- **THEN** the notification is processed with all four fields, including `body`
