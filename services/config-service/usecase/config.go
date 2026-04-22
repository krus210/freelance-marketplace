package usecase

import (
	"github.com/sskorolev/freelance-marketplace/services/config-service/domain"
)

type ConfigRepository interface {
	GetFlag(name string) (*domain.FeatureFlag, error)
	IsEnabled(name string) (bool, error)
}

type ConfigUseCase struct {
	repo ConfigRepository
}

func NewConfigUseCase(repo ConfigRepository) *ConfigUseCase {
	return &ConfigUseCase{repo: repo}
}

func (uc *ConfigUseCase) GetFlag(name string) (*domain.FeatureFlag, error) {
	return uc.repo.GetFlag(name)
}

func (uc *ConfigUseCase) IsEnabled(name string) (bool, error) {
	return uc.repo.IsEnabled(name)
}
