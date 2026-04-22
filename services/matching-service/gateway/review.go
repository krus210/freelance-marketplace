package gateway

import (
	"context"

	reviewv1 "github.com/sskorolev/freelance-marketplace/gen/review/v1"
)

type ReviewGateway struct {
	client reviewv1.ReviewServiceClient
}

func NewReviewGateway(client reviewv1.ReviewServiceClient) *ReviewGateway {
	return &ReviewGateway{client: client}
}

func (g *ReviewGateway) GetAverageRating(ctx context.Context, workerID string) (float64, error) {
	resp, err := g.client.GetAverageRating(ctx, &reviewv1.GetAverageRatingRequest{WorkerId: workerID})
	if err != nil {
		return 0, err
	}
	return resp.GetAverageRating(), nil
}
