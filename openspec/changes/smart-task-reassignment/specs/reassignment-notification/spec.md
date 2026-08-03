# Capability: reassignment-notification

## ADDED Requirements

### Requirement: Уведомление клиента о переназначении

notification-service MUST подписываться на `task.reassigned` и отправлять
клиенту уведомление о смене исполнителя.

#### Scenario: первичная обработка task.reassigned

- **Given** notification-service получает `task.reassigned` с полями
  `task_id`, `client_id`, `new_worker_name`
- **When** событие обрабатывается впервые
- **Then** вызывается `SendNotification` с `type="task_reassigned"`,
  `recipient_id=client_id`, `title` содержит `task_id` и `new_worker_name`
- **And** dedup-ключ `task_reassigned:<task_id>:<new_worker_name>` помечается
  как обработанный

#### Scenario: дублирующее событие task.reassigned

- **Given** событие `task.reassigned` для той же пары `(task_id, new_worker_name)`
  доставлено повторно
- **When** notification-service обрабатывает дубликат
- **Then** `SendNotification` НЕ вызывается повторно
- **And** дубликат молча отбрасывается

### Requirement: Уведомление клиента о провале задачи

notification-service MUST подписываться на `task.failed` и отправлять клиенту
уведомление о невозможности найти исполнителя.

#### Scenario: первичная обработка task.failed

- **Given** notification-service получает `task.failed` с полями `task_id`
  и `client_id`
- **When** событие обрабатывается впервые
- **Then** вызывается `SendNotification` с `type="task_failed"`,
  `recipient_id=client_id`, `title` содержит `task_id`
- **And** dedup-ключ `task_failed:<task_id>` помечается как обработанный

#### Scenario: дублирующее событие task.failed

- **Given** событие `task.failed` для одного `task_id` доставлено повторно
- **When** notification-service обрабатывает дубликат
- **Then** `SendNotification` НЕ вызывается повторно

### Requirement: Устойчивость к сбою отправки уведомления

Сбой при отправке уведомления MUST логироваться, но NOT останавливать
обработку последующих событий.

#### Scenario: SendNotification возвращает success=false

- **Given** `SendNotification` возвращает `success: false` для любого типа
  уведомления
- **When** notification-service завершает обработку события
- **Then** ошибка записывается в лог
- **And** паники или повторной обработки НЕ происходит
