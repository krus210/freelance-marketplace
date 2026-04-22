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

func (g *TaskGateway) RecordRejection(ctx context.Context, taskID, workerID string) (int32, string, error) {
	resp, err := g.client.RecordRejection(ctx, &taskv1.RecordRejectionRequest{
		TaskId:   taskID,
		WorkerId: workerID,
	})
	if err != nil {
		return 0, "", err
	}
	return resp.GetReassignmentCount(), resp.GetStatus(), nil
}
