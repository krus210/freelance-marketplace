## 1. Proto & Codegen

- [ ] 1.1 Add `RejectOffer` RPC, `RejectOfferRequest{task_id, worker_id}`, and `RejectOfferResponse{success}` to `proto/worker-facade/v1/facade.proto`
- [ ] 1.2 Run `make proto` to regenerate `gen/worker-facade/v1/`

## 2. worker-facade: RejectOffer RPC & NATS Publisher

- [ ] 2.1 Add outbox queue to `repository/memory.go` — `OutboxEvent` struct, `CreateWithEvent` method, `PollEvents` and `MarkPublished` methods (following task-service's pattern)
- [ ] 2.2 Add `OutboxWriter` interface to `usecase/facade.go` and `RejectOffer(taskID, workerID string) bool` method to `FacadeUseCase`
- [ ] 2.3 Add `RejectOffer` handler to `handler/grpc.go` with `InvalidArgument` validation for empty `task_id` or `worker_id`; extend `FacadeUseCase` interface
- [ ] 2.4 Create `infra/outbox_publisher.go` — NATS publisher for `offer.rejected` subject, polling outbox events and publishing JSON `{"task_id", "worker_id"}`
- [ ] 2.5 Update `main.go` to connect to NATS, wire outbox publisher goroutine alongside existing gRPC server

## 3. task-service: Rejection Handling & Reassignment State

- [ ] 3.1 Add `RejectedWorkerIDs []string` field to `Task` in `domain/models.go`; add `Reject(workerID string) error` method (duplicate check, append, increment count, return error if already rejected); add `Fail() error` method (guard `status == "open"`, set to `failed`); add `ErrAlreadyRejected` sentinel error
- [ ] 3.2 Add `Update(task *domain.Task) error` and `UpdateWithEvent(task *domain.Task, subject string, payload []byte) error` methods to `repository/memory.go`
- [ ] 3.3 Add `HandleOfferRejected(taskID, workerID string)` and `HandleMatchNotFound(taskID string)` methods to `usecase/task.go`; `HandleOfferRejected` calls `Reject()`, then publishes `task.rejected` or `task.failed` via `UpdateWithEvent` depending on count; `HandleMatchNotFound` calls `Fail()` and publishes `task.failed`
- [ ] 3.4 Create `infra/subscriber.go` — NATS subscriber for `offer.rejected` and `match.not_found`; define `OfferRejectedHandler` and `MatchNotFoundHandler` interfaces
- [ ] 3.5 Update `main.go` to wire NATS subscriber alongside existing outbox publisher

## 4. matching-service: Geo Gateway & Reassignment Matching

- [ ] 4.1 Add `CityID string` field to `WorkerInfo` in `domain/models.go`; add `ReassignmentEvent` struct (`TaskID`, `Description`, `City`, `RejectedWorkerIDs`, `ReassignmentCount`); add `MatchNotFoundEvent` struct (`TaskID`, `Reason`)
- [ ] 4.2 Fix `gateway/worker_facade.go` `WorkerInfo` mapping to include `CityID` from proto `Worker.city_id` field
- [ ] 4.3 Create `gateway/geo.go` — gRPC client to geo-service `:50060` implementing `DistanceProvider` interface; call `GetDistancesBatch` with `[]CityPair{taskCity, workerCity}` for all candidates
- [ ] 4.4 Add `DistanceProvider` interface to `usecase/matching.go`; add `ProcessReassignment(taskID, description, city string, rejectedWorkerIDs []string)` method — filter excluded workers, fetch ratings, fetch distances via `GetDistancesBatch`, sort by rating DESC then distance ASC, publish `match.found` or `match.not_found`
- [ ] 4.5 Update `repository/memory.go` to support reassignment rounds (key by `task_id + reassignment_count` or add `CreateReassignment` path)
- [ ] 4.6 Update `infra/subscriber.go` to subscribe to `task.rejected` alongside `task.created`
- [ ] 4.7 Update `infra/outbox.go` to publish `match.not_found` events in addition to `match.found`
- [ ] 4.8 Update `main.go` to dial geo-service `:50060` (env `GEO_SERVICE_ADDR`), wire geo gateway, pass `DistanceProvider` to usecase

## 5. notification-service: Client Notifications & Body Fix

- [ ] 5.1 Add `TaskRejectedEvent` struct (`TaskID`, `ClientID`, `ReassignmentCount`) and `TaskFailedEvent` struct (`TaskID`, `ClientID`, `Reason`) to `domain/models.go`
- [ ] 5.2 Fix `SendNotification` in `usecase/notification.go` to accept and use `body` parameter; add `HandleTaskRejected(event)` and `HandleTaskFailed(event)` methods that call `SendNotification` with client-facing messages
- [ ] 5.3 Fix `SendNotification` handler in `handler/grpc.go` to pass `body` from proto request to usecase; extend `NotificationUseCase` interface
- [ ] 5.4 Update `infra/subscriber.go` to subscribe to `task.rejected` and `task.failed` alongside `match.found`; define `TaskRejectedHandler` and `TaskFailedHandler` interfaces
- [ ] 5.5 Update `main.go` to wire new subscriber handlers

## 6. api-gateway: HTTP Reject Route

- [ ] 6.1 Add `RejectOffer(taskID, workerID string) (bool, error)` method to `gateway/facade.go` wrapping the gRPC call
- [ ] 6.2 Add `POST /api/tasks/reject` HTTP handler to `handler/http.go` that parses `task_id` and `worker_id`, calls `gateway.RejectOffer`, returns `400` on missing fields
- [ ] 6.3 Register the new HTTP route in `main.go`

## 7. Verification

- [ ] 7.1 Run `make build` from the repo root and verify all 12 services compile
- [ ] 7.2 Run `go test ./...` from the repo root and verify all tests pass
- [ ] 7.3 Run `openspec validate --all --strict` to verify spec consistency
