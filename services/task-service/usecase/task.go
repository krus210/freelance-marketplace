package usecase

import (
	"encoding/json"
	"log"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
)

const (
	natsSubjectTaskCreated  = "task.created"
	natsSubjectMatchFailed  = "task.match_failed"
	maxReassignmentCount    = 3
)

type TaskRepository interface {
	NextID() string
	CreateWithEvent(task *domain.Task, subject string, payload []byte) error
	GetByID(id string) (*domain.Task, error)
	List(clientID string) ([]domain.Task, error)
	IncrementReassignmentCount(taskID string) (count int32, limitReached bool)
}

type TaskUseCase struct {
	repo TaskRepository
}

func NewTaskUseCase(repo TaskRepository) *TaskUseCase {
	return &TaskUseCase{repo: repo}
}

func (uc *TaskUseCase) CreateTask(description, clientID, city string) (string, error) {
	taskID := uc.repo.NextID()

	task := &domain.Task{
		ID:          taskID,
		Description: description,
		ClientID:    clientID,
		City:        city,
		Status:      domain.TaskStatusOpen,
	}

	payload, err := json.Marshal(struct {
		TaskID      string `json:"task_id"`
		Description string `json:"description"`
		ClientID    string `json:"client_id"`
		City        string `json:"city"`
	}{
		TaskID:      taskID,
		Description: description,
		ClientID:    clientID,
		City:        city,
	})
	if err != nil {
		return "", err
	}

	if err := uc.repo.CreateWithEvent(task, natsSubjectTaskCreated, payload); err != nil {
		return "", err
	}

	log.Printf("created task %s with outbox event", taskID)
	return taskID, nil
}

func (uc *TaskUseCase) GetTask(id string) (*domain.Task, error) {
	return uc.repo.GetByID(id)
}

func (uc *TaskUseCase) ListTasks(clientID string) ([]domain.Task, error) {
	return uc.repo.List(clientID)
}

func (uc *TaskUseCase) RecordRejection(taskID string) (int32, bool, error) {
	count, limitReached := uc.repo.IncrementReassignmentCount(taskID)
	if limitReached {
		log.Printf("task %s reached max reassignment count (%d), status set to failed", taskID, count)
	}
	return count, limitReached, nil
}
