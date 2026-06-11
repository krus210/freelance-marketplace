package usecase_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/usecase"
)

// fakeMatchRepo is a test double for usecase.MatchRepository.
type fakeMatchRepo struct {
	results        map[string]*domain.MatchResult
	taskMatches    map[string]string
	attemptMatches map[string]string
	events         []fakeMatchEvent
	seq            int
}

type fakeMatchEvent struct {
	subject string
	payload []byte
}

func newFakeMatchRepo() *fakeMatchRepo {
	return &fakeMatchRepo{
		results:        make(map[string]*domain.MatchResult),
		taskMatches:    make(map[string]string),
		attemptMatches: make(map[string]string),
	}
}

func (r *fakeMatchRepo) CreatePendingIfAbsent(taskID string) (string, bool) {
	if id, ok := r.taskMatches[taskID]; ok {
		return id, r.results[id].Status == domain.MatchStatusCompleted
	}
	r.seq++
	id := fmt.Sprintf("match-%d", r.seq)
	r.results[id] = &domain.MatchResult{MatchID: id, TaskID: taskID, Status: domain.MatchStatusPending}
	r.taskMatches[taskID] = id
	return id, false
}

func (r *fakeMatchRepo) CreateAttemptPendingIfAbsent(taskID string, attempt int32) (string, bool) {
	key := fmt.Sprintf("%s:%d", taskID, attempt)
	if id, ok := r.attemptMatches[key]; ok {
		return id, r.results[id].Status == domain.MatchStatusCompleted
	}
	r.seq++
	id := fmt.Sprintf("match-%d", r.seq)
	r.results[id] = &domain.MatchResult{MatchID: id, TaskID: taskID, Status: domain.MatchStatusPending}
	r.attemptMatches[key] = id
	return id, false
}

func (r *fakeMatchRepo) CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string, clientID string, taskCityID string) bool {
	m, ok := r.results[matchID]
	if !ok || m.Status == domain.MatchStatusCompleted {
		return false
	}
	m.Status = domain.MatchStatusCompleted
	m.Candidates = append([]domain.MatchCandidate(nil), candidates...)
	m.ClientID = clientID
	r.events = append(r.events, fakeMatchEvent{subject, payload})
	return true
}

func (r *fakeMatchRepo) GetByID(id string) (*domain.MatchResult, error) {
	m, ok := r.results[id]
	if !ok {
		return nil, fmt.Errorf("not found: %s", id)
	}
	cp := *m
	return &cp, nil
}

func (r *fakeMatchRepo) GetCandidatesByTaskID(taskID string) ([]domain.MatchCandidate, error) {
	id, ok := r.taskMatches[taskID]
	if !ok {
		return nil, nil
	}
	m := r.results[id]
	if m.Status != domain.MatchStatusCompleted {
		return nil, nil
	}
	return append([]domain.MatchCandidate(nil), m.Candidates...), nil
}

// fakeAnalyzer implements usecase.SkillAnalyzer.
type fakeAnalyzer struct{}

func (f *fakeAnalyzer) AnalyzeText(ctx context.Context, text string) (domain.AnalysisResult, error) {
	return domain.AnalysisResult{Requirements: []string{"go"}}, nil
}

// fakeSearcher implements usecase.WorkerSearcher.
type fakeSearcher struct{ workers []domain.WorkerInfo }

func (f *fakeSearcher) SearchBySkills(ctx context.Context, skills []string, limit int) ([]domain.WorkerInfo, error) {
	return f.workers, nil
}

// fakeRatings implements usecase.RatingProvider.
type fakeRatings struct{}

func (f *fakeRatings) GetAverageRating(ctx context.Context, workerID string) (float64, error) {
	return 4.5, nil
}

func newTestUC(repo *fakeMatchRepo, workers []domain.WorkerInfo) *usecase.MatchingUseCase {
	return usecase.NewMatchingUseCase(repo, &fakeAnalyzer{}, &fakeSearcher{workers: workers}, &fakeRatings{}, nil)
}

func TestEC001_ZeroInitialCandidates(t *testing.T) {
	repo := newFakeMatchRepo()
	uc := newTestUC(repo, nil) // no workers

	uc.ProcessTaskCreated("t1", "fix go service", "Moscow", "city-1", "client-1")

	if len(repo.events) == 0 || repo.events[0].subject != usecase.SubjectMatchExhausted {
		t.Errorf("expected match.exhausted event when zero candidates, got %v", repo.events)
	}
}

func TestEC007_SnapshotExhausted(t *testing.T) {
	repo := newFakeMatchRepo()
	workers := []domain.WorkerInfo{{ID: "w1", Name: "Alice", Skills: []string{"go"}}}
	uc := newTestUC(repo, workers)

	// Build snapshot with 1 candidate
	uc.ProcessTaskCreated("t1", "fix go", "Moscow", "city-1", "c1")
	eventsBefore := len(repo.events)

	// attempt=1 >= len(snapshot)=1 → exhausted
	uc.ProcessOfferDeclined("t1", "c1", "city-1", 1)

	if len(repo.events) <= eventsBefore {
		t.Fatal("expected new event after ProcessOfferDeclined")
	}
	last := repo.events[len(repo.events)-1]
	if last.subject != usecase.SubjectMatchExhausted {
		t.Errorf("expected match.exhausted, got %q", last.subject)
	}
}

func TestEC008_DuplicateOfferDeclined(t *testing.T) {
	repo := newFakeMatchRepo()
	workers := []domain.WorkerInfo{
		{ID: "w1", Name: "Alice", Skills: []string{"go"}},
		{ID: "w2", Name: "Bob", Skills: []string{"go"}},
	}
	uc := newTestUC(repo, workers)

	uc.ProcessTaskCreated("t1", "fix go", "Moscow", "city-1", "c1")

	// First offer.declined at attempt=1
	uc.ProcessOfferDeclined("t1", "c1", "city-1", 1)
	evtsAfter := len(repo.events)

	// Duplicate — dedup key "t1:1" already completed → no new event
	uc.ProcessOfferDeclined("t1", "c1", "city-1", 1)
	if len(repo.events) != evtsAfter {
		t.Errorf("duplicate offer.declined must not emit additional events, got %d extra", len(repo.events)-evtsAfter)
	}
}

func TestEC009_EmptySnapshot(t *testing.T) {
	repo := newFakeMatchRepo()
	uc := newTestUC(repo, nil) // no workers → empty snapshot

	uc.ProcessTaskCreated("t1", "fix go", "Moscow", "city-1", "c1")

	if len(repo.events) == 0 || repo.events[0].subject != usecase.SubjectMatchExhausted {
		t.Errorf("expected match.exhausted for empty snapshot, got %v", repo.events)
	}
}
