package usecase

import (
	"context"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

type mockRepo struct {
	MatchRepository
	results map[string]*domain.MatchResult
}

func (m *mockRepo) CreatePendingIfAbsent(taskID string) (string, bool) {
	if m.results == nil {
		m.results = make(map[string]*domain.MatchResult)
	}
	m.results["match-1"] = &domain.MatchResult{
		MatchID: "match-1",
		TaskID:  taskID,
		Status:  domain.MatchStatusPending,
	}
	return "match-1", false
}

func (m *mockRepo) CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string) bool {
	if r, ok := m.results[matchID]; ok {
		r.Candidates = candidates
		r.Status = domain.MatchStatusCompleted
		return true
	}
	return false
}

type mockAnalyzer struct{}

func (a *mockAnalyzer) AnalyzeText(ctx context.Context, text string) (domain.AnalysisResult, error) {
	return domain.AnalysisResult{Requirements: []string{"Go"}}, nil
}

type mockSearcher struct{}

func (s *mockSearcher) SearchBySkills(ctx context.Context, skills []string, limit int) ([]domain.WorkerInfo, error) {
	return []domain.WorkerInfo{
		{ID: "w1", Name: "Worker A", CityID: "moscow"},
		{ID: "w2", Name: "Worker B", CityID: "spb"},
	}, nil
}

type mockRatings struct{}

func (r *mockRatings) GetAverageRating(ctx context.Context, workerID string) (float64, error) {
	// Both workers have identical rating of 5.0
	return 5.0, nil
}

type mockGeo struct {
	distances map[string]float64
}

func (g *mockGeo) GetDistance(ctx context.Context, from, to string) (float64, error) {
	return g.distances[from+"-"+to], nil
}

func TestMatchingSortingWithGeoTieBreaker(t *testing.T) {
	repo := &mockRepo{}
	analyzer := &mockAnalyzer{}
	searcher := &mockSearcher{}
	ratings := &mockRatings{}
	// w1 (moscow) is closer to moscow (0km) than w2 (spb) to moscow (700km)
	geo := &mockGeo{
		distances: map[string]float64{
			"moscow-moscow": 0.0,
			"moscow-spb":    700.0,
		},
	}

	uc := NewMatchingUseCase(repo, analyzer, searcher, ratings, geo)
	uc.ProcessTaskCreated("task-1", "Need Go developer", "moscow", "client-1")

	result := repo.results["match-1"]
	if result == nil {
		t.Fatal("expected match result to be created, got nil")
	}

	if len(result.Candidates) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(result.Candidates))
	}

	// Since Worker A (w1) is closer, they MUST be first in candidates (Candidates[0])
	if result.Candidates[0].WorkerID != "w1" {
		t.Errorf("expected w1 (closer worker) to be sorted first, got %s", result.Candidates[0].WorkerID)
	}
}
