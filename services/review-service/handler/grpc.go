package handler

import (
	"context"

	reviewv1 "github.com/sskorolev/freelance-marketplace/gen/review/v1"
	"github.com/sskorolev/freelance-marketplace/services/review-service/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ReviewUseCase interface {
	GetReviews(workerID string) ([]domain.Review, error)
	GetAverageRating(workerID string) (domain.AverageRating, error)
	GetReviewsWithAuthorInfo(workerID string) ([]domain.Review, error)
}

type ReviewHandler struct {
	reviewv1.UnimplementedReviewServiceServer
	uc ReviewUseCase
}

func NewReviewHandler(uc ReviewUseCase) *ReviewHandler {
	return &ReviewHandler{uc: uc}
}

func (h *ReviewHandler) GetReviews(_ context.Context, req *reviewv1.GetReviewsRequest) (*reviewv1.GetReviewsResponse, error) {
	if req.GetWorkerId() == "" {
		return nil, status.Error(codes.InvalidArgument, "worker_id is required")
	}

	reviews, err := h.uc.GetReviews(req.GetWorkerId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get reviews: %v", err)
	}

	return &reviewv1.GetReviewsResponse{Reviews: toProtoReviews(reviews)}, nil
}

func (h *ReviewHandler) GetAverageRating(_ context.Context, req *reviewv1.GetAverageRatingRequest) (*reviewv1.GetAverageRatingResponse, error) {
	if req.GetWorkerId() == "" {
		return nil, status.Error(codes.InvalidArgument, "worker_id is required")
	}

	avg, err := h.uc.GetAverageRating(req.GetWorkerId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get average rating: %v", err)
	}

	return &reviewv1.GetAverageRatingResponse{
		WorkerId:      avg.WorkerID,
		AverageRating: avg.Average,
		ReviewCount:   avg.Count,
	}, nil
}

func (h *ReviewHandler) GetReviewsWithAuthorInfo(_ context.Context, req *reviewv1.GetReviewsWithAuthorInfoRequest) (*reviewv1.GetReviewsWithAuthorInfoResponse, error) {
	if req.GetWorkerId() == "" {
		return nil, status.Error(codes.InvalidArgument, "worker_id is required")
	}

	reviews, err := h.uc.GetReviewsWithAuthorInfo(req.GetWorkerId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to get reviews: %v", err)
	}

	return &reviewv1.GetReviewsWithAuthorInfoResponse{Reviews: toProtoReviews(reviews)}, nil
}

func toProtoReviews(reviews []domain.Review) []*reviewv1.Review {
	out := make([]*reviewv1.Review, len(reviews))
	for i, r := range reviews {
		out[i] = &reviewv1.Review{
			Id:         r.ID,
			WorkerId:   r.WorkerID,
			AuthorId:   r.AuthorID,
			AuthorName: r.AuthorName,
			Rating:     r.Rating,
			Comment:    r.Comment,
			CreatedAt:  r.CreatedAt,
		}
	}
	return out
}
