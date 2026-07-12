# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Repository context

`portfolio-service` — один из 12 микросервисов монорепозитория `github.com/sskorolev/freelance-marketplace`. Корень монорепозитория находится на уровень выше: `/Users/sskorolev/freelance-marketplace`.

## Commands

Все команды запускаются из корня монорепозитория (`../..` относительно этого сервиса):

```bash
# Генерация protobuf (buf generate в директории proto/)
make proto

# Сборка всех сервисов → bin/
make build

# Запуск всех тестов
go test ./...

# Запуск тестов только этого сервиса
go test ./services/portfolio-service/...

# Сборка только этого сервиса
go build -o bin/portfolio-service ./services/portfolio-service

# Запуск сервиса (порт по умолчанию 50056, переопределяется через PORT)
PORT=50056 ./bin/portfolio-service

# Запуск всех сервисов локально (требует запущенного nats-server на :4222)
make run-local
```

## Architecture

Сервис реализует **Clean Architecture** с тремя слоями:

```
handler/grpc.go       ← gRPC-хендлер, транслирует proto ↔ domain
usecase/portfolio.go  ← бизнес-логика, зависит от интерфейса репозитория
repository/memory.go  ← in-memory реализация репозитория (с seed-данными)
domain/models.go      ← чистые доменные модели (без зависимостей)
```

**Ключевые принципы:**
- Зависимости направлены внутрь: `handler → usecase → repository`, через интерфейсы
- `handler` и `usecase` объявляют интерфейсы, которым должны удовлетворять зависимости (dependency inversion)
- `domain` не импортирует ничего из проекта
- gRPC-контракт генерируется из proto и хранится в `gen/portfolio/v1/`

**gRPC-методы:**
- `GetPortfolio(workerID)` — портфолио конкретного исполнителя
- `SearchBySkills(skills, limit)` — поиск по навыкам (case-insensitive, лимит по умолчанию 50)
- `GetCompletedTasks(workerID)` — завершённые задачи с общим счётчиком

**Репозиторий:** сейчас только in-memory с seed-данными (25 записей, 10 воркеров). При замене на реальную БД нужно реализовать интерфейс `PortfolioRepository` из `usecase/portfolio.go`.
<!-- archspec:claude-block:start -->

## archspec

This service uses the `archspec` plugin. Architecture is captured in
`docs/SERVICE_MAP.yaml`. Diagrams and `docs/ARCHITECTURE.md` are generated.

When editing code or planning a change:

1. Read `docs/SERVICE_MAP.yaml` first.
2. Run `/archspec:investigate` before non-trivial work.
3. After editing `docs/SERVICE_MAP.yaml`, run `/archspec:sync`.
4. Before merging, run `/archspec:validate` and address every BLOCK.
5. Never hand-edit `docs/diagrams/*.mmd` or the managed region of `docs/ARCHITECTURE.md`.

<!-- archspec:claude-block:end -->
