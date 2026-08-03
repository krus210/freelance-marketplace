package repository

import (
	"fmt"
	"sync"
)

type OutboxEvent struct {
	ID        string
	Subject   string
	Payload   []byte
	Published bool
}

type MemoryWorkerRepository struct {
	mu     sync.Mutex
	outbox []*OutboxEvent
	evtSeq int
}

func NewMemoryWorkerRepository() *MemoryWorkerRepository {
	return &MemoryWorkerRepository{}
}

func (r *MemoryWorkerRepository) nextEventID() string {
	r.evtSeq++
	return fmt.Sprintf("wevt-%d", r.evtSeq)
}

func (r *MemoryWorkerRepository) CreateWithEvent(subject string, payload []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.outbox = append(r.outbox, &OutboxEvent{
		ID:      r.nextEventID(),
		Subject: subject,
		Payload: payload,
	})
	return nil
}

func (r *MemoryWorkerRepository) PollEvents() []OutboxEvent {
	r.mu.Lock()
	defer r.mu.Unlock()

	var result []OutboxEvent
	for _, e := range r.outbox {
		if !e.Published {
			result = append(result, *e)
		}
	}
	return result
}

func (r *MemoryWorkerRepository) MarkPublished(eventID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, e := range r.outbox {
		if e.ID == eventID {
			e.Published = true
			return
		}
	}
}
