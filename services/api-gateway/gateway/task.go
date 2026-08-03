package gateway

import (
	"context"

	taskv1 "github.com/sskorolev/freelance-marketplace/gen/task/v1"
	"github.com/sskorolev/freelance-marketplace/services/api-gateway/domain"
)

type TaskGateway struct {
	client taskv1.TaskServiceClient
}

func NewTaskGateway(client taskv1.TaskServiceClient) *TaskGateway {
	return &TaskGateway{client: client}
}

func (g *TaskGateway) CreateTask(ctx context.Context, params domain.CreateTaskParams) (string, error) {
	resp, err := g.client.CreateTask(ctx, &taskv1.CreateTaskRequest{
		Description: params.Description,
		ClientId:    params.ClientID,
		City:        params.City,
	})
	if err != nil {
		return "", err
	}
	return resp.GetTaskId(), nil
}

func (g *TaskGateway) GetTask(ctx context.Context, taskID string) (*domain.Task, error) {
	resp, err := g.client.GetTask(ctx, &taskv1.GetTaskRequest{TaskId: taskID})
	if err != nil {
		return nil, err
	}
	t := resp.GetTask()
	return &domain.Task{
		ID:               t.GetId(),
		Description:      t.GetDescription(),
		Status:           t.GetStatus(),
		AssignedWorkerID: t.GetAssignedWorkerId(),
		ReassignmentCount: t.GetReassignmentCount(),
	}, nil
}

func (g *TaskGateway) ListTasks(ctx context.Context, clientID string) ([]domain.Task, error) {
	resp, err := g.client.ListTasks(ctx, &taskv1.ListTasksRequest{ClientId: clientID})
	if err != nil {
		return nil, err
	}
	tasks := make([]domain.Task, 0, len(resp.GetTasks()))
	for _, t := range resp.GetTasks() {
		tasks = append(tasks, domain.Task{
			ID:               t.GetId(),
			Description:      t.GetDescription(),
			Status:           t.GetStatus(),
			AssignedWorkerID: t.GetAssignedWorkerId(),
			ReassignmentCount: t.GetReassignmentCount(),
		})
	}
	return tasks, nil
}

func (g *TaskGateway) RejectTaskOffer(ctx context.Context, params domain.RejectTaskOfferParams) (*domain.Task, error) {
	resp, err := g.client.RejectTaskOffer(ctx, &taskv1.RejectTaskOfferRequest{
		TaskId:   params.TaskID,
		WorkerId: params.WorkerID,
	})
	if err != nil {
		return nil, err
	}
	t := resp.GetTask()
	return &domain.Task{
		ID:                t.GetId(),
		Description:       t.GetDescription(),
		Status:            t.GetStatus(),
		AssignedWorkerID:  t.GetAssignedWorkerId(),
		ReassignmentCount: t.GetReassignmentCount(),
	}, nil
}
