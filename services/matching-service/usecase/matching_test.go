package usecase

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/repository"
)

type stubAnalyzer struct{}

func (stubAnalyzer) AnalyzeText(context.Context, string) (domain.AnalysisResult, error) {
	return domain.AnalysisResult{Requirements: []string{"Go"}}, nil
}

type stubSearcher struct {
	workers []domain.WorkerInfo
}

func (s stubSearcher) SearchBySkills(context.Context, []string, int) ([]domain.WorkerInfo, error) {
	return append([]domain.WorkerInfo(nil), s.workers...), nil
}

type stubRatings struct {
	values map[string]float64
}

func (s stubRatings) GetAverageRating(_ context.Context, workerID string) (float64, error) {
	return s.values[workerID], nil
}

type stubGeo struct {
	taskCityID string
	distances  []float64
}

func (s stubGeo) ResolveCityByName(context.Context, string) (string, error) {
	return s.taskCityID, nil
}

func (s stubGeo) GetDistancesBatch(context.Context, []domain.CityPair) ([]float64, error) {
	return append([]float64(nil), s.distances...), nil
}

func TestProcessTaskOfferRejectedExcludesAttemptedWorkersAndBreaksTiesByDistance(t *testing.T) {
	repo := repository.NewMemoryMatchRepository()
	uc := NewMatchingUseCase(
		repo,
		stubAnalyzer{},
		stubSearcher{workers: []domain.WorkerInfo{
			{ID: "worker-1", Name: "Tried", CityID: "moscow"},
			{ID: "worker-2", Name: "Far", CityID: "ekaterinburg"},
			{ID: "worker-3", Name: "Close", CityID: "kazan"},
		}},
		stubRatings{values: map[string]float64{
			"worker-1": 5,
			"worker-2": 4.5,
			"worker-3": 4.5,
		}},
		stubGeo{taskCityID: "moscow", distances: []float64{1400, 700}},
	)

	uc.ProcessTaskOfferRejected(domain.TaskOfferRejectedEvent{
		TaskID:             "task-1",
		Description:        "Go work",
		ClientID:           "client-1",
		City:               "Moscow",
		ReassignmentCount:  1,
		AttemptedWorkerIDs: []string{"worker-1"},
	})

	events := repo.PollEvents()
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	if events[0].Subject != domain.MatchFoundSubject {
		t.Fatalf("subject = %q, want %q", events[0].Subject, domain.MatchFoundSubject)
	}

	var payload domain.MatchFoundEvent
	if err := json.Unmarshal(events[0].Payload, &payload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if payload.WorkerID != "worker-3" {
		t.Fatalf("worker_id = %q, want %q", payload.WorkerID, "worker-3")
	}

	result, err := repo.GetByID(payload.MatchID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if len(result.Candidates) != 2 {
		t.Fatalf("candidates = %d, want 2", len(result.Candidates))
	}
	if result.Candidates[0].WorkerID != "worker-3" {
		t.Fatalf("top candidate = %q, want %q", result.Candidates[0].WorkerID, "worker-3")
	}
}

func TestProcessTaskOfferRejectedPublishesNoMatchWhenNoEligibleWorkersRemain(t *testing.T) {
	repo := repository.NewMemoryMatchRepository()
	uc := NewMatchingUseCase(
		repo,
		stubAnalyzer{},
		stubSearcher{workers: []domain.WorkerInfo{
			{ID: "worker-1", Name: "Only", CityID: "moscow"},
		}},
		stubRatings{values: map[string]float64{"worker-1": 5}},
		stubGeo{taskCityID: "moscow", distances: []float64{1}},
	)

	uc.ProcessTaskOfferRejected(domain.TaskOfferRejectedEvent{
		TaskID:             "task-2",
		Description:        "Go work",
		ClientID:           "client-2",
		City:               "Moscow",
		ReassignmentCount:  2,
		AttemptedWorkerIDs: []string{"worker-1"},
	})

	events := repo.PollEvents()
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	if events[0].Subject != domain.MatchNoneFoundSubject {
		t.Fatalf("subject = %q, want %q", events[0].Subject, domain.MatchNoneFoundSubject)
	}
}
