## Context

См. `proposal.md — Why` для мотивации. Ключевые факты текущего состояния:

- `Task.ReassignmentCount int32` и `TaskStatusFailed = "failed"` уже объявлены
  в `task-service/domain/models.go`, но не используются.
- `MatchResult.Candidates []MatchCandidate` хранит всех кандидатов с их
  рейтингом — переназначение работает по уже вычисленному списку.
- `geo-service` предоставляет `GetDistancesBatch` gRPC — батчевое вычисление
  расстояний по Haversine между городами.
- `notification-service` имеет готовый `DedupStore` и `SendNotification` RPC.

## Goals / Non-Goals

**Goals:**
- Связать существующие компоненты (`ReassignmentCount`, `MatchResult`,
  `geo-service`) в единый workflow переназначения.
- Добавить минимально необходимые proto/RPC без дублирования логики.

**Non-Goals:**
- Повторный запуск полного алгоритма matching при переназначении (дорого,
  нарушает идемпотентность — используем сохранённый `MatchResult`).
- Персистентная очередь для `task.offer.rejected` (worker-facade без outbox;
  at-least-once delivery через NATS достаточно при dedup на стороне
  matching-service).
- Реальная доставка уведомлений (email/push) — вне скоупа, как и сейчас.

## Decisions

### D1 — matching-service владеет логикой переназначения

**Выбрано:** matching-service подписывается на `task.offer.rejected` и
оркестрирует весь процесс.

**Почему не task-service:** task-service — владелец агрегата `Task`, но не
алгоритма подбора. Логика ранжирования и доступ к кандидатам живёт в
matching-service.

**Почему не новый сервис:** добавление нового сервиса требует proto/,
gen/, Makefile, deploy/k8s — избыточно для нескольких методов.

### D2 — CityID добавляется в WorkerInfo и MatchCandidate

**Выбрано:** `WorkerInfo.CityID` возвращается из `worker-facade` при
`SearchBySkills`; сохраняется в `MatchCandidate.CityID`.

**Почему не отдельный gateway:** один дополнительный вызов worker-profile
на candidate в момент matching вместо нового gateway убирает цепочку
N+1 вызовов в момент переназначения — данные уже в `MatchResult`.

**Слои (matching-service):**
- `domain`: добавить `CityID string` в `MatchCandidate`
- `usecase`: интерфейс `WorkerSearcher` возвращает `WorkerInfo` с `CityID`
- `gateway/worker_facade.go`: маппинг нового поля из proto-ответа

### D3 — Новый MatchResult на каждую попытку переназначения

**Выбрано:** ключ идемпотентности `<task_id>:<reassignment_count>`, где
`reassignment_count` получен из task-service перед попыткой.

**Альтернатива:** мутировать существующий `MatchResult` — усложняет
идемпотентность при повторной доставке `task.offer.rejected`.

**Слои (matching-service):**
- `usecase/reassignment.go` (новый файл): `ProcessOfferRejected`
- `repository`: `MatchRepository` уже имеет `CreatePendingIfAbsent` и
  `CompleteWithEvent` — дополнительных методов не требуется

### D4 — Три новых RPC в task-service

| RPC | Метод | Слой |
|---|---|---|
| `GetTask(task_id)` | возвращает `Task` полностью | handler → usecase → repo |
| `IncrementReassignmentCount(task_id)` | `count++`, возвращает новый count | handler → usecase → repo |
| `MarkFailed(task_id)` | `open → failed`, пишет outbox-event `task.failed` | handler → usecase → repo (transactional) |

**Слои (task-service):**
- `domain`: добавить метод `MarkFailed() error` (переход `open → failed`)
- `usecase/task.go`: три новых метода в `TaskUseCase`
- `repository`: `UpdateStatus(id, status)` + `IncrementReassignmentCount(id)`
- `infra/outbox.go`: `task.failed` публикуется тем же `OutboxPublisher`

### D5 — worker-facade публикует в NATS напрямую (без outbox)

**Выбрано:** синхронная публикация в NATS в рамках обработки RPC.

**Риск:** NATS недоступен → RPC вернёт ошибку, клиент повторит.
**Приемлемо:** worker-facade не имеет персистентного хранилища; at-least-once
delivery через NATS + dedup в matching-service покрывают дублирование.

**Слои (worker-facade):**
- `domain`: `OfferRejectedEvent {TaskID, WorkerID}`
- `usecase/facade.go`: новый метод `RejectOffer`; интерфейс `EventPublisher`
- `infra/nats.go` (новый файл): реализация `EventPublisher`
- `handler/grpc.go`: новый RPC `RejectOffer`

### D6 — Dedup переназначения в matching-service

**Выбрано:** перед обработкой `task.offer.rejected` matching-service
проверяет, не обрабатывался ли уже этот `(task_id, worker_id)`. Dedup-ключ:
`rejection:<task_id>:<worker_id>`.

**Слои (matching-service):**
- `repository`: добавить `MarkRejectionProcessed(key) bool` (аналог
  `DedupStore` в notification-service, уже in-memory)

## Risks / Trade-offs

| Риск | Митигация |
|---|---|
| `task.offer.rejected` доставлен дважды → двойное переназначение | Dedup в matching-service по `(task_id, worker_id)` (D6) |
| Кандидаты в `MatchResult` устарели к моменту переназначения | Принято: повторный matching не входит в скоуп (Non-Goals) |
| `IncrementReassignmentCount` и публикация `match.found` — две операции без транзакции | Если matching-service упадёт между ними, счётчик увеличится без нового предложения — следующий `task.offer.rejected` подберёт уже актуальный count. Приемлемо при лимите 3. |
| worker-facade не имеет outbox → `task.offer.rejected` может потеряться | Потеря одного отказа означает «задание зависнет»; допустимо для MVP, но стоит отметить |

## Migration Plan

1. Обновить proto → `make proto` → закоммитить `proto/` и `gen/` вместе.
2. Задеплоить task-service с новыми RPC (обратно совместимо — новые методы,
   старые не затронуты).
3. Задеплоить matching-service с новой подпиской и gateway.
4. Задеплоить worker-facade с `RejectOffer` RPC.
5. Задеплоить notification-service с новыми подписками.

Откат: каждый сервис деплоится независимо; старые NATS-субъекты не
затрагиваются — роллбэк любого сервиса не сломает остальные.
