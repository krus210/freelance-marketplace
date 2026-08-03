package gateway

import (
	"context"

	taskv1 "github.com/sskorolev/freelance-marketplace/gen/task/v1"
)

type TaskServiceGateway struct {
	client taskv1.TaskServiceClient
}

func NewTaskServiceGateway(client taskv1.TaskServiceClient) *TaskServiceGateway {
	return &TaskServiceGateway{client: client}
}

func (g *TaskServiceGateway) RecordRejection(ctx context.Context, taskID string) (count int32, limitReached bool, err error) {
	resp, err := g.client.RecordRejection(ctx, &taskv1.RecordRejectionRequest{TaskId: taskID})
	if err != nil {
		return 0, false, err
	}
	return resp.GetReassignmentCount(), resp.GetLimitReached(), nil
}
