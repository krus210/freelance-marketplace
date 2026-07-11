# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Repository structure

`geo-service` живёт внутри монорепозитория `github.com/sskorolev/freelance-marketplace`. Корень монорепозитория — `/Users/sskorolev/freelance-marketplace`. Go-модуль единый для всех сервисов.

## Commands

Все команды выполняются из **корня монорепозитория**:

```bash
# Сборка всех сервисов
make build

# Сборка только geo-service
go build -o bin/geo-service ./services/geo-service

# Тесты
go test ./...

# Тесты только geo-service
go test ./services/geo-service/...

# Генерация proto
make proto

# Запуск локально (все сервисы, требует nats-server на 4222)
make run-local

# Остановка
make stop
```

## Architecture

Сервис реализует Clean Architecture / DDD с тремя слоями:

```
domain/     — модели (City, Region, CityPair) и чистая бизнес-логика (Haversine)
usecase/    — оркестрация; определяет интерфейс GeoRepository, не зависит от инфраструктуры
repository/ — реализация хранилища (сейчас только in-memory с захардкоженными городами РФ)
handler/    — gRPC-хендлер; определяет интерфейс GeoUseCase, транслирует proto ↔ domain
main.go     — wire: MemoryRepo → GeoUseCase → GeoHandler → grpc.Server
```

**Зависимости направлены внутрь:** `handler` → `usecase` → `domain`. Каждый слой знает только о своём интерфейсе соседнего слоя.

## gRPC

Protobuf-контракт генерируется командой `make proto` (buf) в пакет `gen/geo/v1`. Сервис регистрирует `GeoServiceServer` и включает gRPC reflection. Порт по умолчанию — `50060`, переопределяется через `PORT`.

## Key conventions

- Повторяющиеся строковые литералы (имена метрик, ключи, сообщения об ошибках) выносить в константы.
- Интерфейсы объявляются на стороне **потребителя** (usecase объявляет `GeoRepository`, handler объявляет `GeoUseCase`).
- Новое хранилище должно реализовать интерфейс `GeoRepository` из пакета `usecase`.
