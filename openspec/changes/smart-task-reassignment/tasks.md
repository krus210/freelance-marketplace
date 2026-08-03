## 1. Proto / codegen

- [ ] 1.1 Добавить `city_id` в `WorkerInfo` в `proto/worker_facade/v1/worker_facade.proto`
- [ ] 1.2 Добавить RPC `RejectOffer(RejectOfferRequest) returns (RejectOfferResponse)` в `proto/worker_facade/v1/worker_facade.proto`
- [ ] 1.3 Добавить RPC `GetTask(GetTaskRequest) returns (GetTaskResponse)` в `proto/task/v1/task.proto`
- [ ] 1.4 Добавить RPC `IncrementReassignmentCount(IncrementReassignmentCountRequest) returns (IncrementReassignmentCountResponse)` в `proto/task/v1/task.proto`
- [ ] 1.5 Добавить RPC `MarkFailed(MarkFailedRequest) returns (MarkFailedResponse)` в `proto/task/v1/task.proto`
- [ ] 1.6 Запустить `make proto` и убедиться, что `gen/` обновился без ошибок

## 2. task-service

- [ ] 2.1 Добавить метод `MarkFailed() error` в `Task` (`services/task-service/domain/models.go`): переход `open → failed`, возвращает `ErrInvalidStatus` при других исходных статусах
- [ ] 2.2 Добавить методы `UpdateStatus(id, status)` и `IncrementReassignmentCount(id) (int32, error)` в интерфейс `TaskRepository` (`services/task-service/usecase/task.go`)
- [ ] 2.3 Реализовать `UpdateStatus` и `IncrementReassignmentCount` в `services/task-service/repository/memory.go`
- [ ] 2.4 Добавить методы `GetTask`, `IncrementReassignmentCount`, `MarkFailed` в `TaskUseCase` (`services/task-service/usecase/task.go`); `MarkFailed` создаёт outbox-событие `task.failed` с payload `{task_id, client_id}`
- [ ] 2.5 Добавить обработчики трёх новых RPC в `services/task-service/handler/grpc.go`

## 3. worker-facade

- [ ] 3.1 Добавить `OfferRejectedEvent {TaskID, WorkerID}` в `services/worker-facade/domain/models.go`
- [ ] 3.2 Объявить интерфейс `EventPublisher` в `services/worker-facade/usecase/facade.go`; добавить метод `RejectOffer(workerID, taskID string) error`
- [ ] 3.3 Реализовать `EventPublisher` в `services/worker-facade/infra/nats.go` (синхронная публикация на субъект `task.offer.rejected`)
- [ ] 3.4 Добавить RPC-обработчик `RejectOffer` в `services/worker-facade/handler/grpc.go`
- [ ] 3.5 Подключить NATS-клиент и `EventPublisher` в `services/worker-facade/main.go`

## 4. matching-service

- [ ] 4.1 Добавить `CityID string` в `MatchCandidate` и `WorkerInfo` (`services/matching-service/domain/models.go`)
- [ ] 4.2 Добавить `MarkRejectionProcessed(key string) bool` в интерфейс `MatchRepository` (`services/matching-service/usecase/matching.go`)
- [ ] 4.3 Реализовать `MarkRejectionProcessed` в `services/matching-service/repository/` (in-memory map)
- [ ] 4.4 Добавить интерфейс `DistanceProvider` в `services/matching-service/usecase/` с методом `GetDistancesBatch(pairs) ([]float64, error)`
- [ ] 4.5 Добавить интерфейс `TaskClient` в `services/matching-service/usecase/` с методами `GetTask(taskID)`, `IncrementReassignmentCount(taskID)`, `MarkFailed(taskID)`
- [ ] 4.6 Реализовать `DistanceProvider` в `services/matching-service/gateway/geo.go` (вызов `geo-service.GetDistancesBatch`)
- [ ] 4.7 Реализовать `TaskClient` в `services/matching-service/gateway/task.go` (вызов task-service gRPC)
- [ ] 4.8 Создать `services/matching-service/usecase/reassignment.go` с методом `ProcessOfferRejected`: dedup → GetTask → check limit → pick next candidate с tie-breaking → IncrementReassignmentCount → CreatePendingIfAbsent → CompleteWithEvent (match.found) → publish task.reassigned; при исчерпании → MarkFailed
- [ ] 4.9 Обновить `gateway/worker_facade.go`: маппинг `CityID` из proto-ответа `SearchBySkills`
- [ ] 4.10 Добавить NATS-подписку `task.offer.rejected` в `services/matching-service/infra/` (или `handler/`), вызывающую `ProcessOfferRejected`
- [ ] 4.11 Подключить новые gateway и usecase в `services/matching-service/main.go`

## 5. notification-service

- [ ] 5.1 Добавить NATS-подписку `task.reassigned` в `services/notification-service/infra/` (или `handler/`): dedup по ключу `task_reassigned:<task_id>:<new_worker_name>`, вызов `SendNotification(type="task_reassigned", recipient_id=client_id, ...)`
- [ ] 5.2 Добавить NATS-подписку `task.failed` в `services/notification-service/infra/` (или `handler/`): dedup по ключу `task_failed:<task_id>`, вызов `SendNotification(type="task_failed", recipient_id=client_id, ...)`
- [ ] 5.3 Подключить новые подписчики в `services/notification-service/main.go`

## 6. Верификация

- [ ] 6.1 Запустить `make build` и убедиться в отсутствии ошибок компиляции
- [ ] 6.2 Запустить `go test ./...` и убедиться, что все тесты проходят
