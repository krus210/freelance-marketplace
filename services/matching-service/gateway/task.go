package gateway

import (
	"context"

	taskv1 "github.com/sskorolev/freelance-marketplace/gen/task/v1"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/usecase"
)

type TaskGateway struct {
	client taskv1.TaskServiceClient
}

func NewTaskGateway(client taskv1.TaskServiceClient) *TaskGateway {
	return &TaskGateway{client: client}
}

func (g *TaskGateway) GetTask(ctx context.Context, taskID string) (*usecase.TaskInfo, error) {
	resp, err := g.client.GetTask(ctx, &taskv1.GetTaskRequest{TaskId: taskID})
	if err != nil {
		return nil, err
	}
	t := resp.GetTask()
	return &usecase.TaskInfo{
		ID:                t.GetId(),
		ClientID:          t.GetClientId(),
		City:              t.GetCity(),
		ReassignmentCount: t.GetReassignmentCount(),
	}, nil
}

func (g *TaskGateway) IncrementReassignmentCount(ctx context.Context, taskID string) (int32, error) {
	resp, err := g.client.IncrementReassignmentCount(ctx, &taskv1.IncrementReassignmentCountRequest{TaskId: taskID})
	if err != nil {
		return 0, err
	}
	return resp.GetReassignmentCount(), nil
}

func (g *TaskGateway) MarkFailed(ctx context.Context, taskID string) error {
	_, err := g.client.MarkFailed(ctx, &taskv1.MarkFailedRequest{TaskId: taskID})
	return err
}
