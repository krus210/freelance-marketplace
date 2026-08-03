## Why

Currently, when a freelancer rejects a task offer, the system does not handle the rejection, leaving the task unassigned or orphaned without attempting to find another match. Real-time marketplace efficiency requires an automated, intelligent re-matching process to instantly reassign rejected tasks to the next best eligible worker.

## What Changes

- **Reject Offer Endpoint**: Introduce a `RejectTask` RPC to `TaskService` (and `GatewayService`) and REST endpoint `POST /api/v1/tasks/:id/reject` on `api-gateway` to allow freelancers to reject task offers.
- **Automated Re-Matching Event**: Implement transactional outbox events to publish a `task.rejected` event when an offer is rejected, triggering automated re-matching.
- **Next Best Freelancer Selection**: Update `matching-service` to subscribe to `task.rejected` and select the next best candidate from the pre-computed and ranked candidate list.
- **Tie-breaker Ranking Logic**: Integrate `geo-service` lookup in `matching-service` candidate ranking to use physical distance between the freelancer and the task as a tie-breaker when ratings are identical.
- **Recursion Limit**: Limit the reassignment recursion to a maximum of 3 times. If all fail or candidates are exhausted, update the task status to `Failed`.
- **Stakeholder Communication**: Trigger NATS `match.found` to notify the client via `notification-service` upon task reassignment.

## Capabilities

### New Capabilities

- `task-reassignment`: Automatic reassignment of rejected task offers to the next-best ranked freelancers up to 3 times, incorporating rating-and-distance tie-breaker logic and client notification.

### Modified Capabilities

None.

## Impact

- **Affected Services**: `api-gateway`, `task-service`, `matching-service`, `notification-service`.
- **APIs**: New `RejectTask` RPC on `TaskService` and `GatewayService` (requires Protobuf contract changes). New REST endpoint on `api-gateway`.
- **NATS Subjects**: New `task.rejected` and `match.failed` events. Existing `match.found` event is enriched with `reassignment_count` and `client_id` fields.
