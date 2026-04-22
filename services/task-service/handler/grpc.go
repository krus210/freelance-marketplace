package handler

import (
	"context"

	taskv1 "github.com/sskorolev/freelance-marketplace/gen/task/v1"
	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type TaskUseCase interface {
	CreateTask(description, clientID, city string) (string, error)
	GetTask(id string) (*domain.Task, error)
	ListTasks(clientID string) ([]domain.Task, error)
	RecordRejection(taskID, workerID string) (int32, string, error)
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

func (h *TaskHandler) RecordRejection(ctx context.Context, req *taskv1.RecordRejectionRequest) (*taskv1.RecordRejectionResponse, error) {
	count, taskStatus, err := h.uc.RecordRejection(req.GetTaskId(), req.GetWorkerId())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "record rejection: %v", err)
	}
	return &taskv1.RecordRejectionResponse{
		ReassignmentCount: count,
		Status:            taskStatus,
	}, nil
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
