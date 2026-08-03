package repository

import (
	"fmt"
	"sync"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

type MemoryMatchRepository struct {
	mu         sync.Mutex
	results    map[string]*domain.MatchResult
	candidates map[string][]domain.MatchCandidate
	outbox     []*domain.OutboxEvent
	seq        int
	evtSeq     int
}

func NewMemoryMatchRepository() *MemoryMatchRepository {
	return &MemoryMatchRepository{
		results:    make(map[string]*domain.MatchResult),
		candidates: make(map[string][]domain.MatchCandidate),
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

func (r *MemoryMatchRepository) CreatePendingIfAbsent(taskID, clientID string) (matchID string, alreadyCompleted bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, result := range r.results {
		if result.TaskID == taskID {
			return result.MatchID, result.Status == domain.MatchStatusCompleted
		}
	}

	matchID = r.nextID()
	r.results[matchID] = &domain.MatchResult{
		MatchID:  matchID,
		TaskID:   taskID,
		ClientID: clientID,
		Status:   domain.MatchStatusPending,
	}
	return matchID, false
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

func (r *MemoryMatchRepository) StoreCandidates(taskID string, candidates []domain.MatchCandidate) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.candidates[taskID] = append([]domain.MatchCandidate(nil), candidates...)
}

func (r *MemoryMatchRepository) GetCandidates(taskID string) []domain.MatchCandidate {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]domain.MatchCandidate(nil), r.candidates[taskID]...)
}

func (r *MemoryMatchRepository) GetMatchResultByTaskID(taskID string) (*domain.MatchResult, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, result := range r.results {
		if result.TaskID == taskID {
			copy := *result
			copy.Candidates = append([]domain.MatchCandidate(nil), result.Candidates...)
			copy.RejectedWorkerIDs = append([]string(nil), result.RejectedWorkerIDs...)
			return &copy, true
		}
	}
	return nil, false
}

func (r *MemoryMatchRepository) MarkWorkerRejected(taskID, workerID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, result := range r.results {
		if result.TaskID == taskID {
			result.RejectedWorkerIDs = append(result.RejectedWorkerIDs, workerID)
			return
		}
	}
}

func (r *MemoryMatchRepository) GetNextCandidate(taskID string) (*domain.MatchCandidate, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	result, ok := r.results[taskID]
	if !ok {
		return nil, false
	}

	rejected := make(map[string]bool, len(result.RejectedWorkerIDs))
	for _, id := range result.RejectedWorkerIDs {
		rejected[id] = true
	}

	for i := range result.Candidates {
		c := &result.Candidates[i]
		if !rejected[c.WorkerID] {
			return c, true
		}
	}
	return nil, false
}

func (r *MemoryMatchRepository) AddOutboxEvent(subject string, payload []byte) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.evtSeq++
	evtID := fmt.Sprintf("mevt-%d", r.evtSeq)
	r.outbox = append(r.outbox, &domain.OutboxEvent{
		ID:      evtID,
		Subject: subject,
		Payload: payload,
	})
	return evtID
}
