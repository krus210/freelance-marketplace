package usecase

import (
	"github.com/sskorolev/freelance-marketplace/services/worker-profile/domain"
)

type ProfileRepository interface {
	GetByID(id string) (*domain.WorkerProfile, error)
	Update(profile *domain.WorkerProfile) error
	SearchByCity(city, region string) ([]domain.WorkerProfile, error)
}

type ProfileUseCase struct {
	repo ProfileRepository
}

func NewProfileUseCase(repo ProfileRepository) *ProfileUseCase {
	return &ProfileUseCase{repo: repo}
}

func (uc *ProfileUseCase) GetProfile(id string) (*domain.WorkerProfile, error) {
	return uc.repo.GetByID(id)
}

func (uc *ProfileUseCase) UpdateProfile(profile *domain.WorkerProfile) error {
	return uc.repo.Update(profile)
}

func (uc *ProfileUseCase) SearchByPersonalData(city, region string) ([]domain.WorkerProfile, error) {
	return uc.repo.SearchByCity(city, region)
}
