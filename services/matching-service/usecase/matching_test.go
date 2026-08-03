package usecase

import (
	"context"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

type fakeSkillAnalyzer struct {
	result domain.AnalysisResult
	err    error
}

func (f *fakeSkillAnalyzer) AnalyzeText(_ context.Context, _ string) (domain.AnalysisResult, error) {
	return f.result, f.err
}

type fakeWorkerSearcher struct {
	workers []domain.WorkerInfo
	err     error
}

func (f *fakeWorkerSearcher) SearchBySkills(_ context.Context, _ []string, _ int) ([]domain.WorkerInfo, error) {
	return f.workers, f.err
}

type fakeRatingProvider struct {
	ratings map[string]float64
	err     error
}

func (f *fakeRatingProvider) GetAverageRating(_ context.Context, workerID string) (float64, error) {
	if f.err != nil {
		return 0, f.err
	}
	return f.ratings[workerID], nil
}

type fakeGeoProvider struct {
	distances []float64
	err       error
}

func (f *fakeGeoProvider) GetDistances(_ context.Context, pairs []domain.CityPair) ([]float64, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.distances, nil
}

type fakeRepo struct {
	primary       *domain.MatchResult
	createdRetry  *domain.MatchResult
	outboxEvents  []domain.OutboxEvent
	lastExcluded  []string
}

func (r *fakeRepo) CreatePendingIfAbsent(taskID, clientID, city string) (string, bool) {
	if r.primary != nil && r.primary.TaskID == taskID {
		return r.primary.MatchID, r.primary.Status == domain.MatchStatusCompleted
	}
	r.primary = &domain.MatchResult{
		MatchID:  "match-1",
		TaskID:   taskID,
		ClientID: clientID,
		City:     city,
		Status:   domain.MatchStatusPending,
	}
	return "match-1", false
}

func (r *fakeRepo) CreateRetryAttempt(taskID, clientID, city string) (string, error) {
	matchID := "match-retry"
	r.createdRetry = &domain.MatchResult{
		MatchID:  matchID,
		TaskID:   taskID,
		ClientID: clientID,
		City:     city,
		Status:   domain.MatchStatusCompleted,
	}
	return matchID, nil
}

func (r *fakeRepo) CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string) bool {
	if r.primary != nil {
		r.primary.Candidates = candidates
		r.primary.Status = domain.MatchStatusCompleted
	}
	r.outboxEvents = append(r.outboxEvents, domain.OutboxEvent{Subject: subject, Payload: payload})
	return true
}

func (r *fakeRepo) CompleteWithEvents(matchID string, candidates []domain.MatchCandidate, excluded []string, events []MatchEvent) bool {
	if r.createdRetry != nil {
		r.createdRetry.Candidates = candidates
		r.createdRetry.ExcludedWorkers = excluded
	}
	if r.primary != nil && excluded != nil {
		r.primary.ExcludedWorkers = append([]string(nil), excluded...)
	}
	r.lastExcluded = excluded
	r.outboxEvents = append(r.outboxEvents[:0:0], events_as_outbox(events)...)
	return true
}

func events_as_outbox(events []MatchEvent) []domain.OutboxEvent {
	out := make([]domain.OutboxEvent, len(events))
	for i, e := range events {
		out[i] = domain.OutboxEvent{Subject: e.Subject, Payload: e.Payload}
	}
	return out
}

func (r *fakeRepo) AppendOutboxEvent(subject string, payload []byte) bool {
	r.outboxEvents = append(r.outboxEvents, domain.OutboxEvent{Subject: subject, Payload: payload})
	return true
}

func (r *fakeRepo) GetByID(id string) (*domain.MatchResult, error) {
	if r.primary != nil && r.primary.MatchID == id {
		copy := *r.primary
		copy.Candidates = append([]domain.MatchCandidate(nil), r.primary.Candidates...)
		return &copy, nil
	}
	if r.createdRetry != nil && r.createdRetry.MatchID == id {
		copy := *r.createdRetry
		copy.Candidates = append([]domain.MatchCandidate(nil), r.createdRetry.Candidates...)
		return &copy, nil
	}
	return nil, domain.NewMatchNotFound(id)
}

func (r *fakeRepo) GetByTaskID(taskID string) (*domain.MatchResult, error) {
	if r.primary != nil && r.primary.TaskID == taskID {
		copy := *r.primary
		copy.Candidates = append([]domain.MatchCandidate(nil), r.primary.Candidates...)
		copy.ExcludedWorkers = append([]string(nil), r.primary.ExcludedWorkers...)
		return &copy, nil
	}
	return nil, domain.NewMatchNotFound(taskID)
}

func newTestUseCase(repo *fakeRepo) *MatchingUseCase {
	return NewMatchingUseCase(
		repo,
		&fakeSkillAnalyzer{result: domain.AnalysisResult{Requirements: []string{"plumbing"}}},
		&fakeWorkerSearcher{workers: []domain.WorkerInfo{
			{ID: "W1", Name: "Worker 1", City: "Moscow"},
			{ID: "W2", Name: "Worker 2", City: "Saint Petersburg"},
			{ID: "W3", Name: "Worker 3", City: "Kazan"},
		}},
		&fakeRatingProvider{ratings: map[string]float64{"W1": 4.7, "W2": 4.7, "W3": 4.7}},
		&fakeGeoProvider{distances: []float64{5, 600, 800}},
	)
}

func TestProcessTaskCreated_DistanceTieBreak(t *testing.T) {
	repo := &fakeRepo{}
	uc := newTestUseCase(repo)

	uc.ProcessTaskCreated("task-1", "client-1", "Fix plumbing", "Moscow")

	if repo.primary == nil {
		t.Fatal("expected primary result")
	}
	if len(repo.primary.Candidates) != 3 {
		t.Fatalf("expected 3 candidates, got %d", len(repo.primary.Candidates))
	}
	if repo.primary.Candidates[0].WorkerID != "W1" {
		t.Errorf("expected W1 first (closer to Moscow), got %s", repo.primary.Candidates[0].WorkerID)
	}
	if repo.primary.Candidates[0].Distance != 5 {
		t.Errorf("expected W1 distance 5, got %v", repo.primary.Candidates[0].Distance)
	}
}

func TestHandleTaskRejected_HappyPath(t *testing.T) {
	repo := &fakeRepo{}
	uc := newTestUseCase(repo)

	uc.ProcessTaskCreated("task-1", "client-1", "Fix plumbing", "Moscow")

	repo.outboxEvents = nil

	uc.HandleTaskRejected(domain.TaskRejectedEvent{
		TaskID:            "task-1",
		RejectedWorkerID:  "W1",
		ReassignmentCount: 1,
		ClientID:          "client-1",
		City:              "Moscow",
	})

	if repo.createdRetry == nil {
		t.Fatal("expected retry attempt to be created")
	}
	if repo.createdRetry.MatchID == repo.primary.MatchID {
		t.Errorf("retry should have a fresh match_id (was %s)", repo.createdRetry.MatchID)
	}
	if len(repo.lastExcluded) != 1 || repo.lastExcluded[0] != "W1" {
		t.Errorf("excluded list = %v, want [W1]", repo.lastExcluded)
	}

	var sawMatchFound, sawTaskReassigned bool
	for _, e := range repo.outboxEvents {
		switch e.Subject {
		case "match.found":
			sawMatchFound = true
		case "task.reassigned":
			sawTaskReassigned = true
		}
	}
	if !sawMatchFound {
		t.Error("expected match.found event on retry")
	}
	if !sawTaskReassigned {
		t.Error("expected task.reassigned event on retry")
	}
}

func TestHandleTaskRejected_RecursionCap(t *testing.T) {
	repo := &fakeRepo{}
	uc := newTestUseCase(repo)

	uc.ProcessTaskCreated("task-1", "client-1", "Fix plumbing", "Moscow")
	repo.outboxEvents = nil

	uc.HandleTaskRejected(domain.TaskRejectedEvent{
		TaskID:            "task-1",
		RejectedWorkerID:  "W1",
		ReassignmentCount: 4,
		ClientID:          "client-1",
		City:              "Moscow",
	})

	if repo.createdRetry != nil {
		t.Error("expected no retry attempt when count > 3")
	}

	var sawTaskFailed bool
	for _, e := range repo.outboxEvents {
		if e.Subject == "task.failed" {
			sawTaskFailed = true
		}
	}
	if !sawTaskFailed {
		t.Error("expected task.failed event on recursion cap")
	}
}

func TestHandleTaskRejected_ExclusionList(t *testing.T) {
	repo := &fakeRepo{}
	uc := newTestUseCase(repo)

	uc.ProcessTaskCreated("task-1", "client-1", "Fix plumbing", "Moscow")

	uc.HandleTaskRejected(domain.TaskRejectedEvent{
		TaskID:            "task-1",
		RejectedWorkerID:  "W1",
		ReassignmentCount: 1,
		ClientID:          "client-1",
		City:              "Moscow",
	})

	uc.HandleTaskRejected(domain.TaskRejectedEvent{
		TaskID:            "task-1",
		RejectedWorkerID:  "W2",
		ReassignmentCount: 2,
		ClientID:          "client-1",
		City:              "Moscow",
	})

	if len(repo.lastExcluded) != 2 {
		t.Errorf("excluded list = %v, want [W1 W2]", repo.lastExcluded)
	}
}
