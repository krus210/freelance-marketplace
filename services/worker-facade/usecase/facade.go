package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/sskorolev/freelance-marketplace/services/worker-facade/domain"
)

type EventPublisher interface {
	Publish(subject string, payload []byte) error
}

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

const natsSubjectOfferRejected = "task.offer.rejected"

type FacadeUseCase struct {
	profiles     ProfileProvider
	portfolios   PortfolioProvider
	verification VerificationProvider
	publisher    EventPublisher
}

func NewFacadeUseCase(profiles ProfileProvider, portfolios PortfolioProvider, verification VerificationProvider, publisher EventPublisher) *FacadeUseCase {
	return &FacadeUseCase{
		profiles:     profiles,
		portfolios:   portfolios,
		verification: verification,
		publisher:    publisher,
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

func (uc *FacadeUseCase) RejectOffer(workerID, taskID string) error {
	if workerID == "" {
		return fmt.Errorf("worker_id is required")
	}
	if taskID == "" {
		return fmt.Errorf("task_id is required")
	}
	payload, err := json.Marshal(domain.OfferRejectedEvent{TaskID: taskID, WorkerID: workerID})
	if err != nil {
		return err
	}
	return uc.publisher.Publish(natsSubjectOfferRejected, payload)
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
