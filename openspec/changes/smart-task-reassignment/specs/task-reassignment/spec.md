## Purpose

Lets the platform automatically reassign tasks rejected by freelancers to the next best eligible candidate, applying physical distance as a tie-breaker when ratings are equal, up to a maximum of 3 reassignments.

## ADDED Requirements

### Requirement: Freelancer rejection of a task offer
The system SHALL allow a freelancer to reject an assigned task offer. Upon rejection, the freelancer's assignment SHALL be removed, the task's reassignment count incremented, and a NATS `task.rejected` event published.

#### Scenario: Freelancer successfully rejects an offer
- **WHEN** a freelancer rejects an offer for a task currently assigned to them and the reassignment count is less than 3
- **THEN** the task is unassigned, its reassignment count is incremented, and a NATS `task.rejected` event is published

### Requirement: Automated next-best candidate selection
The matching system SHALL subscribe to `task.rejected` and automatically identify the next best candidate from the pre-computed match candidate list.

#### Scenario: System finds and assigns next best candidate
- **WHEN** a `task.rejected` event is processed with a reassignment count less than or equal to 3, and another candidate exists in the MatchResult
- **THEN** the system publishes a `match.found` NATS event for that next candidate

### Requirement: Identical ratings distance tie-breaker
When ranking matching candidates, if multiple freelancers have identical ratings, the system SHALL calculate their physical distances from the task location via the geolocation service and use the shorter physical distance as a tie-breaker.

#### Scenario: Candidates sorted by distance when ratings are equal
- **WHEN** two freelancers are evaluated who have identical ratings of 5.0, but Worker A is 5km away from the task and Worker B is 20km away
- **THEN** Worker A is ranked ahead of Worker B in the candidates list

### Requirement: Recursion limit of three reassignments
The system SHALL limit the automatic reassignment process to a maximum of 3 reassignments. If the reassignment count exceeds 3, or if the candidate list is completely exhausted, the task status SHALL be updated to `failed` and a `match.failed` event published.

#### Scenario: Reassignment fails after recursion limit reached
- **WHEN** a freelancer rejects a task offer and the task's reassignment count becomes 4
- **THEN** the task status transitions to "failed" and no further matching attempts are made

#### Scenario: Reassignment fails when no more candidates exist
- **WHEN** a freelancer rejects a task offer and the matching service finds no more candidates in the MatchResult
- **THEN** a `match.failed` event is published, and the task status is updated to "failed"

### Requirement: Client notification of reassignment
The system SHALL automatically notify the task's client when a task is reassigned to a new freelancer.

#### Scenario: Client is notified about the new assignment
- **WHEN** a `match.found` NATS event is processed with a reassignment count greater than 0
- **THEN** a reassignment notification is sent to the client with the name of the newly matched freelancer
