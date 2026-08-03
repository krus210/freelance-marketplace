package repository

import (
	"fmt"
	"sync"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/usecase"
)

type MemoryMatchRepository struct {
	mu        sync.Mutex
	results   map[string]*domain.MatchResult
	primaryBy map[string]string
	outbox    []*domain.OutboxEvent
	seq       int
	evtSeq    int
}

func NewMemoryMatchRepository() *MemoryMatchRepository {
	return &MemoryMatchRepository{
		results:   make(map[string]*domain.MatchResult),
		primaryBy: make(map[string]string),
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

func (r *MemoryMatchRepository) CreatePendingIfAbsent(taskID, clientID, city string) (matchID string, alreadyCompleted bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if primaryID, ok := r.primaryBy[taskID]; ok {
		result := r.results[primaryID]
		return result.MatchID, result.Status == domain.MatchStatusCompleted
	}

	matchID = r.nextID()
	r.results[matchID] = &domain.MatchResult{
		MatchID:  matchID,
		TaskID:   taskID,
		ClientID: clientID,
		City:     city,
		Status:   domain.MatchStatusPending,
	}
	r.primaryBy[taskID] = matchID
	return matchID, false
}

func (r *MemoryMatchRepository) CreateRetryAttempt(taskID, clientID, city string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	matchID := r.nextID()
	r.results[matchID] = &domain.MatchResult{
		MatchID:  matchID,
		TaskID:   taskID,
		ClientID: clientID,
		City:     city,
		Status:   domain.MatchStatusPending,
	}
	return matchID, nil
}

func (r *MemoryMatchRepository) CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string) bool {
	return r.CompleteWithEvents(matchID, candidates, nil, []usecase.MatchEvent{{Subject: subject, Payload: payload}})
}

func (r *MemoryMatchRepository) CompleteWithEvents(matchID string, candidates []domain.MatchCandidate, excluded []string, events []usecase.MatchEvent) bool {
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
	if excluded != nil {
		existing.ExcludedWorkers = append([]string(nil), excluded...)
	}
	existing.Status = domain.MatchStatusCompleted

	if primaryID, ok := r.primaryBy[existing.TaskID]; ok && primaryID != matchID {
		if primary := r.results[primaryID]; primary != nil && excluded != nil {
			primary.ExcludedWorkers = append([]string(nil), excluded...)
		}
	}

	for _, e := range events {
		evtID := r.nextEventID()
		r.outbox = append(r.outbox, &domain.OutboxEvent{
			ID:      evtID,
			Subject: e.Subject,
			Payload: e.Payload,
		})
	}
	return true
}

func (r *MemoryMatchRepository) AppendOutboxEvent(subject string, payload []byte) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	evtID := r.nextEventID()
	r.outbox = append(r.outbox, &domain.OutboxEvent{
		ID:      evtID,
		Subject: subject,
		Payload: payload,
	})
	return true
}

func (r *MemoryMatchRepository) GetByID(id string) (*domain.MatchResult, error) {
	r.mu.Lock()
	result, ok := r.results[id]
	if !ok {
		r.mu.Unlock()
		return nil, domain.NewMatchNotFound(id)
	}
	copy := *result
	copy.Candidates = append([]domain.MatchCandidate(nil), result.Candidates...)
	copy.ExcludedWorkers = append([]string(nil), result.ExcludedWorkers...)
	r.mu.Unlock()
	return &copy, nil
}

func (r *MemoryMatchRepository) GetByTaskID(taskID string) (*domain.MatchResult, error) {
	r.mu.Lock()
	primaryID, ok := r.primaryBy[taskID]
	if !ok {
		r.mu.Unlock()
		return nil, domain.NewMatchNotFound(taskID)
	}
	result := r.results[primaryID]
	copy := *result
	copy.Candidates = append([]domain.MatchCandidate(nil), result.Candidates...)
	copy.ExcludedWorkers = append([]string(nil), result.ExcludedWorkers...)
	r.mu.Unlock()
	return &copy, nil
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
