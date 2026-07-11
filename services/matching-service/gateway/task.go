package gateway

import (
	"context"

	taskv1 "github.com/sskorolev/freelance-marketplace/gen/task/v1"
)

type TaskGateway struct {
	client taskv1.TaskServiceClient
}

func NewTaskGateway(client taskv1.TaskServiceClient) *TaskGateway {
	return &TaskGateway{client: client}
}

func (g *TaskGateway) IncrementReassignment(ctx context.Context, taskID string) (int32, error) {
	resp, err := g.client.IncrementReassignment(ctx, &taskv1.IncrementReassignmentRequest{TaskId: taskID})
	if err != nil {
		return 0, err
	}
	return resp.GetReassignmentCount(), nil
}

func (g *TaskGateway) FailTask(ctx context.Context, taskID string) error {
	_, err := g.client.FailTask(ctx, &taskv1.FailTaskRequest{TaskId: taskID})
	return err
}
