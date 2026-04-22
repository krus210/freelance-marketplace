package usecase

import (
	"github.com/sskorolev/freelance-marketplace/services/review-service/domain"
)

type ReviewRepository interface {
	GetByWorkerID(workerID string) ([]domain.Review, error)
}

type ReviewUseCase struct {
	repo ReviewRepository
}

func NewReviewUseCase(repo ReviewRepository) *ReviewUseCase {
	return &ReviewUseCase{repo: repo}
}

func (uc *ReviewUseCase) GetReviews(workerID string) ([]domain.Review, error) {
	return uc.repo.GetByWorkerID(workerID)
}

func (uc *ReviewUseCase) GetAverageRating(workerID string) (domain.AverageRating, error) {
	reviews, err := uc.repo.GetByWorkerID(workerID)
	if err != nil {
		return domain.AverageRating{}, err
	}

	if len(reviews) == 0 {
		return domain.AverageRating{
			WorkerID: workerID,
			Average:  0,
			Count:    0,
		}, nil
	}

	var sum int32
	for _, r := range reviews {
		sum += r.Rating
	}

	return domain.AverageRating{
		WorkerID: workerID,
		Average:  float64(sum) / float64(len(reviews)),
		Count:    int32(len(reviews)),
	}, nil
}

func (uc *ReviewUseCase) GetReviewsWithAuthorInfo(workerID string) ([]domain.Review, error) {
	return uc.repo.GetByWorkerID(workerID)
}
