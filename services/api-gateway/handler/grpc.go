package handler

import (
	"context"
	"encoding/json"

	gatewayv1 "github.com/sskorolev/freelance-marketplace/gen/api-gateway/v1"
	"github.com/sskorolev/freelance-marketplace/services/api-gateway/domain"
	"github.com/nats-io/nats.go"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const natsSubjectOfferDeclined = "offer.declined"

type offerDeclinedPayload struct {
	TaskID   string `json:"task_id"`
	WorkerID string `json:"worker_id"`
}

type GatewayUseCase interface {
	CreateTask(ctx context.Context, params domain.CreateTaskParams) (string, error)
	GetTask(ctx context.Context, taskID string) (*domain.Task, error)
	ListTasks(ctx context.Context, clientID string) ([]domain.Task, error)
}

type GatewayGRPCHandler struct {
	gatewayv1.UnimplementedGatewayServiceServer
	uc GatewayUseCase
	nc *nats.Conn
}

func NewGatewayGRPCHandler(uc GatewayUseCase, nc *nats.Conn) *GatewayGRPCHandler {
	return &GatewayGRPCHandler{uc: uc, nc: nc}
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

func (h *GatewayGRPCHandler) DeclineOffer(ctx context.Context, req *gatewayv1.DeclineOfferRequest) (*gatewayv1.DeclineOfferResponse, error) {
	if req.GetTaskId() == "" || req.GetWorkerId() == "" {
		return nil, status.Error(codes.InvalidArgument, "task_id and worker_id are required")
	}
	if h.nc == nil {
		return nil, status.Error(codes.Unavailable, "messaging unavailable")
	}
	payload, err := json.Marshal(offerDeclinedPayload{TaskID: req.GetTaskId(), WorkerID: req.GetWorkerId()})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "marshal: %v", err)
	}
	if err := h.nc.Publish(natsSubjectOfferDeclined, payload); err != nil {
		return nil, status.Errorf(codes.Internal, "publish: %v", err)
	}
	return &gatewayv1.DeclineOfferResponse{Success: true}, nil
}
