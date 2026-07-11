package repository

import (
	"testing"
)

func TestGetCityByName_Found(t *testing.T) {
	repo := NewMemoryRepo()
	city, err := repo.GetCityByName("Moscow")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if city.ID != "moscow" {
		t.Errorf("expected city ID 'moscow', got %q", city.ID)
	}
}

func TestGetCityByName_CaseInsensitive(t *testing.T) {
	repo := NewMemoryRepo()
	city, err := repo.GetCityByName("MOSCOW")
	if err != nil {
		t.Fatalf("expected no error for case-insensitive match, got %v", err)
	}
	if city.ID != "moscow" {
		t.Errorf("expected city ID 'moscow', got %q", city.ID)
	}
}

func TestGetCityByName_NotFound(t *testing.T) {
	repo := NewMemoryRepo()
	_, err := repo.GetCityByName("Nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent city, got nil")
	}
}
