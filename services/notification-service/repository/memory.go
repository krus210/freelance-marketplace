package repository

import (
	"fmt"
	"sync"
)

type MemoryNotificationRepository struct {
	mu        sync.Mutex
	seq       int
	processed map[string]bool
}

func NewMemoryNotificationRepository() *MemoryNotificationRepository {
	return &MemoryNotificationRepository{
		processed: make(map[string]bool),
	}
}

func (r *MemoryNotificationRepository) NextID() string {
	r.mu.Lock()
	r.seq++
	id := fmt.Sprintf("notif-%d", r.seq)
	r.mu.Unlock()
	return id
}

func (r *MemoryNotificationRepository) MarkProcessed(dedupKey string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.processed[dedupKey] {
		return false
	}
	r.processed[dedupKey] = true
	return true
}
