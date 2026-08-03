## 1. Protobuf and Codegen Changes

- [ ] 1.1 Add `RejectTask` RPC to `proto/task/v1/task.proto`
- [ ] 1.2 Add `RejectTask` RPC to `proto/api-gateway/v1/gateway.proto`
- [ ] 1.3 Run `make proto` from the repo root to regenerate Go files in `gen/`

## 2. API Gateway Implementation

- [ ] 2.1 Update `GatewayUseCase` and `TaskProvider` interface in `services/api-gateway/usecase/gateway.go`
- [ ] 2.2 Update `TaskGateway` in `services/api-gateway/gateway/task.go` to implement `RejectTask` client call
- [ ] 2.3 Update `GatewayGRPCHandler` in `services/api-gateway/handler/grpc.go` to handle `RejectTask` RPC
- [ ] 2.4 Update `GatewayHTTPHandler` in `services/api-gateway/handler/http.go` to add `POST /api/v1/tasks/:id/reject` HTTP route and link it in `main.go`

## 3. Task Service Implementation

- [ ] 3.1 Update `Task` domain model in `services/task-service/domain/models.go` and implement status transitions
- [ ] 3.2 Update `TaskRepository` interface in `services/task-service/usecase/task.go` and its `MemoryTaskRepository` implementation
- [ ] 3.3 Implement `RejectTask` in `TaskUseCase` inside `services/task-service/usecase/task.go`
- [ ] 3.4 Update gRPC handler `services/task-service/handler/grpc.go` to implement the `RejectTask` method
- [ ] 3.5 Implement `match.found` NATS subscription in `task-service` to assign a task when a match is found
- [ ] 3.6 Implement `match.failed` NATS subscription in `task-service` to set a task status to failed

## 4. Matching Service & Geolocation Integration

- [ ] 4.1 Update `WorkerInfo` domain model in `services/matching-service/domain/models.go` to include `CityID`
- [ ] 4.2 Populate `CityID` in `SearchBySkills` inside `services/matching-service/gateway/worker_facade.go`
- [ ] 4.3 Create `GeoGateway` in `services/matching-service/gateway/geo.go` and wire it up to `geo-service`
- [ ] 4.4 Update `MatchingUseCase` sorting logic in `services/matching-service/usecase/matching.go` to calculate distances and sort with the tie-breaker
- [ ] 4.5 Implement NATS subscriber for `task.rejected` in `matching-service` to perform automatic next-candidate selection
- [ ] 4.6 Publish `match.found` with enriched payload (with `client_id`, `reassignment_count`) or `match.failed` if candidates are exhausted

## 5. Notification Service Implementation

- [ ] 5.1 Update `MatchFoundEvent` struct in `services/notification-service/domain/event.go` or `subscriber.go` to parse `client_id` and `reassignment_count`
- [ ] 5.2 Implement reassignment alerting logic to notify clients of task reassignment in `services/notification-service/usecase/notification.go`

## 6. Verification & Safety Checks

- [ ] 6.1 Implement unit/integration tests for the reassignment and geo tie-breaker logic in `services/task-service` and `services/matching-service`
- [ ] 6.2 Execute `make build` and `go test ./...` from the repo root to verify everything compiles and all tests pass
