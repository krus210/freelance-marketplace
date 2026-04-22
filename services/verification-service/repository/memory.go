package repository

import (
	"fmt"
	"sync"

	"github.com/sskorolev/freelance-marketplace/services/verification-service/domain"
)

const (
	seedVerifiedMethod = "passport"
	seedVerifiedAt     = "2025-06-01T10:00:00Z"
)

type MemoryRepository struct {
	mu      sync.RWMutex
	records map[string]*domain.VerificationRecord
}

func NewMemoryRepository() *MemoryRepository {
	r := &MemoryRepository{
		records: make(map[string]*domain.VerificationRecord),
	}
	r.seed()
	return r
}

func (r *MemoryRepository) seed() {

	for i := 1; i <= 10; i++ {
		id := fmt.Sprintf("w%d", i)
		r.records[id] = &domain.VerificationRecord{
			WorkerID:   id,
			Verified:   true,
			VerifiedAt: seedVerifiedAt,
			Method:     seedVerifiedMethod,
		}
	}

	for i := 11; i <= 15; i++ {
		id := fmt.Sprintf("w%d", i)
		r.records[id] = &domain.VerificationRecord{
			WorkerID: id,
			Verified: false,
		}
	}
}

func (r *MemoryRepository) GetByWorkerID(workerID string) (*domain.VerificationRecord, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	rec, ok := r.records[workerID]
	if !ok {
		return nil, fmt.Errorf("worker %s not found", workerID)
	}
	copy := *rec
	return &copy, nil
}

func (r *MemoryRepository) Save(record *domain.VerificationRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	copy := *record
	r.records[record.WorkerID] = &copy
	return nil
}
