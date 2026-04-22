package gateway

import (
	"context"

	portfoliov1 "github.com/sskorolev/freelance-marketplace/gen/portfolio/v1"
	"github.com/sskorolev/freelance-marketplace/services/worker-facade/domain"
)

type PortfolioGateway struct {
	client portfoliov1.PortfolioServiceClient
}

func NewPortfolioGateway(client portfoliov1.PortfolioServiceClient) *PortfolioGateway {
	return &PortfolioGateway{client: client}
}

func (g *PortfolioGateway) GetPortfolio(ctx context.Context, workerID string) ([]domain.PortfolioItem, error) {
	resp, err := g.client.GetPortfolio(ctx, &portfoliov1.GetPortfolioRequest{WorkerId: workerID})
	if err != nil {
		return nil, err
	}
	return toPortfolioItems(resp.GetItems()), nil
}

func (g *PortfolioGateway) SearchBySkills(ctx context.Context, skills []string, limit int32) ([]domain.PortfolioItem, error) {
	resp, err := g.client.SearchBySkills(ctx, &portfoliov1.SearchBySkillsRequest{
		Skills: skills,
		Limit:  limit,
	})
	if err != nil {
		return nil, err
	}
	return toPortfolioItems(resp.GetItems()), nil
}

func toPortfolioItems(items []*portfoliov1.PortfolioItem) []domain.PortfolioItem {
	result := make([]domain.PortfolioItem, 0, len(items))
	for _, item := range items {
		result = append(result, domain.PortfolioItem{
			ID:          item.GetId(),
			WorkerID:    item.GetWorkerId(),
			Title:       item.GetTitle(),
			Description: item.GetDescription(),
			SkillsUsed:  item.GetSkillsUsed(),
		})
	}
	return result
}
