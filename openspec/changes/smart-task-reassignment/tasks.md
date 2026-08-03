## 1. Proto changes

- [x] 1.1 Add `RejectAssignment` and `MarkFailed` RPCs to `proto/task/v1/task.proto` with their request/response messages
- [x] 1.2 Run `make proto` from the repo root to regenerate `gen/task/v1/`
- [x] 1.3 Commit `proto/` and `gen/` together (deferred to user — no auto-commits)

## 2. task-service domain and repository

- [x] 2.1 In `services/task-service/domain/models.go`, add `Task.Reject(workerID string) error` (requires `assigned` status + matching `assigned_worker_id`; transitions to `open`, increments `ReassignmentCount`, clears `assigned_worker_id`)
- [x] 2.2 In the same file, add `Task.Fail() error` (allows `open` or `assigned` → `failed`)
- [x] 2.3 In `services/task-service/repository/memory.go`, add `UpdateWithEvent(task, subject, payload)` that writes the task and an `OutboxEvent` atomically and add it to the `TaskRepository` interface in `usecase/task.go`

## 3. task-service use case, handler, infra

- [x] 3.1 Add `TaskUseCase.RejectAssignment(taskID, workerID, reason string) (*domain.Task, error)` in `services/task-service/usecase/task.go`; on success marshal and emit a `task.rejected` outbox payload with `task_id`, `rejected_worker_id`, `reassignment_count`, `excluded_workers`, `client_id`, `city`
- [x] 3.2 Add `TaskUseCase.HandleTaskFailed(event domain.TaskFailedEvent)` that loads the task, calls `Fail`, persists via `UpdateWithEvent` with subject `task.failed` (no-op if already `failed`)
- [x] 3.3 In `services/task-service/handler/grpc.go`, add a gRPC handler for `RejectAssignment` and add `MarkFailed` for API completeness (may return `Unimplemented` if not driven by RPC; design says NATS is the driver)
- [x] 3.4 In `services/task-service/infra/`, subscribe to NATS subject `task.failed` and route events to `TaskUseCase.HandleTaskFailed`
- [x] 3.5 In `services/task-service/main.go`, wire the new NATS subscriber alongside the existing outbox publisher

## 4. matching-service domain types

- [x] 4.1 In `services/matching-service/domain/models.go`, add `City string` and `Distance float64` to `MatchCandidate`
- [x] 4.2 Add `ClientID string` and `City string` to `MatchResult`
- [x] 4.3 Add domain event types `TaskRejectedEvent`, `TaskReassignedEvent`, `TaskFailedEvent`

## 5. matching-service gateway and use case

- [x] 5.1 In `services/matching-service/usecase/matching.go`, add a `GeoProvider` interface with `GetDistances(ctx, pairs)` returning `[]float64`
- [x] 5.2 Add `geo GeoProvider` to `MatchingUseCase` and wire it in `NewMatchingUseCase`
- [x] 5.3 Modify `ProcessTaskCreated`: after building the candidate list, call `GeoProvider.GetDistances` once with `(task.city, w.city)` pairs; sort by `rating DESC, distance ASC`; persist `City` and `Distance` on each `MatchCandidate`
- [x] 5.4 Implement `HandleTaskRejected(event TaskRejectedEvent)`:
  - load `MatchResult` by `task_id`
  - if `event.reassignment_count > 3` OR every candidate is in `event.excluded_workers` → emit `task.failed` via the existing outbox, return
  - otherwise pick the next candidate not in `excluded_workers`, generate a new `match_id`, persist, emit `task.reassigned` and `match.found` via the outbox
- [x] 5.5 Add `MaxReassignmentAttempts = 3` constant in `usecase/matching.go`

## 6. matching-service repository and gateway wiring

- [x] 6.1 Add `GetByTaskID(taskID string) (*domain.MatchResult, error)` to `MatchRepository` and `MemoryMatchRepository` in `services/matching-service/repository/`
- [x] 6.2 Update `MemoryMatchRepository.CreatePendingIfAbsent` to accept `clientID` and `city`; thread them through `ProcessTaskCreated` and persist on `MatchResult`
- [x] 6.3 Create `services/matching-service/gateway/geo_client.go` implementing `GeoProvider` via the generated `geo.v1.GeoServiceClient.GetDistancesBatch`
- [x] 6.4 Edit `services/matching-service/gateway/worker_facade.go` so the proto→domain mapping copies `Worker.city_name` into `WorkerInfo.City`
- [x] 6.5 In `services/matching-service/main.go`, instantiate the geo client, read `GEO_SERVICE_ADDR` from env, pass it into `NewMatchingUseCase`

## 7. matching-service infra

- [x] 7.1 In `services/matching-service/infra/subscriber.go`, add a `SubscribeTaskRejected` handler that deserializes the event and calls `MatchingUseCase.HandleTaskRejected`
- [x] 7.2 Subscribe to `task.rejected` in the same `main.go` startup that already subscribes to `task.created`
- [x] 7.3 Confirm the existing `OutboxPublisher` can publish arbitrary subjects (no code change expected — just document the new subjects `task.reassigned`, `task.failed` as constants in the matching package)

## 8. notification-service

- [x] 8.1 In `services/notification-service/domain/`, add `TaskReassignedEvent` and `TaskFailedEvent` types
- [x] 8.2 In `services/notification-service/usecase/notification.go`, add `HandleTaskReassigned` and `HandleTaskFailed`; both call `SendNotification(recipient_id=client_id, type=...)`
- [x] 8.3 In `services/notification-service/infra/subscriber.go`, subscribe to `task.reassigned` and `task.failed` and route to the new use-case methods
- [x] 8.4 Wire the new subscribers in `services/notification-service/main.go`

## 9. Tests

- [x] 9.1 `services/task-service/usecase/`: unit test `Task.Reject` for valid reject, mismatched worker, non-assigned task
- [x] 9.2 `services/task-service/usecase/`: unit test `Task.Fail` for open→failed, assigned→failed, idempotency on already-failed
- [x] 9.3 `services/matching-service/usecase/`: unit test distance tie-break with equal ratings
- [x] 9.4 `services/matching-service/usecase/`: unit test `HandleTaskRejected` happy path (new match_id, task.reassigned emitted)
- [x] 9.5 `services/matching-service/usecase/`: unit test `HandleTaskRejected` recursion cap (4th rejection emits task.failed)
- [x] 9.6 `services/matching-service/usecase/`: unit test `HandleTaskRejected` exclusion list (rejected worker never re-offered)
- [x] 9.7 `services/notification-service/usecase/`: unit test `HandleTaskReassigned` and `HandleTaskFailed` invoke `SendNotification` with the right `recipient_id` and `type`

## 10. Verification

- [x] 10.1 From the repo root: `make build` — all 12 services compile
- [x] 10.2 From the repo root: `go test ./...` — all tests pass
- [x] 10.3 `make run-local` — start all services, manually exercise one full rejection→reassignment→offer cycle and one rejection→failed cycle via grpcurl on the seeded task ids (deferred to user — requires nats-server on :4222 and a live environment)
