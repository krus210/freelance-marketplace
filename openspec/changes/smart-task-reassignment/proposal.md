## Why

Когда фрилансер отклоняет предложенный task, система не предпринимает никаких
действий: задача зависает без назначенного исполнителя, клиент не получает
уведомления, а потенциальные кандидаты из initial-matching остаются
невостребованными. Требуется автоматическое переназначение с лимитом попыток и
обратной связью с клиентом.

## What Changes

- **worker-facade** — новый RPC `RejectOffer(worker_id, task_id)`: фиксирует
  отказ и публикует событие `task.offer.rejected` в NATS. **Требует изменения
  proto.**
- **task-service** — три новых RPC: `GetTask`, `IncrementReassignmentCount`,
  `MarkFailed`; новый переход статуса `open → failed` в domain; публикация
  события `task.failed` через outbox. **Требует изменения proto.**
- **matching-service** — новая NATS-подписка `task.offer.rejected`; логика
  переназначения: выбор следующего кандидата из сохранённого `MatchResult`,
  tie-breaking по расстоянию через geo-service (`GetDistancesBatch`); новый
  `MatchResult` на каждую попытку; публикация `task.reassigned` при успехе.
  **Новые gateway-интерфейсы, изменений proto не требует.**
- **notification-service** — новые NATS-подписки `task.reassigned` и
  `task.failed`; отправка уведомления клиенту через существующий
  `SendNotification`. **Изменений proto не требует.**
- **`WorkerInfo` / `MatchCandidate`** — добавляется поле `CityID string` для
  поддержки tie-breaking по расстоянию.

## Capabilities

### New Capabilities

- `offer-rejection`: приём отказа фрилансера и публикация события
  `task.offer.rejected`
- `smart-reassignment`: выбор следующего кандидата при отказе с tie-breaking
  по расстоянию, учёт лимита переназначений, перевод задачи в статус `failed`
  при исчерпании попыток
- `reassignment-notification`: уведомление клиента о каждом переназначении и о
  финальном провале задачи

### Modified Capabilities

_(нет существующих spec-файлов)_

## Impact

- **Затронутые сервисы**: task-service, matching-service, worker-facade,
  notification-service, geo-service (read-only, новый gateway в
  matching-service)
- **Proto/gRPC**: изменения в `proto/task/v1/` и `proto/worker_facade/v1/`
- **NATS-субъекты**: новые `task.offer.rejected`, `task.reassigned`,
  `task.failed`
- **Зависимостей не добавляется**: geo-service уже задеплоен и имеет
  `GetDistancesBatch` RPC
