## Purpose

Lets `matching-service` automatically re-offer a task to the next-best
candidate when the currently-offered worker rejects it, using physical
distance as a tie-breaker when ratings are equal, and caps the chain at
three retries before declaring the task unmatchable.

## ADDED Requirements

### Requirement: Initial ranking uses distance as a tie-breaker

The system SHALL rank candidate workers for a task by `rating DESC` and,
when two candidates have identical ratings, by `distance_to_task ASC`. The
distance SHALL be the great-circle distance (km) between the worker's
city and the task's city, obtained from `geo-service`.

#### Scenario: Distinct ratings
- **WHEN** two candidates have ratings 4.8 and 4.5
- **THEN** the candidate with rating 4.8 is ranked first regardless of distance

#### Scenario: Tied ratings broken by distance
- **WHEN** two candidates have rating 4.7 and the task is in city A
- **AND** worker X is 5 km from A while worker Y is 50 km from A
- **THEN** worker X is ranked first

#### Scenario: Tied ratings and tied distances
- **WHEN** two candidates have identical rating and identical distance to the task
- **THEN** the order between them is unspecified but both remain in the ranked candidate list

### Requirement: Reassignment is triggered by a task.rejected event

The system SHALL consume the NATS `task.rejected` event and SHALL, on
receipt, attempt to select the next-best candidate for the task excluding
all `worker_id`s in the event's exclusion list.

#### Scenario: Reassignment proceeds when candidates remain
- **WHEN** a `task.rejected` event arrives for a task that has untried candidates
- **THEN** the system emits a new `match.found` event with the next-best candidate and a freshly generated `match_id`

#### Scenario: Reassignment skips already-offered workers
- **WHEN** a `task.rejected` event lists worker W1 as rejected
- **THEN** the system SHALL NOT select W1 again as the next candidate for the same task

### Requirement: Recursion is capped at three retries

The system SHALL allow at most three reassignments after the original
offer. The `task.rejected` event payload carries `reassignment_count` (the
post-increment value). When `reassignment_count > 3`, or when no untried
candidate remains, the system SHALL emit `task.failed` and SHALL NOT emit
a new `match.found`.

#### Scenario: Fourth rejection triggers failure
- **WHEN** a `task.rejected` event arrives with `reassignment_count = 4`
- **THEN** the system emits `task.failed` and emits no new `match.found`

#### Scenario: Third rejection triggers the third retry
- **WHEN** a `task.rejected` event arrives with `reassignment_count = 3`
- **THEN** the system attempts to pick the next candidate and emits a new `match.found` if one is available

#### Scenario: Exhausted candidate list triggers failure
- **WHEN** a `task.rejected` event arrives and every candidate in the ranked list is in the exclusion list
- **THEN** the system emits `task.failed` regardless of `reassignment_count`

### Requirement: Each retry emits a fresh match_id

The system SHALL generate a new `match_id` for every `match.found` event,
including the ones produced by reassignment. The `task_id` SHALL remain
the same across all retries for the same task.

#### Scenario: Retry uses a different match_id
- **WHEN** matching-service emits `match.found` for the original offer with `match_id = A`
- **AND** then emits `match.found` for the next retry
- **THEN** the retry's `match_id` is not equal to `A`

### Requirement: Successful reassignment notifies the client

The system SHALL emit a `task.reassigned` NATS event every time a retry
selects a new candidate. The payload SHALL include `task_id`, `client_id`,
`new_worker_id`, and `attempt` (the attempt number, 1-indexed, where the
original offer is attempt 1).

#### Scenario: Retry produces a task.reassigned event
- **WHEN** matching-service picks the next-best candidate for retry
- **THEN** matching-service SHALL emit `task.reassigned` with `attempt = 2` (or higher) and the new worker
- **AND** the payload SHALL contain the `client_id` of the task
