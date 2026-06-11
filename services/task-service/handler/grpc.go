package handler

import (
	"context"
	"errors"

	taskv1 "github.com/sskorolev/freelance-marketplace/gen/task/v1"
	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
	"github.com/sskorolev/freelance-marketplace/services/task-service/usecase"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type TaskUseCase interface {
	CreateTask(description, clientID, city, cityID string) (string, error)
	GetTask(id string) (*domain.Task, error)
	ListTasks(clientID string) ([]domain.Task, error)
	DeclineOffer(taskID, workerID, reason string) (bool, error)
	HandleMatchFound(taskID, workerID string) error
	HandleMatchExhausted(taskID string) error
}

type TaskHandler struct {
	taskv1.UnimplementedTaskServiceServer
	uc TaskUseCase
}

func NewTaskHandler(uc TaskUseCase) *TaskHandler {
	return &TaskHandler{uc: uc}
}

func (h *TaskHandler) CreateTask(ctx context.Context, req *taskv1.CreateTaskRequest) (*taskv1.CreateTaskResponse, error) {
	taskID, err := h.uc.CreateTask(req.GetDescription(), req.GetClientId(), req.GetCity(), req.GetCityId())
	if err != nil {
		if errors.Is(err, domain.ErrInvalidInput) {
			return nil, status.Errorf(codes.InvalidArgument, "create task: %v", err)
		}
		return nil, status.Errorf(codes.Internal, "create task: %v", err)
	}
	return &taskv1.CreateTaskResponse{TaskId: taskID}, nil
}

func (h *TaskHandler) GetTask(ctx context.Context, req *taskv1.GetTaskRequest) (*taskv1.GetTaskResponse, error) {
	task, err := h.uc.GetTask(req.GetTaskId())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "task %s not found", req.GetTaskId())
	}
	return &taskv1.GetTaskResponse{Task: domainToProto(task)}, nil
}

func (h *TaskHandler) ListTasks(ctx context.Context, req *taskv1.ListTasksRequest) (*taskv1.ListTasksResponse, error) {
	tasks, err := h.uc.ListTasks(req.GetClientId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "list tasks: %v", err)
	}

	protoTasks := make([]*taskv1.Task, 0, len(tasks))
	for i := range tasks {
		protoTasks = append(protoTasks, domainToProto(&tasks[i]))
	}
	return &taskv1.ListTasksResponse{Tasks: protoTasks}, nil
}

func (h *TaskHandler) DeclineOffer(ctx context.Context, req *taskv1.DeclineOfferRequest) (*taskv1.DeclineOfferResponse, error) {
	if req.GetTaskId() == "" || req.GetWorkerId() == "" {
		return nil, status.Error(codes.InvalidArgument, "task_id and worker_id are required")
	}
	ok, err := h.uc.DeclineOffer(req.GetTaskId(), req.GetWorkerId(), req.GetReason())
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			return nil, status.Error(codes.NotFound, err.Error())
		case errors.Is(err, usecase.ErrWrongWorker):
			return nil, status.Error(codes.PermissionDenied, err.Error())
		case errors.Is(err, usecase.ErrTerminalTask):
			return nil, status.Error(codes.FailedPrecondition, err.Error())
		default:
			return nil, status.Error(codes.Internal, err.Error())
		}
	}
	return &taskv1.DeclineOfferResponse{Ok: ok}, nil
}

func domainToProto(t *domain.Task) *taskv1.Task {
	return &taskv1.Task{
		Id:                t.ID,
		Description:       t.Description,
		ClientId:          t.ClientID,
		City:              t.City,
		CityId:            t.CityID,
		Status:            t.Status,
		AssignedWorkerId:  t.AssignedWorkerID,
		ReassignmentCount: t.ReassignmentCount,
	}
}
