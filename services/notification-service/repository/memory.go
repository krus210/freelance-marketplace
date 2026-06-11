package repository

import (
	"fmt"
	"sync"
)

type MemoryNotificationRepository struct {
	mu          sync.Mutex
	seq         int
	processed   map[string]bool
	failedTasks map[string]bool
}

func NewMemoryNotificationRepository() *MemoryNotificationRepository {
	return &MemoryNotificationRepository{
		processed:   make(map[string]bool),
		failedTasks: make(map[string]bool),
	}
}

func (r *MemoryNotificationRepository) NextID() string {
	r.mu.Lock()
	r.seq++
	id := fmt.Sprintf("notif-%d", r.seq)
	r.mu.Unlock()
	return id
}

// MarkProcessed records the dedup key and returns false if already present.
func (r *MemoryNotificationRepository) MarkProcessed(dedupKey string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.processed[dedupKey] {
		return false
	}
	r.processed[dedupKey] = true
	return true
}

// IsTaskFailed returns true if the task has already been handled as failed.
func (r *MemoryNotificationRepository) IsTaskFailed(taskID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.failedTasks[taskID]
}

// MarkTaskFailed records that the task.failed notification has been sent.
func (r *MemoryNotificationRepository) MarkTaskFailed(taskID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failedTasks[taskID] = true
}
