## 1. Proto and Codegen

- [x] 1.1 Add `RejectOffer` RPC to `proto/notification/v1/notification.proto` with request (`worker_id`, `task_id`, `reason`) and response (`success`, `notification_id`)
- [x] 1.2 Add `SendClientNotification` RPC to `proto/notification/v1/notification.proto` with request (`client_id`, `type`, `title`, `body`) and response (`success`, `notification_id`)
- [x] 1.3 Add `RecordRejection` RPC to `proto/task/v1/task.proto` with request (`task_id`) and response (`reassignment_count`, `limit_reached`)
- [x] 1.4 Add `GetNextCandidate` RPC to `proto/matching/v1/matching.proto` with request (`task_id`) and response (`worker_id`, `name`, `score`, `city`)
- [x] 1.5 Add `city` field to `MatchCandidate` message in `proto/matching/v1/matching.proto`
- [x] 1.6 Add `reassignment_count` field to `FindMatchRequest` in `proto/matching/v1/matching.proto`
- [x] 1.7 Run `make proto` to regenerate `gen/` from all proto changes
- [x] 1.8 Verify generated code compiles: `go build ./...`

## 2. Domain Models

- [x] 2.1 Add `OfferRejectedEvent` struct to `services/notification-service/domain/models.go`
- [x] 2.2 Add `TaskReassignedEvent` struct to `services/notification-service/domain/models.go`
- [x] 2.3 Add `TaskMatchFailedEvent` struct to `services/notification-service/domain/models.go`
- [x] 2.4 Add `City` field to `MatchCandidate` in `services/matching-service/domain/models.go`
- [x] 2.5 Add `RejectedWorkerIDs` field to `MatchResult` in `services/matching-service/domain/models.go`

## 3. Matching-Service: Candidate Caching and Geo Gateway

- [x] 3.1 Add `candidates map[string][]MatchCandidate` and `StoreCandidates`/`GetCandidates` methods to `services/matching-service/repository/memory.go`
- [x] 3.2 Create `services/matching-service/gateway/geo.go` implementing `GeoUseCase` interface that calls `geo-service.GetDistancesBatch`
- [x] 3.3 Add `GeoGateway` interface to `services/matching-service/usecase/matching.go` and wire it into `MatchingUseCase`
- [x] 3.4 Update `ProcessTaskCreated` in `services/matching-service/usecase/matching.go` to store the full ranked candidate list after matching
- [x] 3.5 Implement geo-based tiebreaking in the ranking logic: when candidates share the same rating, call `GeoGateway` to compute distances and use as secondary sort key
- [x] 3.6 Wire `GeoGateway` in `services/matching-service/main.go`

## 4. Matching-Service: Rejection Handling

- [x] 4.1 Create `services/matching-service/infra/rejection_subscriber.go` that subscribes to `offer.rejected` NATS subject
- [x] 4.2 Implement `ProcessRejection(taskID, workerID)` in `services/matching-service/usecase/matching.go`: mark worker as rejected, select next candidate with geo tiebreaking
- [x] 4.3 Update `repository/memory.go` to track rejected workers per task and support `GetNextCandidate(taskID)` excluding already-rejected workers
- [x] 4.4 Implement `GetNextCandidate` gRPC handler in `services/matching-service/handler/grpc.go`
- [x] 4.5 Publish `task.reassigned` NATS event via outbox after selecting next candidate (use existing `CompleteWithEvent` pattern with new subject)
- [x] 4.6 Wire rejection subscriber in `services/matching-service/main.go`

## 5. Task-Service: Rejection Count and Limit Enforcement

- [x] 5.1 Add `IncrementReassignmentCount(taskID) (count int32, limitReached bool)` to `TaskRepository` interface in `services/task-service/usecase/task.go`
- [x] 5.2 Implement `IncrementReassignmentCount` in `services/task-service/repository/memory.go`; when count reaches 3, set task status to `failed` and write outbox event with subject `task.match_failed`
- [x] 5.3 Add `RecordRejection` use case method in `services/task-service/usecase/task.go`
- [x] 5.4 Implement `RecordRejection` gRPC handler in `services/task-service/handler/grpc.go`
- [x] 5.5 Wire `RecordRejection` handler in `services/task-service/main.go`

## 6. Notification-Service: Rejection and Client Notifications

- [x] 6.1 Implement `RejectOffer` use case method in `services/notification-service/usecase/notification.go` that publishes `offer.rejected` NATS event
- [x] 6.2 Implement `RejectOffer` gRPC handler in `services/notification-service/handler/grpc.go`
- [x] 6.3 Create `services/notification-service/infra/task_reassigned_subscriber.go` subscribing to `task.reassigned`
- [x] 6.4 Create `services/notification-service/infra/task_match_failed_subscriber.go` subscribing to `task.match_failed`
- [x] 6.5 Implement `HandleTaskReassigned` and `HandleTaskMatchFailed` methods in `services/notification-service/usecase/notification.go`
- [x] 6.6 Implement `SendClientNotification` gRPC handler in `services/notification-service/handler/grpc.go`
- [x] 6.7 Wire new subscribers and handlers in `services/notification-service/main.go`

## 7. Matching-Service: Call task-service.RecordRejection

- [x] 7.1 Create `services/matching-service/gateway/task_service.go` implementing a gateway that calls `task-service.RecordRejection` gRPC RPC
- [x] 7.2 Add `TaskServiceGateway` interface to `services/matching-service/usecase/matching.go`
- [x] 7.3 Update `ProcessRejection` to call `TaskServiceGateway.RecordRejection` after selecting next candidate; if `limitReached`, skip publishing `task.reassigned`
- [x] 7.4 Wire `TaskServiceGateway` in `services/matching-service/main.go`

## 8. Verification

- [x] 8.1 Run `make build` — all 12 services compile successfully
- [x] 8.2 Run `go test ./...` — all tests pass
- [x] 8.3 Verify `make run-local` starts all services without errors (requires `nats-server` on `:4222`)
- [ ] 8.4 Manual integration test: create task → reject offer → verify reassignment → reject again → verify second reassignment → reject third time → verify task status is `failed`
