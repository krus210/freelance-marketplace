package handler

import (
	"context"

	workerfacadev1 "github.com/sskorolev/freelance-marketplace/gen/worker-facade/v1"
	"github.com/sskorolev/freelance-marketplace/services/worker-facade/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type FacadeUseCase interface {
	GetWorker(ctx context.Context, workerID string) (*domain.Worker, error)
	GetWorkersBatch(ctx context.Context, workerIDs []string) ([]*domain.Worker, error)
	SearchBySkills(ctx context.Context, skills []string, limit int32) ([]*domain.Worker, error)
	GetWorkerWithRating(ctx context.Context, workerID string) (*domain.Worker, float64, int32, error)
	RejectOffer(workerID, taskID string) error
}

type FacadeHandler struct {
	workerfacadev1.UnimplementedWorkerFacadeServiceServer
	uc FacadeUseCase
}

func NewFacadeHandler(uc FacadeUseCase) *FacadeHandler {
	return &FacadeHandler{uc: uc}
}

func (h *FacadeHandler) GetWorker(ctx context.Context, req *workerfacadev1.GetWorkerRequest) (*workerfacadev1.GetWorkerResponse, error) {
	if req.GetWorkerId() == "" {
		return nil, status.Error(codes.InvalidArgument, "worker_id is required")
	}
	worker, err := h.uc.GetWorker(ctx, req.GetWorkerId())
	if err != nil {
		return nil, err
	}
	return &workerfacadev1.GetWorkerResponse{Worker: toProtoWorker(worker)}, nil
}

func (h *FacadeHandler) GetWorkersBatch(ctx context.Context, req *workerfacadev1.GetWorkersBatchRequest) (*workerfacadev1.GetWorkersBatchResponse, error) {
	if len(req.GetWorkerIds()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "worker_ids is required")
	}
	workers, err := h.uc.GetWorkersBatch(ctx, req.GetWorkerIds())
	if err != nil {
		return nil, err
	}
	protoWorkers := make([]*workerfacadev1.Worker, 0, len(workers))
	for _, w := range workers {
		protoWorkers = append(protoWorkers, toProtoWorker(w))
	}
	return &workerfacadev1.GetWorkersBatchResponse{Workers: protoWorkers}, nil
}

func (h *FacadeHandler) SearchBySkills(ctx context.Context, req *workerfacadev1.SearchBySkillsRequest) (*workerfacadev1.SearchBySkillsResponse, error) {
	if len(req.GetSkills()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "skills is required")
	}
	workers, err := h.uc.SearchBySkills(ctx, req.GetSkills(), req.GetLimit())
	if err != nil {
		return nil, err
	}
	protoWorkers := make([]*workerfacadev1.Worker, 0, len(workers))
	for _, w := range workers {
		protoWorkers = append(protoWorkers, toProtoWorker(w))
	}
	return &workerfacadev1.SearchBySkillsResponse{Workers: protoWorkers}, nil
}

func (h *FacadeHandler) GetWorkerWithRating(ctx context.Context, req *workerfacadev1.GetWorkerWithRatingRequest) (*workerfacadev1.GetWorkerWithRatingResponse, error) {
	if req.GetWorkerId() == "" {
		return nil, status.Error(codes.InvalidArgument, "worker_id is required")
	}
	worker, avgRating, reviewCount, err := h.uc.GetWorkerWithRating(ctx, req.GetWorkerId())
	if err != nil {
		return nil, err
	}
	return &workerfacadev1.GetWorkerWithRatingResponse{
		Worker:        toProtoWorker(worker),
		AverageRating: avgRating,
		ReviewCount:   reviewCount,
	}, nil
}

func (h *FacadeHandler) RejectOffer(ctx context.Context, req *workerfacadev1.RejectOfferRequest) (*workerfacadev1.RejectOfferResponse, error) {
	if req.GetWorkerId() == "" {
		return nil, status.Error(codes.InvalidArgument, "worker_id is required")
	}
	if req.GetTaskId() == "" {
		return nil, status.Error(codes.InvalidArgument, "task_id is required")
	}
	if err := h.uc.RejectOffer(req.GetWorkerId(), req.GetTaskId()); err != nil {
		return nil, status.Errorf(codes.Internal, "reject offer: %v", err)
	}
	return &workerfacadev1.RejectOfferResponse{Success: true}, nil
}

func toProtoWorker(w *domain.Worker) *workerfacadev1.Worker {
	items := make([]*workerfacadev1.PortfolioItem, 0, len(w.PortfolioItems))
	for _, item := range w.PortfolioItems {
		items = append(items, &workerfacadev1.PortfolioItem{
			Id:          item.ID,
			Title:       item.Title,
			Description: item.Description,
			SkillsUsed:  item.SkillsUsed,
		})
	}
	return &workerfacadev1.Worker{
		Id:             w.ID,
		Name:           w.Name,
		Skills:         w.Skills,
		CityId:         w.CityID,
		CityName:       w.CityName,
		RegionName:     w.RegionName,
		Timezone:       w.Timezone,
		Verified:       w.Verified,
		PortfolioItems: items,
	}
}
