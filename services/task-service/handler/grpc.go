package handler

import (
	"context"
	"errors"

	taskv1 "github.com/sskorolev/freelance-marketplace/gen/task/v1"
	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type TaskUseCase interface {
	CreateTask(description, clientID, city string) (string, error)
	GetTask(id string) (*domain.Task, error)
	ListTasks(clientID string) ([]domain.Task, error)
	RejectAssignment(taskID, workerID, reason string) (*domain.Task, error)
	MarkFailed(taskID, reason string) (*domain.Task, error)
}

type TaskHandler struct {
	taskv1.UnimplementedTaskServiceServer
	uc TaskUseCase
}

func NewTaskHandler(uc TaskUseCase) *TaskHandler {
	return &TaskHandler{uc: uc}
}

func (h *TaskHandler) CreateTask(ctx context.Context, req *taskv1.CreateTaskRequest) (*taskv1.CreateTaskResponse, error) {
	taskID, err := h.uc.CreateTask(req.GetDescription(), req.GetClientId(), req.GetCity())
	if err != nil {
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

func (h *TaskHandler) RejectAssignment(ctx context.Context, req *taskv1.RejectAssignmentRequest) (*taskv1.RejectAssignmentResponse, error) {
	task, err := h.uc.RejectAssignment(req.GetTaskId(), req.GetWorkerId(), req.GetReason())
	if err != nil {
		var invalid *domain.ErrInvalidStatus
		if errors.As(err, &invalid) {
			return nil, status.Errorf(codes.FailedPrecondition, "reject: %v", err)
		}
		return nil, status.Errorf(codes.Internal, "reject: %v", err)
	}
	return &taskv1.RejectAssignmentResponse{
		Accepted:          true,
		ReassignmentCount: task.ReassignmentCount,
	}, nil
}

func (h *TaskHandler) MarkFailed(ctx context.Context, req *taskv1.MarkFailedRequest) (*taskv1.MarkFailedResponse, error) {
	task, err := h.uc.MarkFailed(req.GetTaskId(), req.GetReason())
	if err != nil {
		var invalid *domain.ErrInvalidStatus
		if errors.As(err, &invalid) {
			return nil, status.Errorf(codes.FailedPrecondition, "mark failed: %v", err)
		}
		return nil, status.Errorf(codes.Internal, "mark failed: %v", err)
	}
	return &taskv1.MarkFailedResponse{Success: task != nil}, nil
}

func domainToProto(t *domain.Task) *taskv1.Task {
	return &taskv1.Task{
		Id:                t.ID,
		Description:       t.Description,
		ClientId:          t.ClientID,
		City:              t.City,
		Status:            t.Status,
		AssignedWorkerId:  t.AssignedWorkerID,
		ReassignmentCount: t.ReassignmentCount,
	}
}
