## Purpose

Automatically reassigns a task to the next best freelancer when an offer is rejected, using cached candidate ranking with geo-based tiebreaking, bounded by a configurable reassignment limit.

## ADDED Requirements

### Requirement: Matching-service subscribes to offer.rejected events
The matching-service SHALL subscribe to the `offer.rejected` NATS subject and initiate the reassignment pipeline when a rejection event is received.

#### Scenario: Rejection triggers reassignment
- **WHEN** matching-service receives an `offer.rejected` event for a task with cached candidates
- **THEN** matching-service selects the next best candidate and initiates a new offer

#### Scenario: Rejection for unknown task
- **WHEN** matching-service receives an `offer.rejected` event for a task with no cached candidate list
- **THEN** matching-service logs a warning and takes no further action

### Requirement: Candidate list is cached per task
The matching-service SHALL store the full ranked candidate list (up to 10 candidates) for each task, not only the top match. The cached list SHALL include worker ID, name, rating score, and city for each candidate.

#### Scenario: Candidate list cached on initial match
- **WHEN** matching-service completes the initial matching pipeline for a task
- **THEN** the full ranked candidate list is stored in the repository keyed by task ID

#### Scenario: Cached candidates include city for geo lookup
- **WHEN** candidates are cached
- **THEN** each candidate entry includes the worker's city ID for distance calculation

### Requirement: Next candidate selection with geo tiebreaking
When selecting the next candidate, the system SHALL pick the highest-rated candidate who has not yet been offered the task. If multiple candidates have identical ratings, the candidate physically closest to the task location (via geo-service distance calculation) SHALL be preferred.

#### Scenario: Next candidate by rating
- **WHEN** the top-rated candidate rejects and the next candidate has a lower rating
- **THEN** the next-highest-rated candidate is selected

#### Scenario: Geo tiebreak for equal ratings
- **WHEN** two candidates have identical ratings and the first rejects
- **THEN** the candidate with the smaller distance to the task city is selected

#### Scenario: Already-offered candidates are excluded
- **WHEN** selecting the next candidate
- **THEN** candidates who have already been offered the task (accepted or rejected) are excluded from selection

### Requirement: Reassignment publishes task.reassigned event
When a new candidate is selected for reassignment, matching-service SHALL publish a `task.reassigned` NATS event containing `task_id`, `new_worker_id`, `new_worker_name`, `reassignment_count`, and `client_id`.

#### Scenario: Reassignment event published
- **WHEN** matching-service selects a new candidate after a rejection
- **THEN** a `task.reassigned` event is published to NATS

### Requirement: task-service enforces reassignment limit
The task-service SHALL track `ReassignmentCount` per task and SHALL enforce a maximum of 3 reassignment attempts. When the limit is reached, the task status SHALL be set to `failed`.

#### Scenario: Reassignment count incremented
- **WHEN** matching-service requests a reassignment for a task
- **THEN** task-service increments `ReassignmentCount` and returns the updated count

#### Scenario: Reassignment limit reached
- **WHEN** `ReassignmentCount` reaches 3 for a task
- **THEN** task-service sets the task status to `failed` and publishes a `task.match_failed` NATS event

#### Scenario: Task status transitions to failed
- **WHEN** a task's `ReassignmentCount` reaches the maximum
- **THEN** the task status transitions from `open` to `failed`

#### Scenario: Reassignment within limit
- **WHEN** `ReassignmentCount` is less than 3
- **THEN** task-service allows the reassignment to proceed and returns the updated count

### Requirement: task.match_failed event published
When a task reaches the maximum reassignment limit, task-service SHALL publish a `task.match_failed` NATS event containing `task_id`, `client_id`, and `reassignment_count`.

#### Scenario: Match failure event published
- **WHEN** a task's reassignment count reaches 3
- **THEN** a `task.match_failed` event is published to NATS with `task_id`, `client_id`, and `reassignment_count`
