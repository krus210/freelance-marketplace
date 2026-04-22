package handler

import (
	"context"

	skillanalyzerv1 "github.com/sskorolev/freelance-marketplace/gen/skill-analyzer/v1"
	"github.com/sskorolev/freelance-marketplace/services/skill-analyzer/domain"
)

type AnalyzerUseCase interface {
	AnalyzeText(text string) domain.AnalysisResult
}

type SkillAnalyzerHandler struct {
	skillanalyzerv1.UnimplementedSkillAnalyzerServiceServer
	uc AnalyzerUseCase
}

func NewSkillAnalyzerHandler(uc AnalyzerUseCase) *SkillAnalyzerHandler {
	return &SkillAnalyzerHandler{uc: uc}
}

func (h *SkillAnalyzerHandler) AnalyzeText(_ context.Context, req *skillanalyzerv1.AnalyzeTextRequest) (*skillanalyzerv1.AnalyzeTextResponse, error) {
	result := h.uc.AnalyzeText(req.GetText())

	return &skillanalyzerv1.AnalyzeTextResponse{
		Requirements: result.Requirements,
		Level:        result.Level,
		Urgency:      result.Urgency,
		Category:     result.Category,
		GenderPref:   result.GenderPref,
		City:         result.City,
	}, nil
}
