package gateway

import (
	"context"

	workerfacadev1 "github.com/sskorolev/freelance-marketplace/gen/worker-facade/v1"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

type WorkerFacadeGateway struct {
	client workerfacadev1.WorkerFacadeServiceClient
}

func NewWorkerFacadeGateway(client workerfacadev1.WorkerFacadeServiceClient) *WorkerFacadeGateway {
	return &WorkerFacadeGateway{client: client}
}

func (g *WorkerFacadeGateway) SearchBySkills(ctx context.Context, skills []string, limit int) ([]domain.WorkerInfo, error) {
	resp, err := g.client.SearchBySkills(ctx, &workerfacadev1.SearchBySkillsRequest{
		Skills: skills,
		Limit:  int32(limit),
	})
	if err != nil {
		return nil, err
	}
	workers := make([]domain.WorkerInfo, 0, len(resp.GetWorkers()))
	for _, w := range resp.GetWorkers() {
		workers = append(workers, domain.WorkerInfo{
			ID:     w.GetId(),
			Name:   w.GetName(),
			City:   w.GetCityName(),
			Skills: w.GetSkills(),
		})
	}
	return workers, nil
}
