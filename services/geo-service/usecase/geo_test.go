package usecase

import (
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/geo-service/repository"
)

func TestGetCityByName_Found(t *testing.T) {
	repo := repository.NewMemoryRepo()
	uc := NewGeoUseCase(repo)
	city, err := uc.GetCityByName("Moscow")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if city.ID != "moscow" {
		t.Errorf("expected city ID 'moscow', got %q", city.ID)
	}
	if city.Lat != 55.7558 {
		t.Errorf("expected latitude 55.7558, got %f", city.Lat)
	}
}

func TestGetCityByName_NotFound(t *testing.T) {
	repo := repository.NewMemoryRepo()
	uc := NewGeoUseCase(repo)
	_, err := uc.GetCityByName("Nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent city, got nil")
	}
}
