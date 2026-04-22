package usecase

import (
	"time"

	"github.com/sskorolev/freelance-marketplace/services/verification-service/domain"
)

type VerificationRepository interface {
	GetByWorkerID(workerID string) (*domain.VerificationRecord, error)
	Save(record *domain.VerificationRecord) error
}

type VerificationUseCase struct {
	repo VerificationRepository
}

func NewVerificationUseCase(repo VerificationRepository) *VerificationUseCase {
	return &VerificationUseCase{repo: repo}
}

func (uc *VerificationUseCase) GetStatus(workerID string) (*domain.VerificationRecord, error) {
	return uc.repo.GetByWorkerID(workerID)
}

func (uc *VerificationUseCase) Verify(workerID, docType, docID string) (*domain.VerificationRecord, error) {
	rec, err := uc.repo.GetByWorkerID(workerID)
	if err != nil {

		rec = &domain.VerificationRecord{WorkerID: workerID}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	rec.Verify(docType, now)

	if err := uc.repo.Save(rec); err != nil {
		return nil, err
	}
	return rec, nil
}
