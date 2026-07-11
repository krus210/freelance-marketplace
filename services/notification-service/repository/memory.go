package repository

import (
	"fmt"
	"sync"
)

type MemoryNotificationRepository struct {
	mu         sync.Mutex
	seq        int
	processed  map[string]bool
	rejections map[string]bool
}

func NewMemoryNotificationRepository() *MemoryNotificationRepository {
	return &MemoryNotificationRepository{
		processed:  make(map[string]bool),
		rejections: make(map[string]bool),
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

func (r *MemoryNotificationRepository) MarkRejectionProcessed(workerID, taskID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	key := workerID + ":" + taskID
	if r.rejections[key] {
		return false
	}
	r.rejections[key] = true
	return true
}
