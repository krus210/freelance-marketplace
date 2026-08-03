## 1. Proto changes

- [ ] 1.1 Add `RejectAssignment` and `MarkFailed` RPCs to `proto/task/v1/task.proto` with their request/response messages
- [ ] 1.2 Run `make proto` from the repo root to regenerate `gen/task/v1/`
- [ ] 1.3 Commit `proto/` and `gen/` together

## 2. task-service domain and repository

- [ ] 2.1 In `services/task-service/domain/models.go`, add `Task.Reject(workerID string) error` (requires `assigned` status + matching `assigned_worker_id`; transitions to `open`, increments `ReassignmentCount`, clears `assigned_worker_id`)
- [ ] 2.2 In the same file, add `Task.Fail() error` (allows `open` or `assigned` → `failed`)
- [ ] 2.3 In `services/task-service/repository/memory.go`, add `UpdateWithEvent(task, subject, payload)` that writes the task and an `OutboxEvent` atomically and add it to the `TaskRepository` interface in `usecase/task.go`

## 3. task-service use case, handler, infra

- [ ] 3.1 Add `TaskUseCase.RejectAssignment(taskID, workerID, reason string) (*domain.Task, error)` in `services/task-service/usecase/task.go`; on success marshal and emit a `task.rejected` outbox payload with `task_id`, `rejected_worker_id`, `reassignment_count`, `excluded_workers`, `client_id`, `city`
- [ ] 3.2 Add `TaskUseCase.HandleTaskFailed(event domain.TaskFailedEvent)` that loads the task, calls `Fail`, persists via `UpdateWithEvent` with subject `task.failed` (no-op if already `failed`)
- [ ] 3.3 In `services/task-service/handler/grpc.go`, add a gRPC handler for `RejectAssignment` and add `MarkFailed` for API completeness (may return `Unimplemented` if not driven by RPC; design says NATS is the driver)
- [ ] 3.4 In `services/task-service/infra/`, subscribe to NATS subject `task.failed` and route events to `TaskUseCase.HandleTaskFailed`
- [ ] 3.5 In `services/task-service/main.go`, wire the new NATS subscriber alongside the existing outbox publisher

## 4. matching-service domain types

- [ ] 4.1 In `services/matching-service/domain/models.go`, add `City string` and `Distance float64` to `MatchCandidate`
- [ ] 4.2 Add `ClientID string` and `City string` to `MatchResult`
- [ ] 4.3 Add domain event types `TaskRejectedEvent`, `TaskReassignedEvent`, `TaskFailedEvent`

## 5. matching-service gateway and use case

- [ ] 5.1 In `services/matching-service/usecase/matching.go`, add a `GeoProvider` interface with `GetDistances(ctx, pairs)` returning `[]float64`
- [ ] 5.2 Add `geo GeoProvider` to `MatchingUseCase` and wire it in `NewMatchingUseCase`
- [ ] 5.3 Modify `ProcessTaskCreated`: after building the candidate list, call `GeoProvider.GetDistances` once with `(task.city, w.city)` pairs; sort by `rating DESC, distance ASC`; persist `City` and `Distance` on each `MatchCandidate`
- [ ] 5.4 Implement `HandleTaskRejected(event TaskRejectedEvent)`:
  - load `MatchResult` by `task_id`
  - if `event.reassignment_count > 3` OR every candidate is in `event.excluded_workers` → emit `task.failed` via the existing outbox, return
  - otherwise pick the next candidate not in `excluded_workers`, generate a new `match_id`, persist, emit `task.reassigned` and `match.found` via the outbox
- [ ] 5.5 Add `MaxReassignmentAttempts = 3` constant in `usecase/matching.go`

## 6. matching-service repository and gateway wiring

- [ ] 6.1 Add `GetByTaskID(taskID string) (*domain.MatchResult, error)` to `MatchRepository` and `MemoryMatchRepository` in `services/matching-service/repository/`
- [ ] 6.2 Update `MemoryMatchRepository.CreatePendingIfAbsent` to accept `clientID` and `city`; thread them through `ProcessTaskCreated` and persist on `MatchResult`
- [ ] 6.3 Create `services/matching-service/gateway/geo_client.go` implementing `GeoProvider` via the generated `geo.v1.GeoServiceClient.GetDistancesBatch`
- [ ] 6.4 Edit `services/matching-service/gateway/worker_facade.go` so the proto→domain mapping copies `Worker.city_name` into `WorkerInfo.City`
- [ ] 6.5 In `services/matching-service/main.go`, instantiate the geo client, read `GEO_SERVICE_ADDR` from env, pass it into `NewMatchingUseCase`

## 7. matching-service infra

- [ ] 7.1 In `services/matching-service/infra/subscriber.go`, add a `SubscribeTaskRejected` handler that deserializes the event and calls `MatchingUseCase.HandleTaskRejected`
- [ ] 7.2 Subscribe to `task.rejected` in the same `main.go` startup that already subscribes to `task.created`
- [ ] 7.3 Confirm the existing `OutboxPublisher` can publish arbitrary subjects (no code change expected — just document the new subjects `task.reassigned`, `task.failed` as constants in the matching package)

## 8. notification-service

- [ ] 8.1 In `services/notification-service/domain/`, add `TaskReassignedEvent` and `TaskFailedEvent` types
- [ ] 8.2 In `services/notification-service/usecase/notification.go`, add `HandleTaskReassigned` and `HandleTaskFailed`; both call `SendNotification(recipient_id=client_id, type=...)`
- [ ] 8.3 In `services/notification-service/infra/subscriber.go`, subscribe to `task.reassigned` and `task.failed` and route to the new use-case methods
- [ ] 8.4 Wire the new subscribers in `services/notification-service/main.go`

## 9. Tests

- [ ] 9.1 `services/task-service/usecase/`: unit test `Task.Reject` for valid reject, mismatched worker, non-assigned task
- [ ] 9.2 `services/task-service/usecase/`: unit test `Task.Fail` for open→failed, assigned→failed, idempotency on already-failed
- [ ] 9.3 `services/matching-service/usecase/`: unit test distance tie-break with equal ratings
- [ ] 9.4 `services/matching-service/usecase/`: unit test `HandleTaskRejected` happy path (new match_id, task.reassigned emitted)
- [ ] 9.5 `services/matching-service/usecase/`: unit test `HandleTaskRejected` recursion cap (4th rejection emits task.failed)
- [ ] 9.6 `services/matching-service/usecase/`: unit test `HandleTaskRejected` exclusion list (rejected worker never re-offered)
- [ ] 9.7 `services/notification-service/usecase/`: unit test `HandleTaskReassigned` and `HandleTaskFailed` invoke `SendNotification` with the right `recipient_id` and `type`

## 10. Verification

- [ ] 10.1 From the repo root: `make build` — all 12 services compile
- [ ] 10.2 From the repo root: `go test ./...` — all tests pass
- [ ] 10.3 `make run-local` — start all services, manually exercise one full rejection→reassignment→offer cycle and one rejection→failed cycle via grpcurl on the seeded task ids
