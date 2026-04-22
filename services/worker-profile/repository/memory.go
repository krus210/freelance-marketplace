package repository

import (
	"fmt"
	"strings"
	"sync"

	"github.com/sskorolev/freelance-marketplace/services/worker-profile/domain"
)

type MemoryRepository struct {
	mu       sync.RWMutex
	profiles map[string]*domain.WorkerProfile
}

func NewMemoryRepository() *MemoryRepository {
	r := &MemoryRepository{
		profiles: make(map[string]*domain.WorkerProfile),
	}
	r.seed()
	return r
}

func (r *MemoryRepository) seed() {
	workers := []*domain.WorkerProfile{
		{
			ID: "w1", Name: "Алексей Петров",
			Skills: []string{"Go", "gRPC", "PostgreSQL"},
			CityID: "moscow", CityName: "Москва", RegionName: "Московская область", Timezone: "Europe/Moscow",
			Email: "petrov@example.com", Phone: "+7-901-111-0001",
		},
		{
			ID: "w2", Name: "Мария Иванова",
			Skills: []string{"Python", "Django", "Docker"},
			CityID: "spb", CityName: "Санкт-Петербург", RegionName: "Ленинградская область", Timezone: "Europe/Moscow",
			Email: "ivanova@example.com", Phone: "+7-901-111-0002",
		},
		{
			ID: "w3", Name: "Дмитрий Сидоров",
			Skills: []string{"Go", "Kubernetes", "Terraform"},
			CityID: "novosibirsk", CityName: "Новосибирск", RegionName: "Новосибирская область", Timezone: "Asia/Novosibirsk",
			Email: "sidorov@example.com", Phone: "+7-901-111-0003",
		},
		{
			ID: "w4", Name: "Елена Козлова",
			Skills: []string{"React", "TypeScript", "Node.js"},
			CityID: "kazan", CityName: "Казань", RegionName: "Республика Татарстан", Timezone: "Europe/Moscow",
			Email: "kozlova@example.com", Phone: "+7-901-111-0004",
		},
		{
			ID: "w5", Name: "Андрей Волков",
			Skills: []string{"Go", "NATS", "Redis"},
			CityID: "ekaterinburg", CityName: "Екатеринбург", RegionName: "Свердловская область", Timezone: "Asia/Yekaterinburg",
			Email: "volkov@example.com", Phone: "+7-901-111-0005",
		},
		{
			ID: "w6", Name: "Ольга Новикова",
			Skills:   []string{"Java", "Spring Boot", "Kafka"},
			CityName: "Нижний Новгород", RegionName: "Нижегородская область", Timezone: "Europe/Moscow",
			Email: "novikova@example.com", Phone: "+7-901-111-0006",
		},
		{
			ID: "w7", Name: "Сергей Морозов",
			Skills:   []string{"Python", "FastAPI", "PostgreSQL"},
			CityName: "Самара", RegionName: "Самарская область", Timezone: "Europe/Samara",
			Email: "morozov@example.com", Phone: "+7-901-111-0007",
		},
		{
			ID: "w8", Name: "Анна Лебедева",
			Skills:   []string{"Go", "gRPC", "MongoDB"},
			CityName: "Краснодар", RegionName: "Краснодарский край", Timezone: "Europe/Moscow",
			Email: "lebedeva@example.com", Phone: "+7-901-111-0008",
		},
		{
			ID: "w9", Name: "Игорь Соколов",
			Skills:   []string{"Rust", "WebAssembly", "PostgreSQL"},
			CityName: "Воронеж", RegionName: "Воронежская область", Timezone: "Europe/Moscow",
			Email: "sokolov@example.com", Phone: "+7-901-111-0009",
		},
		{
			ID: "w10", Name: "Наталья Попова",
			Skills:   []string{"Vue.js", "TypeScript", "GraphQL"},
			CityName: "Ростов-на-Дону", RegionName: "Ростовская область", Timezone: "Europe/Moscow",
			Email: "popova@example.com", Phone: "+7-901-111-0010",
		},
		{
			ID: "w11", Name: "Виктор Кузнецов",
			Skills:   []string{"C++", "Qt", "Linux"},
			CityName: "Пермь", RegionName: "Пермский край", Timezone: "Asia/Yekaterinburg",
			Email: "kuznetsov@example.com", Phone: "+7-901-111-0011",
		},
		{
			ID: "w12", Name: "Татьяна Федорова",
			Skills:   []string{"Python", "Data Science", "TensorFlow"},
			CityName: "Томск", RegionName: "Томская область", Timezone: "Asia/Tomsk",
			Email: "fedorova@example.com", Phone: "+7-901-111-0012",
		},
		{
			ID: "w13", Name: "Максим Орлов",
			Skills:   []string{"Go", "Docker", "Prometheus"},
			CityName: "Омск", RegionName: "Омская область", Timezone: "Asia/Omsk",
			Email: "orlov@example.com", Phone: "+7-901-111-0013",
		},
		{
			ID: "w14", Name: "Ксения Белова",
			Skills:   []string{"Flutter", "Dart", "Firebase"},
			CityName: "Челябинск", RegionName: "Челябинская область", Timezone: "Asia/Yekaterinburg",
			Email: "belova@example.com", Phone: "+7-901-111-0014",
		},
		{
			ID: "w15", Name: "Павел Егоров",
			Skills:   []string{"Scala", "Akka", "Cassandra"},
			CityName: "Владивосток", RegionName: "Приморский край", Timezone: "Asia/Vladivostok",
			Email: "egorov@example.com", Phone: "+7-901-111-0015",
		},
	}

	for _, w := range workers {
		r.profiles[w.ID] = w
	}
}

func (r *MemoryRepository) GetByID(id string) (*domain.WorkerProfile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	p, ok := r.profiles[id]
	if !ok {
		return nil, fmt.Errorf("worker %s not found", id)
	}
	copy := *p
	copy.Skills = append([]string(nil), p.Skills...)
	return &copy, nil
}

func (r *MemoryRepository) Update(profile *domain.WorkerProfile) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	copy := *profile
	copy.Skills = append([]string(nil), profile.Skills...)
	r.profiles[profile.ID] = &copy
	return nil
}

func (r *MemoryRepository) SearchByCity(city, region string) ([]domain.WorkerProfile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var results []domain.WorkerProfile
	for _, p := range r.profiles {
		if city != "" && !strings.EqualFold(p.CityName, city) {
			continue
		}
		if region != "" && !strings.EqualFold(p.RegionName, region) {
			continue
		}
		results = append(results, *p)
	}
	return results, nil
}
