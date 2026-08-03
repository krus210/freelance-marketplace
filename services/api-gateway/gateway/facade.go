package gateway

import (
	"context"

	workerfacadev1 "github.com/sskorolev/freelance-marketplace/gen/worker-facade/v1"
)

type FacadeGateway struct {
	client workerfacadev1.WorkerFacadeServiceClient
}

func NewFacadeGateway(client workerfacadev1.WorkerFacadeServiceClient) *FacadeGateway {
	return &FacadeGateway{client: client}
}

func (g *FacadeGateway) RejectOffer(ctx context.Context, taskID, workerID string) (bool, error) {
	resp, err := g.client.RejectOffer(ctx, &workerfacadev1.RejectOfferRequest{
		TaskId:   taskID,
		WorkerId: workerID,
	})
	if err != nil {
		return false, err
	}
	return resp.GetSuccess(), nil
}
