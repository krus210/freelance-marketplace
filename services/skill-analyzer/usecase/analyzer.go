package usecase

import "github.com/sskorolev/freelance-marketplace/services/skill-analyzer/domain"

type AnalyzerUseCase struct{}

func NewAnalyzerUseCase() *AnalyzerUseCase {
	return &AnalyzerUseCase{}
}

func (uc *AnalyzerUseCase) AnalyzeText(text string) domain.AnalysisResult {
	return domain.AnalyzeText(text)
}
