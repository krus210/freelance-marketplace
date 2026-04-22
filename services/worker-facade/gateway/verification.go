package gateway

import (
	"context"

	verificationv1 "github.com/sskorolev/freelance-marketplace/gen/verification/v1"
)

type VerificationGateway struct {
	client verificationv1.VerificationServiceClient
}

func NewVerificationGateway(client verificationv1.VerificationServiceClient) *VerificationGateway {
	return &VerificationGateway{client: client}
}

func (g *VerificationGateway) GetStatus(ctx context.Context, workerID string) (bool, error) {
	resp, err := g.client.GetVerificationStatus(ctx, &verificationv1.GetVerificationStatusRequest{WorkerId: workerID})
	if err != nil {
		return false, err
	}
	return resp.GetVerified(), nil
}
