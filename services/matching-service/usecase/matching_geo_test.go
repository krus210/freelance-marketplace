package usecase_test

import (
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/usecase"
)

func TestEC005_WorkerMissingCityID(t *testing.T) {
	workers := []domain.WorkerInfo{
		{ID: "w1", Name: "Alice", Skills: []string{"go"}, CityID: ""},
		{ID: "w2", Name: "Bob", Skills: []string{"go"}, CityID: "city-1"},
	}
	// distances: w1→MaxFloat64 (no CityID), w2→100
	distances := []float64{0, 100}
	sorted := usecase.SortCandidatesByGeo("city-1", workers, distances)
	if len(sorted) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(sorted))
	}
	// w1 has empty CityID → treated as MaxFloat64; w2 distance=100 → w2 first
	if sorted[0].WorkerID != "w2" {
		t.Errorf("expected w2 first (has city), got %s", sorted[0].WorkerID)
	}
	if sorted[1].WorkerID != "w1" {
		t.Errorf("expected w1 last (no city), got %s", sorted[1].WorkerID)
	}
}

func TestSortCandidatesByGeo_TieBreakByWorkerID(t *testing.T) {
	workers := []domain.WorkerInfo{
		{ID: "w2", Name: "Bob", CityID: "city-1"},
		{ID: "w1", Name: "Alice", CityID: "city-1"},
	}
	distances := []float64{100, 100}
	sorted := usecase.SortCandidatesByGeo("city-0", workers, distances)
	// Equal distance → sort by worker_id
	if sorted[0].WorkerID != "w1" {
		t.Errorf("expected w1 first (tie-break by ID), got %s", sorted[0].WorkerID)
	}
}
