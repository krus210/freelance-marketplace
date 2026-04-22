package usecase

import (
	"encoding/json"
	"log"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
)

const natsSubjectTaskCreated = "task.created"
const natsSubjectTaskFailed = "task.failed"

type TaskRepository interface {
	NextID() string
	CreateWithEvent(task *domain.Task, subject string, payload []byte) error
	GetByID(id string) (*domain.Task, error)
	List(clientID string) ([]domain.Task, error)
	UpdateWithEvent(task *domain.Task, subject string, payload []byte) error
	Update(task *domain.Task) error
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

func (uc *TaskUseCase) RecordRejection(taskID, workerID string) (int32, string, error) {
	task, err := uc.repo.GetByID(taskID)
	if err != nil {
		return 0, "", err
	}

	if task.Status == domain.TaskStatusFailed {
		return task.ReassignmentCount, task.Status, nil
	}

	if task.RecordRejection(workerID) {
		return task.ReassignmentCount, task.Status, nil
	}

	if task.ExhaustedCandidates() {
		task.Fail()
		payload, err := json.Marshal(struct {
			TaskID   string `json:"task_id"`
			ClientID string `json:"client_id"`
		}{TaskID: task.ID, ClientID: task.ClientID})
		if err != nil {
			return 0, "", err
		}
		if err := uc.repo.UpdateWithEvent(task, natsSubjectTaskFailed, payload); err != nil {
			return 0, "", err
		}
	} else {
		if err := uc.repo.Update(task); err != nil {
			return 0, "", err
		}
	}

	return task.ReassignmentCount, task.Status, nil
}
