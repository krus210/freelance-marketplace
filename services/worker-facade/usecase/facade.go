package usecase

import (
	"context"
	"encoding/json"
	"log"
	"strings"

	"github.com/sskorolev/freelance-marketplace/services/worker-facade/domain"
)

type ProfileProvider interface {
	GetProfile(ctx context.Context, workerID string) (*domain.WorkerProfile, error)
}

type PortfolioProvider interface {
	GetPortfolio(ctx context.Context, workerID string) ([]domain.PortfolioItem, error)
	SearchBySkills(ctx context.Context, skills []string, limit int32) ([]domain.PortfolioItem, error)
}

type VerificationProvider interface {
	GetStatus(ctx context.Context, workerID string) (bool, error)
}

type OutboxWriter interface {
	CreateWithEvent(subject string, payload []byte) error
}

type FacadeUseCase struct {
	profiles     ProfileProvider
	portfolios   PortfolioProvider
	verification VerificationProvider
	outbox       OutboxWriter
}

func NewFacadeUseCase(profiles ProfileProvider, portfolios PortfolioProvider, verification VerificationProvider, outbox OutboxWriter) *FacadeUseCase {
	return &FacadeUseCase{
		profiles:     profiles,
		portfolios:   portfolios,
		verification: verification,
		outbox:       outbox,
	}
}

func (uc *FacadeUseCase) getWorkerInternal(ctx context.Context, workerID string) (*domain.Worker, error) {
	profile, err := uc.profiles.GetProfile(ctx, workerID)
	if err != nil {
		return nil, err
	}

	items, err := uc.portfolios.GetPortfolio(ctx, workerID)
	if err != nil {
		return nil, err
	}

	verified, err := uc.verification.GetStatus(ctx, workerID)
	if err != nil {
		return nil, err
	}

	return &domain.Worker{
		ID:             profile.ID,
		Name:           profile.Name,
		Skills:         profile.Skills,
		CityID:         profile.CityID,
		CityName:       profile.CityName,
		RegionName:     profile.RegionName,
		Timezone:       profile.Timezone,
		Verified:       verified,
		PortfolioItems: items,
	}, nil
}

func (uc *FacadeUseCase) GetWorker(ctx context.Context, workerID string) (*domain.Worker, error) {
	return uc.getWorkerInternal(ctx, workerID)
}

func (uc *FacadeUseCase) GetWorkersBatch(ctx context.Context, workerIDs []string) ([]*domain.Worker, error) {
	var workers []*domain.Worker
	for _, id := range workerIDs {
		worker, err := uc.getWorkerInternal(ctx, id)
		if err != nil {
			log.Printf("warning: failed to get worker %s in batch: %v", id, err)
			continue
		}
		workers = append(workers, worker)
	}
	return workers, nil
}

func (uc *FacadeUseCase) SearchBySkills(ctx context.Context, skills []string, limit int32) ([]*domain.Worker, error) {
	items, err := uc.portfolios.SearchBySkills(ctx, skills, limit)
	if err != nil {
		return nil, err
	}

	workerIDSet := make(map[string]bool)
	for _, item := range items {
		workerIDSet[item.WorkerID] = true
	}

	var workers []*domain.Worker
	for workerID := range workerIDSet {
		worker, err := uc.getWorkerInternal(ctx, workerID)
		if err != nil {
			log.Printf("warning: failed to get worker %s during skill search: %v", workerID, err)
			continue
		}
		if hasMatchingSkill(worker.Skills, skills) {
			workers = append(workers, worker)
		}
	}

	if limit > 0 && int(limit) < len(workers) {
		workers = workers[:limit]
	}
	return workers, nil
}

func (uc *FacadeUseCase) GetWorkerWithRating(ctx context.Context, workerID string) (*domain.Worker, float64, int32, error) {
	worker, err := uc.getWorkerInternal(ctx, workerID)
	if err != nil {
		return nil, 0, 0, err
	}
	return worker, 0, 0, nil
}

const natsSubjectOfferRejected = "offer.rejected"

func (uc *FacadeUseCase) RejectOffer(taskID, workerID string) bool {
	payload, err := json.Marshal(struct {
		TaskID   string `json:"task_id"`
		WorkerID string `json:"worker_id"`
	}{
		TaskID:   taskID,
		WorkerID: workerID,
	})
	if err != nil {
		log.Printf("failed to marshal offer.rejected: %v", err)
		return false
	}

	if err := uc.outbox.CreateWithEvent(natsSubjectOfferRejected, payload); err != nil {
		log.Printf("failed to write offer.rejected outbox event: %v", err)
		return false
	}

	log.Printf("worker %s rejected offer for task %s", workerID, taskID)
	return true
}

func hasMatchingSkill(workerSkills, requestedSkills []string) bool {
	for _, ws := range workerSkills {
		for _, rs := range requestedSkills {
			if strings.EqualFold(ws, rs) {
				return true
			}
		}
	}
	return false
}
