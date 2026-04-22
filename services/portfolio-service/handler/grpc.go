package handler

import (
	"context"

	portfoliov1 "github.com/sskorolev/freelance-marketplace/gen/portfolio/v1"
	"github.com/sskorolev/freelance-marketplace/services/portfolio-service/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type PortfolioUseCase interface {
	GetPortfolio(workerID string) ([]domain.PortfolioItem, error)
	SearchBySkills(skills []string, limit int) ([]domain.PortfolioItem, error)
	GetCompletedTasks(workerID string) ([]domain.PortfolioItem, int, error)
}

type PortfolioHandler struct {
	portfoliov1.UnimplementedPortfolioServiceServer
	uc PortfolioUseCase
}

func NewPortfolioHandler(uc PortfolioUseCase) *PortfolioHandler {
	return &PortfolioHandler{uc: uc}
}

func (h *PortfolioHandler) GetPortfolio(_ context.Context, req *portfoliov1.GetPortfolioRequest) (*portfoliov1.GetPortfolioResponse, error) {
	items, err := h.uc.GetPortfolio(req.GetWorkerId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "get portfolio: %v", err)
	}
	if len(items) == 0 {
		return nil, status.Errorf(codes.NotFound, "no portfolio items for worker %s", req.GetWorkerId())
	}
	return &portfoliov1.GetPortfolioResponse{Items: toProtoItems(items)}, nil
}

func (h *PortfolioHandler) SearchBySkills(_ context.Context, req *portfoliov1.SearchBySkillsRequest) (*portfoliov1.SearchBySkillsResponse, error) {
	items, err := h.uc.SearchBySkills(req.GetSkills(), int(req.GetLimit()))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "search by skills: %v", err)
	}
	return &portfoliov1.SearchBySkillsResponse{Items: toProtoItems(items)}, nil
}

func (h *PortfolioHandler) GetCompletedTasks(_ context.Context, req *portfoliov1.GetCompletedTasksRequest) (*portfoliov1.GetCompletedTasksResponse, error) {
	items, total, err := h.uc.GetCompletedTasks(req.GetWorkerId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "get completed tasks: %v", err)
	}
	return &portfoliov1.GetCompletedTasksResponse{
		Items:      toProtoItems(items),
		TotalCount: int32(total),
	}, nil
}

func toProtoItems(items []domain.PortfolioItem) []*portfoliov1.PortfolioItem {
	out := make([]*portfoliov1.PortfolioItem, 0, len(items))
	for _, item := range items {
		out = append(out, &portfoliov1.PortfolioItem{
			Id:          item.ID,
			WorkerId:    item.WorkerID,
			Title:       item.Title,
			Description: item.Description,
			SkillsUsed:  item.SkillsUsed,
			CompletedAt: item.CompletedAt,
		})
	}
	return out
}
