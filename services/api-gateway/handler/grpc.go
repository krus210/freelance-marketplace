package handler

import (
	"context"

	gatewayv1 "github.com/sskorolev/freelance-marketplace/gen/api-gateway/v1"
	"github.com/sskorolev/freelance-marketplace/services/api-gateway/domain"
)

type GatewayUseCase interface {
	CreateTask(ctx context.Context, params domain.CreateTaskParams) (string, error)
	GetTask(ctx context.Context, taskID string) (*domain.Task, error)
	ListTasks(ctx context.Context, clientID string) ([]domain.Task, error)
	RejectTaskOffer(ctx context.Context, params domain.RejectTaskOfferParams) (*domain.Task, error)
}

type GatewayGRPCHandler struct {
	gatewayv1.UnimplementedGatewayServiceServer
	uc GatewayUseCase
}

func NewGatewayGRPCHandler(uc GatewayUseCase) *GatewayGRPCHandler {
	return &GatewayGRPCHandler{uc: uc}
}

func (h *GatewayGRPCHandler) CreateTask(ctx context.Context, req *gatewayv1.CreateTaskRequest) (*gatewayv1.CreateTaskResponse, error) {
	taskID, err := h.uc.CreateTask(ctx, domain.CreateTaskParams{
		Description: req.GetDescription(),
		ClientID:    req.GetClientId(),
		City:        req.GetCity(),
	})
	if err != nil {
		return nil, err
	}
	return &gatewayv1.CreateTaskResponse{TaskId: taskID}, nil
}

func (h *GatewayGRPCHandler) GetTask(ctx context.Context, req *gatewayv1.GetTaskRequest) (*gatewayv1.GetTaskResponse, error) {
	task, err := h.uc.GetTask(ctx, req.GetTaskId())
	if err != nil {
		return nil, err
	}
	return &gatewayv1.GetTaskResponse{
		TaskId:           task.ID,
		Description:      task.Description,
		Status:           task.Status,
		AssignedWorkerId: task.AssignedWorkerID,
	}, nil
}

func (h *GatewayGRPCHandler) ListTasks(ctx context.Context, req *gatewayv1.ListTasksRequest) (*gatewayv1.ListTasksResponse, error) {
	tasks, err := h.uc.ListTasks(ctx, req.GetClientId())
	if err != nil {
		return nil, err
	}
	protoTasks := make([]*gatewayv1.Task, 0, len(tasks))
	for _, t := range tasks {
		protoTasks = append(protoTasks, &gatewayv1.Task{
			Id:               t.ID,
			Description:      t.Description,
			Status:           t.Status,
			AssignedWorkerId: t.AssignedWorkerID,
		})
	}
	return &gatewayv1.ListTasksResponse{Tasks: protoTasks}, nil
}

func (h *GatewayGRPCHandler) RejectTaskOffer(ctx context.Context, req *gatewayv1.RejectTaskOfferRequest) (*gatewayv1.RejectTaskOfferResponse, error) {
	task, err := h.uc.RejectTaskOffer(ctx, domain.RejectTaskOfferParams{
		TaskID:   req.GetTaskId(),
		WorkerID: req.GetWorkerId(),
	})
	if err != nil {
		return nil, err
	}
	return &gatewayv1.RejectTaskOfferResponse{
		Success: true,
		Task: &gatewayv1.Task{
			Id:               task.ID,
			Description:      task.Description,
			Status:           task.Status,
			AssignedWorkerId: task.AssignedWorkerID,
		},
	}, nil
}
