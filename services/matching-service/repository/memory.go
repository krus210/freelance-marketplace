package repository

import (
	"fmt"
	"sync"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

const attemptKeyFmt = "%s:%d"

type MemoryMatchRepository struct {
	mu             sync.Mutex
	results        map[string]*domain.MatchResult // matchID → result
	taskMatches    map[string]string              // taskID → matchID (for CreatePendingIfAbsent)
	attemptMatches map[string]string              // "taskID:attempt" → matchID
	outbox         []*domain.OutboxEvent
	seq            int
	evtSeq         int
}

func NewMemoryMatchRepository() *MemoryMatchRepository {
	return &MemoryMatchRepository{
		results:        make(map[string]*domain.MatchResult),
		taskMatches:    make(map[string]string),
		attemptMatches: make(map[string]string),
	}
}

func (r *MemoryMatchRepository) nextID() string {
	r.seq++
	return fmt.Sprintf("match-%d", r.seq)
}

func (r *MemoryMatchRepository) nextEventID() string {
	r.evtSeq++
	return fmt.Sprintf("mevt-%d", r.evtSeq)
}

func (r *MemoryMatchRepository) CreatePendingIfAbsent(taskID string) (matchID string, alreadyCompleted bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if existing, ok := r.taskMatches[taskID]; ok {
		m := r.results[existing]
		return existing, m.Status == domain.MatchStatusCompleted
	}

	matchID = r.nextID()
	r.results[matchID] = &domain.MatchResult{
		MatchID: matchID,
		TaskID:  taskID,
		Status:  domain.MatchStatusPending,
	}
	r.taskMatches[taskID] = matchID
	return matchID, false
}

// CreateAttemptPendingIfAbsent creates a new pending match for a specific reassignment attempt.
// Key: "taskID:attempt" — disjoint from CreatePendingIfAbsent's "taskID" key.
func (r *MemoryMatchRepository) CreateAttemptPendingIfAbsent(taskID string, attempt int32) (matchID string, alreadyCompleted bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	key := fmt.Sprintf(attemptKeyFmt, taskID, attempt)
	if existing, ok := r.attemptMatches[key]; ok {
		m := r.results[existing]
		return existing, m.Status == domain.MatchStatusCompleted
	}

	matchID = r.nextID()
	r.results[matchID] = &domain.MatchResult{
		MatchID: matchID,
		TaskID:  taskID,
		Status:  domain.MatchStatusPending,
	}
	r.attemptMatches[key] = matchID
	return matchID, false
}

func (r *MemoryMatchRepository) CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string, clientID string, taskCityID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	existing, ok := r.results[matchID]
	if !ok {
		return false
	}
	if existing.Status == domain.MatchStatusCompleted {
		return false
	}

	existing.Candidates = append([]domain.MatchCandidate(nil), candidates...)
	existing.Status = domain.MatchStatusCompleted
	existing.ClientID = clientID
	existing.TaskCityID = taskCityID

	evtID := r.nextEventID()
	r.outbox = append(r.outbox, &domain.OutboxEvent{
		ID:      evtID,
		Subject: subject,
		Payload: payload,
	})
	return true
}

// GetCandidatesByTaskID returns the snapshot stored for the initial task match.
func (r *MemoryMatchRepository) GetCandidatesByTaskID(taskID string) ([]domain.MatchCandidate, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	matchID, ok := r.taskMatches[taskID]
	if !ok {
		return nil, nil
	}
	m := r.results[matchID]
	if m.Status != domain.MatchStatusCompleted {
		return nil, nil
	}
	return append([]domain.MatchCandidate(nil), m.Candidates...), nil
}

func (r *MemoryMatchRepository) GetByID(id string) (*domain.MatchResult, error) {
	r.mu.Lock()
	result, ok := r.results[id]
	if !ok {
		r.mu.Unlock()
		return nil, domain.NewMatchNotFound(id)
	}
	cp := *result
	cp.Candidates = append([]domain.MatchCandidate(nil), result.Candidates...)
	r.mu.Unlock()
	return &cp, nil
}

func (r *MemoryMatchRepository) PollEvents() []domain.OutboxEvent {
	r.mu.Lock()
	defer r.mu.Unlock()

	var result []domain.OutboxEvent
	for _, e := range r.outbox {
		if !e.Published {
			result = append(result, *e)
		}
	}
	return result
}

func (r *MemoryMatchRepository) MarkPublished(eventID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, e := range r.outbox {
		if e.ID == eventID {
			e.Published = true
			return
		}
	}
}
