package repository

import (
	"strings"
	"sync"

	"github.com/sskorolev/freelance-marketplace/services/portfolio-service/domain"
)

type MemoryRepository struct {
	mu    sync.RWMutex
	items []domain.PortfolioItem
}

func NewMemoryRepository() *MemoryRepository {
	r := &MemoryRepository{}
	r.seed()
	return r
}

func (r *MemoryRepository) seed() {
	r.items = []domain.PortfolioItem{

		{ID: "p1", WorkerID: "w1", Title: "Платежный шлюз", Description: "Микросервис обработки платежей на Go с gRPC API", SkillsUsed: []string{"Go", "gRPC", "PostgreSQL"}, CompletedAt: "2025-08-15"},
		{ID: "p2", WorkerID: "w1", Title: "Система инвентаризации", Description: "REST API для управления складскими запасами", SkillsUsed: []string{"Go", "PostgreSQL"}, CompletedAt: "2025-06-20"},
		{ID: "p3", WorkerID: "w1", Title: "Сервис аутентификации", Description: "JWT-based auth сервис с поддержкой OAuth2", SkillsUsed: []string{"Go", "gRPC"}, CompletedAt: "2025-03-10"},

		{ID: "p4", WorkerID: "w2", Title: "CRM-система", Description: "Веб-приложение для управления клиентами на Django", SkillsUsed: []string{"Python", "Django"}, CompletedAt: "2025-09-01"},
		{ID: "p5", WorkerID: "w2", Title: "CI/CD пайплайн", Description: "Автоматизация деплоя с Docker и GitHub Actions", SkillsUsed: []string{"Docker", "Python"}, CompletedAt: "2025-07-12"},

		{ID: "p6", WorkerID: "w3", Title: "Инфраструктура Kubernetes", Description: "Настройка production-кластера K8s в облаке", SkillsUsed: []string{"Kubernetes", "Terraform"}, CompletedAt: "2025-10-05"},
		{ID: "p7", WorkerID: "w3", Title: "Сервис мониторинга", Description: "Сбор и визуализация метрик из микросервисов", SkillsUsed: []string{"Go", "Kubernetes"}, CompletedAt: "2025-05-18"},
		{ID: "p8", WorkerID: "w3", Title: "IaC миграция", Description: "Перенос инфраструктуры в Terraform модули", SkillsUsed: []string{"Terraform"}, CompletedAt: "2025-02-28"},

		{ID: "p9", WorkerID: "w4", Title: "Дашборд аналитики", Description: "Интерактивный дашборд с графиками на React", SkillsUsed: []string{"React", "TypeScript"}, CompletedAt: "2025-11-01"},
		{ID: "p10", WorkerID: "w4", Title: "API маркетплейса", Description: "Backend API на Node.js для e-commerce платформы", SkillsUsed: []string{"Node.js", "TypeScript"}, CompletedAt: "2025-08-22"},

		{ID: "p11", WorkerID: "w5", Title: "Очередь сообщений", Description: "Высоконагруженная система обмена сообщениями через NATS", SkillsUsed: []string{"Go", "NATS"}, CompletedAt: "2025-07-30"},
		{ID: "p12", WorkerID: "w5", Title: "Кеширующий слой", Description: "Распределённый кеш с Redis Cluster", SkillsUsed: []string{"Go", "Redis"}, CompletedAt: "2025-04-14"},
		{ID: "p13", WorkerID: "w5", Title: "Rate limiter", Description: "Сервис ограничения запросов с Redis и sliding window", SkillsUsed: []string{"Go", "Redis", "NATS"}, CompletedAt: "2025-01-25"},

		{ID: "p14", WorkerID: "w6", Title: "Система уведомлений", Description: "Event-driven сервис уведомлений на Kafka", SkillsUsed: []string{"Java", "Kafka"}, CompletedAt: "2025-09-15"},
		{ID: "p15", WorkerID: "w6", Title: "REST API каталога", Description: "CRUD API для каталога товаров на Spring Boot", SkillsUsed: []string{"Java", "Spring Boot"}, CompletedAt: "2025-06-08"},

		{ID: "p16", WorkerID: "w7", Title: "ML-сервис рекомендаций", Description: "API для рекомендательной системы на FastAPI", SkillsUsed: []string{"Python", "FastAPI"}, CompletedAt: "2025-10-20"},
		{ID: "p17", WorkerID: "w7", Title: "ETL пайплайн", Description: "Загрузка и трансформация данных из внешних источников", SkillsUsed: []string{"Python", "PostgreSQL"}, CompletedAt: "2025-05-03"},
		{ID: "p18", WorkerID: "w7", Title: "API документооборота", Description: "Сервис управления документами с версионированием", SkillsUsed: []string{"Python", "FastAPI", "PostgreSQL"}, CompletedAt: "2025-02-11"},

		{ID: "p19", WorkerID: "w8", Title: "Сервис логирования", Description: "Централизованный сбор логов с хранением в MongoDB", SkillsUsed: []string{"Go", "MongoDB"}, CompletedAt: "2025-08-05"},
		{ID: "p20", WorkerID: "w8", Title: "Микросервис поиска", Description: "gRPC сервис полнотекстового поиска", SkillsUsed: []string{"Go", "gRPC", "MongoDB"}, CompletedAt: "2025-04-28"},

		{ID: "p21", WorkerID: "w9", Title: "WASM-модуль валидации", Description: "Высокопроизводительный валидатор данных на WebAssembly", SkillsUsed: []string{"Rust", "WebAssembly"}, CompletedAt: "2025-11-10"},
		{ID: "p22", WorkerID: "w9", Title: "Парсер протоколов", Description: "Библиотека разбора бинарных протоколов на Rust", SkillsUsed: []string{"Rust"}, CompletedAt: "2025-07-19"},

		{ID: "p23", WorkerID: "w10", Title: "Админ-панель", Description: "SPA на Vue.js для управления контентом", SkillsUsed: []string{"Vue.js", "TypeScript"}, CompletedAt: "2025-09-28"},
		{ID: "p24", WorkerID: "w10", Title: "GraphQL Gateway", Description: "Единый GraphQL API для нескольких микросервисов", SkillsUsed: []string{"TypeScript", "GraphQL"}, CompletedAt: "2025-06-15"},
		{ID: "p25", WorkerID: "w10", Title: "UI-библиотека компонентов", Description: "Переиспользуемые Vue.js компоненты с Storybook", SkillsUsed: []string{"Vue.js", "TypeScript"}, CompletedAt: "2025-03-22"},
	}
}

func (r *MemoryRepository) GetByWorkerID(workerID string) ([]domain.PortfolioItem, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var result []domain.PortfolioItem
	for _, item := range r.items {
		if item.WorkerID == workerID {
			result = append(result, item)
		}
	}
	return result, nil
}

func (r *MemoryRepository) SearchBySkills(skills []string, limit int) ([]domain.PortfolioItem, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	requested := make(map[string]struct{}, len(skills))
	for _, sk := range skills {
		requested[strings.ToLower(sk)] = struct{}{}
	}

	var result []domain.PortfolioItem
	for _, item := range r.items {
		if len(result) >= limit {
			break
		}
		for _, used := range item.SkillsUsed {
			if _, ok := requested[strings.ToLower(used)]; ok {
				result = append(result, item)
				break
			}
		}
	}
	return result, nil
}

func (r *MemoryRepository) GetCompletedTasks(workerID string) ([]domain.PortfolioItem, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var result []domain.PortfolioItem
	for _, item := range r.items {
		if item.WorkerID == workerID {
			result = append(result, item)
		}
	}
	return result, nil
}
