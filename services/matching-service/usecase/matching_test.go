package usecase_test

import (
	"context"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/usecase"
)

type fakeMatchRepo struct {
	results map[string]*domain.MatchResult
	events  []string
}

func newFakeMatchRepo() *fakeMatchRepo {
	return &fakeMatchRepo{results: make(map[string]*domain.MatchResult)}
}

func (r *fakeMatchRepo) CreatePendingIfAbsent(taskID string) (string, bool) {
	for id, res := range r.results {
		if res.TaskID == taskID { return id, res.Status == domain.MatchStatusCompleted }
	}
	mid := "match-" + taskID
	r.results[mid] = &domain.MatchResult{MatchID: mid, TaskID: taskID, Status: domain.MatchStatusPending}
	return mid, false
}

func (r *fakeMatchRepo) CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string) bool {
	res, ok := r.results[matchID]
	if !ok || res.Status == domain.MatchStatusCompleted { return false }
	res.Candidates = candidates
	res.Status = domain.MatchStatusCompleted
	r.events = append(r.events, subject)
	return true
}

func (r *fakeMatchRepo) GetByID(id string) (*domain.MatchResult, error) {
	res, ok := r.results[id]
	if !ok { return nil, domain.NewMatchNotFound(id) }
	cp := *res
	cp.Candidates = append([]domain.MatchCandidate(nil), res.Candidates...)
	return &cp, nil
}

func (r *fakeMatchRepo) GetByTaskID(taskID string) (*domain.MatchResult, error) {
	for _, res := range r.results {
		if res.TaskID == taskID {
			cp := *res
			cp.Candidates = append([]domain.MatchCandidate(nil), res.Candidates...)
			return &cp, nil
		}
	}
	return nil, domain.NewMatchNotFound(taskID)
}

func (r *fakeMatchRepo) AppendOutboxEvent(subject string, payload []byte) {
	r.events = append(r.events, subject)
}

func (r *fakeMatchRepo) PollEvents() []domain.OutboxEvent  { return nil }
func (r *fakeMatchRepo) MarkPublished(eventID string)      {}

type fakeAnalyzer struct{}
func (a *fakeAnalyzer) AnalyzeText(_ context.Context, _ string) (domain.AnalysisResult, error) {
	return domain.AnalysisResult{Requirements: []string{"plumbing"}}, nil
}

type fakeSearcher struct{ workers []domain.WorkerInfo }
func (s *fakeSearcher) SearchBySkills(_ context.Context, _ []string, _ int) ([]domain.WorkerInfo, error) {
	return s.workers, nil
}

type fakeRatings struct{ ratings map[string]float64 }
func (r *fakeRatings) GetAverageRating(_ context.Context, workerID string) (float64, error) {
	return r.ratings[workerID], nil
}

type fakeGeo struct{}
func (g *fakeGeo) GetDistancesBatch(_ context.Context, pairs [][2]string) ([]float64, error) {
	dists := make([]float64, len(pairs))
	for i := range dists { dists[i] = 100.0 }
	return dists, nil
}

type fakeTaskSvc struct{ count int32; status string }
func (t *fakeTaskSvc) RecordRejection(_ context.Context, _, _ string) (int32, string, error) {
	t.count++
	if t.count > 3 { t.status = "failed" } else { t.status = "open" }
	return t.count, t.status, nil
}

func buildUC(repo *fakeMatchRepo, workers []domain.WorkerInfo, ratings map[string]float64, taskSvc *fakeTaskSvc) *usecase.MatchingUseCase {
	return usecase.NewMatchingUseCase(repo, &fakeAnalyzer{}, &fakeSearcher{workers: workers}, &fakeRatings{ratings: ratings}, &fakeGeo{}, taskSvc)
}

func TestProcessOfferDeclined_picksNextCandidate(t *testing.T) {
	repo := newFakeMatchRepo()
	workers := []domain.WorkerInfo{{ID: "w1", Name: "Alice", CityID: "city-1"}, {ID: "w2", Name: "Bob", CityID: "city-2"}}
	ratings := map[string]float64{"w1": 4.5, "w2": 4.0}
	taskSvc := &fakeTaskSvc{}

	uc := buildUC(repo, workers, ratings, taskSvc)
	uc.ProcessTaskCreated("task-1", "fix faucet", "city-moscow")

	repo.events = nil
	uc.ProcessOfferDeclined("task-1", "w1")

	if len(repo.events) == 0 { t.Fatal("expected match.found event after decline") }
	if repo.events[0] != "match.found" { t.Fatalf("expected match.found, got %q", repo.events[0]) }
}

func TestProcessOfferDeclined_stopsWhenFailed(t *testing.T) {
	repo := newFakeMatchRepo()
	workers := []domain.WorkerInfo{
		{ID: "w1", Name: "Alice", CityID: "c1"}, {ID: "w2", Name: "Bob", CityID: "c2"},
		{ID: "w3", Name: "Carol", CityID: "c3"}, {ID: "w4", Name: "Dave", CityID: "c4"},
	}
	ratings := map[string]float64{"w1": 4.5, "w2": 4.0, "w3": 3.5, "w4": 3.0}
	taskSvc := &fakeTaskSvc{}

	uc := buildUC(repo, workers, ratings, taskSvc)
	uc.ProcessTaskCreated("task-2", "fix faucet", "city-moscow")

	for _, wid := range []string{"w1", "w2", "w3"} {
		repo.events = nil
		uc.ProcessOfferDeclined("task-2", wid)
	}
	repo.events = nil
	uc.ProcessOfferDeclined("task-2", "w4")

	for _, e := range repo.events {
		if e == "match.found" { t.Fatal("should not emit match.found when task is failed") }
	}
}
