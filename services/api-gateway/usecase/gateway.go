package usecase

import (
	"context"

	"github.com/sskorolev/freelance-marketplace/services/api-gateway/domain"
)

type TaskProvider interface {
	CreateTask(ctx context.Context, params domain.CreateTaskParams) (string, error)
	GetTask(ctx context.Context, taskID string) (*domain.Task, error)
	ListTasks(ctx context.Context, clientID string) ([]domain.Task, error)
	DeclineOffer(ctx context.Context, params domain.DeclineOfferParams) error
}

type GatewayUseCase struct {
	tasks TaskProvider
}

func NewGatewayUseCase(tasks TaskProvider) *GatewayUseCase {
	return &GatewayUseCase{tasks: tasks}
}

func (uc *GatewayUseCase) CreateTask(ctx context.Context, params domain.CreateTaskParams) (string, error) {
	return uc.tasks.CreateTask(ctx, params)
}

func (uc *GatewayUseCase) GetTask(ctx context.Context, taskID string) (*domain.Task, error) {
	return uc.tasks.GetTask(ctx, taskID)
}

func (uc *GatewayUseCase) ListTasks(ctx context.Context, clientID string) ([]domain.Task, error) {
	return uc.tasks.ListTasks(ctx, clientID)
}

func (uc *GatewayUseCase) DeclineOffer(ctx context.Context, params domain.DeclineOfferParams) error {
	return uc.tasks.DeclineOffer(ctx, params)
}
