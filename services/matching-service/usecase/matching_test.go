package usecase

import (
	"context"
	"math"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

type mockRepo struct {
	results  map[string]*domain.MatchResult
	events   []mockEvent
}

type mockEvent struct {
	subject string
	payload []byte
}

func newMockRepo() *mockRepo {
	return &mockRepo{results: make(map[string]*domain.MatchResult)}
}

func (m *mockRepo) CreatePendingIfAbsent(taskID string) (string, bool) {
	for _, r := range m.results {
		if r.TaskID == taskID {
			return r.MatchID, r.Status == domain.MatchStatusCompleted
		}
	}
	matchID := "match-" + taskID
	m.results[matchID] = &domain.MatchResult{MatchID: matchID, TaskID: taskID, Status: domain.MatchStatusPending}
	return matchID, false
}

func (m *mockRepo) CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string) bool {
	r, ok := m.results[matchID]
	if !ok || r.Status == domain.MatchStatusCompleted {
		return false
	}
	r.Candidates = append([]domain.MatchCandidate(nil), candidates...)
	r.Status = domain.MatchStatusCompleted
	m.events = append(m.events, mockEvent{subject: subject, payload: payload})
	return true
}

func (m *mockRepo) GetByID(id string) (*domain.MatchResult, error) {
	r, ok := m.results[id]
	if !ok {
		return nil, domain.NewMatchNotFound(id)
	}
	copy := *r
	return &copy, nil
}

func (m *mockRepo) GetByTaskID(taskID string) (*domain.MatchResult, error) {
	for _, r := range m.results {
		if r.TaskID == taskID {
			copy := *r
			copy.Candidates = append([]domain.MatchCandidate(nil), r.Candidates...)
			copy.RejectedWorkers = append([]string(nil), r.RejectedWorkers...)
			return &copy, nil
		}
	}
	return nil, domain.NewTaskNotFound(taskID)
}

func (m *mockRepo) AddRejectedWorker(matchID, workerID string) bool {
	r, ok := m.results[matchID]
	if !ok {
		return false
	}
	for _, w := range r.RejectedWorkers {
		if w == workerID {
			return false
		}
	}
	r.RejectedWorkers = append(r.RejectedWorkers, workerID)
	return true
}

func (m *mockRepo) AddEvent(payload []byte, subject string) {
	m.events = append(m.events, mockEvent{subject: subject, payload: payload})
}

func (m *mockRepo) PollEvents() []domain.OutboxEvent { return nil }
func (m *mockRepo) MarkPublished(eventID string)     {}

type mockAnalyzer struct{}

func (m *mockAnalyzer) AnalyzeText(ctx context.Context, text string) (domain.AnalysisResult, error) {
	return domain.AnalysisResult{Requirements: []string{"Go"}}, nil
}

type mockSearcher struct{}

func (m *mockSearcher) SearchBySkills(ctx context.Context, skills []string, limit int) ([]domain.WorkerInfo, error) {
	return []domain.WorkerInfo{
		{ID: "w1", Name: "Worker 1", CityID: "moscow"},
		{ID: "w2", Name: "Worker 2", CityID: "spb"},
		{ID: "w3", Name: "Worker 3", CityID: "kazan"},
	}, nil
}

type mockRatings struct{}

func (m *mockRatings) GetAverageRating(ctx context.Context, workerID string) (float64, error) {
	return 4.5, nil
}

type mockGeo struct{}

func (m *mockGeo) GetCityByName(ctx context.Context, name string) (string, float64, float64, error) {
	return "moscow", 55.7558, 37.6173, nil
}

func (m *mockGeo) GetDistancesBatch(ctx context.Context, pairs []domain.CityPair) ([]float64, error) {
	result := make([]float64, len(pairs))
	for i := range pairs {
		result[i] = 100.0 * float64(i+1)
	}
	return result, nil
}

type mockTaskManager struct {
	counts map[string]int32
	failed map[string]bool
}

func newMockTaskManager() *mockTaskManager {
	return &mockTaskManager{counts: make(map[string]int32), failed: make(map[string]bool)}
}

func (m *mockTaskManager) IncrementReassignment(ctx context.Context, taskID string) (int32, error) {
	m.counts[taskID]++
	return m.counts[taskID], nil
}

func (m *mockTaskManager) FailTask(ctx context.Context, taskID string) error {
	m.failed[taskID] = true
	return nil
}

func setupTestUsecase(t *testing.T) (*MatchingUseCase, *mockRepo, *mockTaskManager) {
	repo := newMockRepo()
	tm := newMockTaskManager()
	uc := NewMatchingUseCase(repo, &mockAnalyzer{}, &mockSearcher{}, &mockRatings{}, &mockGeo{})
	uc.SetTaskStateManager(tm)
	uc.SetClientIDForTask("task-reassign", "client-1")
	return uc, repo, tm
}

func TestProcessOfferRejection_ReassignToNext(t *testing.T) {
	uc, repo, tm := setupTestUsecase(t)
	uc.ProcessTaskCreated("task-reassign", "need Go developer", "Moscow", "client-1")

	uc.ProcessOfferRejection("task-reassign", "w1")

	if len(tm.counts) != 1 || tm.counts["task-reassign"] != 1 {
		t.Errorf("expected reassignment count=1, got %v", tm.counts)
	}
	if tm.failed["task-reassign"] {
		t.Error("task should not be failed after first rejection")
	}

	lastEvent := repo.events[len(repo.events)-1]
	if lastEvent.subject != "match.found" {
		t.Errorf("expected match.found event, got %q", lastEvent.subject)
	}
}

func TestProcessOfferRejection_ThreeRejectionsFailTask(t *testing.T) {
	uc, repo, tm := setupTestUsecase(t)
	uc.ProcessTaskCreated("task-reassign", "need Go developer", "Moscow", "client-1")

	uc.ProcessOfferRejection("task-reassign", "w1")
	uc.ProcessOfferRejection("task-reassign", "w2")
	uc.ProcessOfferRejection("task-reassign", "w3")

	if !tm.failed["task-reassign"] {
		t.Error("task should be failed after 3 rejections")
	}

	lastEvent := repo.events[len(repo.events)-1]
	if lastEvent.subject != "task.failed" {
		t.Errorf("expected task.failed event, got %q", lastEvent.subject)
	}
}

func TestProcessOfferRejection_Idempotent(t *testing.T) {
	uc, _, tm := setupTestUsecase(t)
	uc.ProcessTaskCreated("task-reassign", "need Go developer", "Moscow", "client-1")

	uc.ProcessOfferRejection("task-reassign", "w1")
	uc.ProcessOfferRejection("task-reassign", "w1")

	if tm.counts["task-reassign"] != 1 {
		t.Errorf("expected count=1 (idempotent), got %d", tm.counts["task-reassign"])
	}
}

func TestProcessOfferRejection_NoCandidatesLeft(t *testing.T) {
	uc, _, tm := setupTestUsecase(t)
	uc.ProcessTaskCreated("task-reassign", "need Go developer", "Moscow", "client-1")

	uc.ProcessOfferRejection("task-reassign", "w1")
	uc.ProcessOfferRejection("task-reassign", "w2")
	uc.ProcessOfferRejection("task-reassign", "w3")

	if !tm.failed["task-reassign"] {
		t.Error("task should be failed when all candidates rejected")
	}
}

func TestProcessOfferRejection_MatchNotFound(t *testing.T) {
	uc, _, tm := setupTestUsecase(t)
	uc.ProcessOfferRejection("nonexistent", "w1")

	if len(tm.counts) != 0 {
		t.Errorf("expected no increments for nonexistent task, got %v", tm.counts)
	}
}

func TestProcessTaskCreated_DistanceTieBreaker(t *testing.T) {
	uc, repo, _ := setupTestUsecase(t)
	uc.ProcessTaskCreated("task-dist", "need Go developer", "Moscow", "client-1")

	result, err := repo.GetByTaskID("task-dist")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(result.Candidates) != 3 {
		t.Fatalf("expected 3 candidates, got %d", len(result.Candidates))
	}
	for _, c := range result.Candidates {
		if c.Distance == math.MaxFloat64 {
			t.Errorf("expected distance to be set for worker %s, got MaxFloat64", c.WorkerID)
		}
	}
}

func TestProcessTaskCreated_RatingTieBreakerByDistance(t *testing.T) {
	uc, repo, _ := setupTestUsecase(t)
	uc.ProcessTaskCreated("task-tie", "need Go developer", "Moscow", "client-1")

	result, err := repo.GetByTaskID("task-tie")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(result.Candidates) < 2 {
		t.Fatalf("expected at least 2 candidates, got %d", len(result.Candidates))
	}

	first := result.Candidates[0]
	second := result.Candidates[1]

	if first.Score != second.Score {
		t.Skipf("ratings differ (%.2f vs %.2f), distance tie-breaker not exercised", first.Score, second.Score)
	}

	if first.Distance > second.Distance {
		t.Errorf("expected closer candidate first: first.Distance=%.2f, second.Distance=%.2f",
			first.Distance, second.Distance)
	}
}
