package repository

import (
	"fmt"
	"sync"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

type MemoryMatchRepository struct {
	mu          sync.Mutex
	results     map[string]*domain.MatchResult
	firstByTask map[string]string
	rejections  map[string]bool
	outbox      []*domain.OutboxEvent
	seq         int
	evtSeq      int
}

func NewMemoryMatchRepository() *MemoryMatchRepository {
	return &MemoryMatchRepository{
		results:     make(map[string]*domain.MatchResult),
		firstByTask: make(map[string]string),
		rejections:  make(map[string]bool),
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

	if existing, ok := r.firstByTask[taskID]; ok {
		result := r.results[existing]
		return result.MatchID, result.Status == domain.MatchStatusCompleted
	}

	matchID = r.nextID()
	r.results[matchID] = &domain.MatchResult{
		MatchID: matchID,
		TaskID:  taskID,
		Status:  domain.MatchStatusPending,
	}
	r.firstByTask[taskID] = matchID
	return matchID, false
}

func (r *MemoryMatchRepository) CreateNewMatch(taskID string) string {
	r.mu.Lock()
	defer r.mu.Unlock()

	matchID := r.nextID()
	r.results[matchID] = &domain.MatchResult{
		MatchID: matchID,
		TaskID:  taskID,
		Status:  domain.MatchStatusPending,
	}
	return matchID
}

func (r *MemoryMatchRepository) GetFirstByTaskID(taskID string) (*domain.MatchResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	matchID, ok := r.firstByTask[taskID]
	if !ok {
		return nil, domain.NewMatchNotFound(taskID)
	}
	result := r.results[matchID]
	copy := *result
	copy.Candidates = append([]domain.MatchCandidate(nil), result.Candidates...)
	return &copy, nil
}

func (r *MemoryMatchRepository) MarkRejectionProcessed(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.rejections[key] {
		return false
	}
	r.rejections[key] = true
	return true
}

func (r *MemoryMatchRepository) AddOutboxEvent(subject string, payload []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.outbox = append(r.outbox, &domain.OutboxEvent{
		ID:      r.nextEventID(),
		Subject: subject,
		Payload: payload,
	})
}

func (r *MemoryMatchRepository) CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string) bool {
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
