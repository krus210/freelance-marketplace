package usecase

import "github.com/sskorolev/freelance-marketplace/services/portfolio-service/domain"

type PortfolioRepository interface {
	GetByWorkerID(workerID string) ([]domain.PortfolioItem, error)
	SearchBySkills(skills []string, limit int) ([]domain.PortfolioItem, error)
	GetCompletedTasks(workerID string) ([]domain.PortfolioItem, error)
}

type PortfolioUseCase struct {
	repo PortfolioRepository
}

func NewPortfolioUseCase(repo PortfolioRepository) *PortfolioUseCase {
	return &PortfolioUseCase{repo: repo}
}

const defaultSearchLimit = 50

func (uc *PortfolioUseCase) GetPortfolio(workerID string) ([]domain.PortfolioItem, error) {
	return uc.repo.GetByWorkerID(workerID)
}

func (uc *PortfolioUseCase) SearchBySkills(skills []string, limit int) ([]domain.PortfolioItem, error) {
	if limit <= 0 {
		limit = defaultSearchLimit
	}
	return uc.repo.SearchBySkills(skills, limit)
}

func (uc *PortfolioUseCase) GetCompletedTasks(workerID string) ([]domain.PortfolioItem, int, error) {
	items, err := uc.repo.GetCompletedTasks(workerID)
	if err != nil {
		return nil, 0, err
	}
	return items, len(items), nil
}
