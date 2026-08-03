# Capability: offer-rejection

## ADDED Requirements

### Requirement: Приём отказа фрилансера

worker-facade MUST предоставлять RPC `RejectOffer(worker_id, task_id)`, который
фиксирует отказ фрилансера от предложенного задания и инициирует событие
переназначения.

#### Scenario: успешный отказ

- **Given** фрилансер с непустым `worker_id` получил предложение по задаче с
  непустым `task_id`
- **When** фрилансер вызывает `RejectOffer(worker_id, task_id)`
- **Then** RPC возвращает `success: true`
- **And** в NATS публикуется сообщение на субъект `task.offer.rejected` с
  полями `task_id` и `worker_id` в JSON-payload

#### Scenario: пустой worker_id

- **Given** запрос с пустым `worker_id`
- **When** клиент вызывает `RejectOffer("", task_id)`
- **Then** RPC возвращает gRPC-ошибку `InvalidArgument`
- **And** событие в NATS НЕ публикуется

#### Scenario: пустой task_id

- **Given** запрос с пустым `task_id`
- **When** клиент вызывает `RejectOffer(worker_id, "")`
- **Then** RPC возвращает gRPC-ошибку `InvalidArgument`
- **And** событие в NATS НЕ публикуется

### Requirement: Идемпотентная обработка повторной доставки

Повторная доставка события `task.offer.rejected` с одинаковыми `task_id` и
`worker_id` MUST NOT вызывать повторного переназначения.

#### Scenario: дублирующее событие отклоняется

- **Given** событие `task.offer.rejected` для пары `(task_id, worker_id)` уже
  было обработано matching-service
- **When** NATS доставляет идентичное событие повторно
- **Then** matching-service обнаруживает дубликат через dedup-проверку
- **And** переназначение НЕ инициируется
