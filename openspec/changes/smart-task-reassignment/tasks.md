## 1. Contracts and event payloads

- [x] 1.1 Add `RejectTaskOffer` to `proto/task/v1/task.proto` and `proto/api-gateway/v1/gateway.proto`, including request and response fields needed to identify the task and rejecting worker.
- [x] 1.2 Add `ResolveCityByName` to `proto/geo/v1/geo.proto` and extend generated code with any event payload changes required for reassignment-aware `match.found`.
- [x] 1.3 Run `make proto` and update all affected imports and compile-time interfaces.

## 2. Task lifecycle and rejection orchestration

- [x] 2.1 Extend `task-service` domain and repository state to track assignment attempts, current assigned worker, and bounded reassignment transitions.
- [x] 2.2 Implement `RejectTaskOffer` and `match.found` handling in `task-service`, including outbox publication of `task.offer-rejected` and `task.reassignment-failed`.
- [x] 2.3 Expose the rejection flow through `api-gateway` gRPC and HTTP adapters.

## 3. Rematching and ranking

- [x] 3.1 Extend `matching-service` worker and candidate models to carry geo identifiers and attempted-worker exclusions.
- [x] 3.2 Add `geo-service` city-name resolution and a new `matching-service` geo gateway for task city normalization and batch distance lookups.
- [x] 3.3 Implement rematching from `task.offer-rejected`, including rating-first sorting, distance tie-breaking, and `match.none-found`/`match.found` publication.

## 4. Notifications

- [x] 4.1 Extend `notification-service` subscribers and use cases so `match.found` sends a worker offer and a client reassignment notice when reassignment_count is greater than zero.
- [x] 4.2 Handle `task.reassignment-failed` in `notification-service` and send a final client failure notification.

## 5. Verification

- [x] 5.1 Add focused tests for reassignment limits, attempted-worker exclusion, distance tie-breaking, and client notification triggers across the touched services.
- [x] 5.2 Run `make build` and `go test ./...`.
