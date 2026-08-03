package usecase

import (
	"encoding/json"
	"errors"
	"log"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
)

const (
	natsSubjectTaskCreated = "task.created"
	natsSubjectTaskRejected = "task.rejected"
	natsSubjectTaskFailed = "task.failed"
)

type TaskRepository interface {
	NextID() string
	CreateWithEvent(task *domain.Task, subject string, payload []byte) error
	UpdateWithEvent(task *domain.Task, subject string, payload []byte) error
	GetByID(id string) (*domain.Task, error)
	List(clientID string) ([]domain.Task, error)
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

func (uc *TaskUseCase) RejectAssignment(taskID, workerID, reason string) (*domain.Task, error) {
	task, err := uc.repo.GetByID(taskID)
	if err != nil {
		return nil, err
	}

	if err := task.Reject(workerID); err != nil {
		return nil, err
	}

	payload, err := json.Marshal(domain.TaskRejectedEvent{
		TaskID:            task.ID,
		RejectedWorkerID:  workerID,
		ReassignmentCount: task.ReassignmentCount,
		ClientID:          task.ClientID,
		City:              task.City,
	})
	if err != nil {
		return nil, err
	}

	if err := uc.repo.UpdateWithEvent(task, natsSubjectTaskRejected, payload); err != nil {
		return nil, err
	}

	log.Printf("task %s rejected by worker %s (reason=%s); reassignment_count=%d", taskID, workerID, reason, task.ReassignmentCount)
	return task, nil
}

func (uc *TaskUseCase) HandleTaskFailed(event domain.TaskFailedEvent) error {
	task, err := uc.repo.GetByID(event.TaskID)
	if err != nil {
		return err
	}

	if task.Status == domain.TaskStatusFailed {
		log.Printf("task %s already failed, ignoring duplicate task.failed", event.TaskID)
		return nil
	}

	if err := task.Fail(); err != nil {
		if errors.Is(err, &domain.ErrInvalidStatus{}) {
			log.Printf("task %s cannot transition to failed from %s, dropping", event.TaskID, task.Status)
			return nil
		}
		return err
	}

	payload, err := json.Marshal(struct {
		TaskID   string `json:"task_id"`
		ClientID string `json:"client_id"`
		Reason   string `json:"reason"`
	}{
		TaskID:   task.ID,
		ClientID: task.ClientID,
		Reason:   event.Reason,
	})
	if err != nil {
		return err
	}

	if err := uc.repo.UpdateWithEvent(task, natsSubjectTaskFailed, payload); err != nil {
		return err
	}

	log.Printf("task %s transitioned to failed (reason=%s)", event.TaskID, event.Reason)
	return nil
}

func (uc *TaskUseCase) MarkFailed(taskID, reason string) (*domain.Task, error) {
	task, err := uc.repo.GetByID(taskID)
	if err != nil {
		return nil, err
	}

	if err := task.Fail(); err != nil {
		return nil, err
	}

	payload, err := json.Marshal(struct {
		TaskID   string `json:"task_id"`
		ClientID string `json:"client_id"`
		Reason   string `json:"reason"`
	}{
		TaskID:   task.ID,
		ClientID: task.ClientID,
		Reason:   reason,
	})
	if err != nil {
		return nil, err
	}

	if err := uc.repo.UpdateWithEvent(task, natsSubjectTaskFailed, payload); err != nil {
		return nil, err
	}

	log.Printf("task %s marked failed (reason=%s)", taskID, reason)
	return task, nil
}

func (uc *TaskUseCase) GetTask(id string) (*domain.Task, error) {
	return uc.repo.GetByID(id)
}

func (uc *TaskUseCase) ListTasks(clientID string) ([]domain.Task, error) {
	return uc.repo.List(clientID)
}
