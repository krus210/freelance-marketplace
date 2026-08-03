## Why

Freelancer task offers currently stop at the first rejection because the system has no automated recovery path after an assigned worker declines. This leaves tasks stranded, hides reassignment progress from clients, and wastes the ranking work the platform already performs.

## What Changes

- Add an explicit offer rejection flow so a freelancer rejection triggers automated re-matching instead of manual intervention.
- Extend task lifecycle handling so the platform tracks reassignment attempts, caps retries at three, and marks the task as `failed` when the limit is exhausted.
- Extend matching so it excludes already-tried freelancers and breaks rating ties by physical distance to the task location.
- Extend notification handling so the next freelancer receives a fresh offer and the client is notified when reassignment happens or when all retries fail.
- Add the workflow documentation and planning artifacts needed to implement the feature, including a Mermaid diagram of the event-driven flow.

## Capabilities

### New Capabilities
- `smart-task-reassignment`: Automatically rematch rejected task offers, rank tied candidates by distance, notify the client about reassignment progress, and fail the task after three unsuccessful reassignments.

### Modified Capabilities
- None.

## Impact

- Affected services: `task-service`, `matching-service`, `notification-service`, `api-gateway`, `worker-facade`, and `geo-service`.
- Requires proto/gRPC contract changes in `proto/task/v1/task.proto`, `proto/api-gateway/v1/gateway.proto`, and `proto/geo/v1/geo.proto`.
- Requires new or changed NATS event handling between `task-service`, `matching-service`, and `notification-service`.
- Requires repository and domain model changes in task and matching flows to track assignment attempts and rejected workers.
