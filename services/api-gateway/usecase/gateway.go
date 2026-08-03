package usecase

import (
	"context"

	"github.com/sskorolev/freelance-marketplace/services/api-gateway/domain"
)

type TaskProvider interface {
	CreateTask(ctx context.Context, params domain.CreateTaskParams) (string, error)
	GetTask(ctx context.Context, taskID string) (*domain.Task, error)
	ListTasks(ctx context.Context, clientID string) ([]domain.Task, error)
}

type FacadeProvider interface {
	RejectOffer(ctx context.Context, taskID, workerID string) (bool, error)
}

type GatewayUseCase struct {
	tasks  TaskProvider
	facade FacadeProvider
}

func NewGatewayUseCase(tasks TaskProvider, facade FacadeProvider) *GatewayUseCase {
	return &GatewayUseCase{tasks: tasks, facade: facade}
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

func (uc *GatewayUseCase) RejectOffer(ctx context.Context, taskID, workerID string) (bool, error) {
	return uc.facade.RejectOffer(ctx, taskID, workerID)
}
