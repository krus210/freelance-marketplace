package gateway

import (
	"context"

	skillanalyzerv1 "github.com/sskorolev/freelance-marketplace/gen/skill-analyzer/v1"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

type SkillAnalyzerGateway struct {
	client skillanalyzerv1.SkillAnalyzerServiceClient
}

func NewSkillAnalyzerGateway(client skillanalyzerv1.SkillAnalyzerServiceClient) *SkillAnalyzerGateway {
	return &SkillAnalyzerGateway{client: client}
}

func (g *SkillAnalyzerGateway) AnalyzeText(ctx context.Context, text string) (domain.AnalysisResult, error) {
	resp, err := g.client.AnalyzeText(ctx, &skillanalyzerv1.AnalyzeTextRequest{Text: text})
	if err != nil {
		return domain.AnalysisResult{}, err
	}
	return domain.AnalysisResult{
		Requirements: resp.GetRequirements(),
		Level:        resp.GetLevel(),
		Urgency:      resp.GetUrgency(),
		Category:     resp.GetCategory(),
		GenderPref:   resp.GetGenderPref(),
		City:         resp.GetCity(),
	}, nil
}
