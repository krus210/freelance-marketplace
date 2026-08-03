## Purpose

Ensure rejected task offers continue through an automatic, bounded reassignment workflow so clients receive either a replacement freelancer or a final failed outcome without manual intervention.

## ADDED Requirements

### Requirement: Rejection triggers bounded automatic reassignment
The system SHALL start a reassignment workflow when the currently offered freelancer rejects a task offer. The workflow SHALL increment the reassignment attempt count, SHALL stop after three reassignment attempts, and SHALL mark the task as `failed` when no eligible freelancer can be offered within that limit.

#### Scenario: Rejection within the reassignment limit
- **WHEN** the currently offered freelancer rejects a task and the task has remaining reassignment attempts
- **THEN** the system increments the reassignment count and starts a new matching cycle for the same task

#### Scenario: Rejection reaches the reassignment limit
- **WHEN** the currently offered freelancer rejects a task and the rejection would exceed the maximum of three reassignments
- **THEN** the system marks the task status as `failed`
- **AND** the system does not create another freelancer offer for that task

#### Scenario: No eligible freelancer remains before the limit is exhausted
- **WHEN** the reassignment workflow cannot find any freelancer who has not already been tried for the task
- **THEN** the system marks the task status as `failed`
- **AND** the system ends the reassignment workflow for that task

### Requirement: Ranking uses distance as the rating tie-breaker
The system SHALL rank candidate freelancers by average rating in descending order. When two or more candidates have the same average rating, the system SHALL rank those tied candidates by ascending physical distance between the freelancer location and the task location.

#### Scenario: Higher rating outranks shorter distance
- **WHEN** one candidate has a higher average rating than another candidate for the same task
- **THEN** the higher-rated candidate is ranked first regardless of distance

#### Scenario: Distance breaks a rating tie
- **WHEN** multiple candidates for the same task have identical average ratings
- **THEN** the candidate closest to the task location is ranked first

#### Scenario: Previously tried freelancer is excluded from reranking
- **WHEN** a reassignment workflow selects the next freelancer after one or more earlier offers for the same task
- **THEN** the ranking excludes every freelancer who has already received or rejected an offer for that task

### Requirement: Client receives reassignment progress notifications
The system SHALL notify the client when a task is reassigned to a new freelancer after a rejection. The system SHALL also notify the client when the reassignment workflow terminates with a `failed` task outcome.

#### Scenario: Client notified about successful reassignment
- **WHEN** the system selects a new freelancer after a rejection
- **THEN** the client receives a notification that the task was reassigned and another offer is in progress

#### Scenario: Client notified about failed reassignment
- **WHEN** the task is marked `failed` because the reassignment workflow reached the retry limit or found no remaining eligible freelancer
- **THEN** the client receives a notification that reassignment failed

### Requirement: Workflow visualization is maintained
The change artifacts SHALL include a Mermaid diagram that describes the rejection, reassignment, notification, and failure flow for Smart Task Reassignment.

#### Scenario: Workflow diagram is present in the design artifacts
- **WHEN** an engineer reviews the Smart Task Reassignment design artifacts
- **THEN** the artifacts include a Mermaid diagram showing rejection, rematching, client notification, and failure termination states
