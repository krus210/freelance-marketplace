# Capability: smart-reassignment

## ADDED Requirements

### Requirement: Выбор следующего кандидата при отказе

При получении события `task.offer.rejected` matching-service MUST выбирать
следующего кандидата из сохранённого `MatchResult`, применяя правило
ранжирования с tie-breaking по расстоянию.

#### Scenario: выбор по рейтингу без tie-breaking

- **Given** задача с `task_id` имеет `MatchResult` с кандидатами:
  `[{worker_A, score=4.8}, {worker_B, score=4.5}]`
- **And** `worker_A` отклонил предложение
- **When** matching-service обрабатывает `task.offer.rejected` для `worker_A`
- **Then** следующим кандидатом выбирается `worker_B`
- **And** публикуется `match.found` с `worker_id = worker_B`

#### Scenario: tie-breaking по расстоянию при равном рейтинге

- **Given** задача расположена в городе `MSK`
- **And** оставшиеся кандидаты: `[{worker_B, score=4.5, city=SPB}, {worker_C, score=4.5, city=KZN}]`
- **When** matching-service вызывает `geo-service.GetDistancesBatch` для городов кандидатов
- **Then** выбирается `worker_B`, чей город ближе к `MSK`

#### Scenario: исчерпание кандидатов без достижения лимита

- **Given** `MatchResult` содержал единственного кандидата, который отклонил предложение
- **And** `ReassignmentCount < 3`
- **When** matching-service обрабатывает отказ
- **Then** кандидатов для переназначения не остаётся
- **And** вызывается `task-service.MarkFailed(task_id)`

### Requirement: Лимит в три попытки переназначения

Система MUST допускать не более 3 переназначений; при превышении задача
MUST переводиться в статус `failed`.

#### Scenario: успешное переназначение при count < 3

- **Given** задача с `ReassignmentCount = 0` и есть следующий кандидат
- **When** matching-service выбирает следующего кандидата
- **Then** вызывается `task-service.IncrementReassignmentCount(task_id)`
- **And** публикуются `match.found` и `task.reassigned`

#### Scenario: блокировка при достигнутом лимите

- **Given** задача с `ReassignmentCount = 3`
- **When** matching-service получает `task.offer.rejected`
- **Then** новый кандидат НЕ выбирается
- **And** вызывается `task-service.MarkFailed(task_id)`

### Requirement: Перевод задачи в статус failed

task-service MUST реализовывать атомарный переход `open → failed` с публикацией
события через outbox.

#### Scenario: MarkFailed для задачи в статусе open

- **Given** задача в статусе `open`
- **When** вызывается `task-service.MarkFailed(task_id)`
- **Then** задача переходит в статус `failed`
- **And** через outbox публикуется `task.failed` с payload `{task_id, client_id}`

#### Scenario: MarkFailed для задачи не в статусе open

- **Given** задача в статусе `failed` или `assigned`
- **When** вызывается `MarkFailed(task_id)`
- **Then** возвращается ошибка `ErrInvalidStatus`
- **And** повторной публикации события НЕ происходит

### Requirement: Иммутабельность истории matching

Каждая попытка переназначения MUST создавать новый `MatchResult` и NOT
изменять предыдущий.

#### Scenario: новый MatchResult при переназначении

- **Given** существует `MatchResult M1` для задачи
- **When** matching-service успешно переназначает задачу (первая попытка)
- **Then** создаётся новый `MatchResult M2` с уникальным `match_id`
- **And** `MatchResult M1` остаётся неизменным
