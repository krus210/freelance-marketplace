package usecase

import (
	"encoding/json"
	"errors"
	"log"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
)

const (
	SubjectTaskCreated   = "task.created"
	SubjectOfferDeclined = "offer.declined"
	SubjectTaskFailed    = "task.failed"

	StatusOpen     = "open"
	StatusAssigned = "assigned"
	StatusFailed   = "failed"

	MaxReassignments = int32(3)
)

var (
	ErrWrongWorker  = errors.New("worker_id does not match assigned worker")
	ErrTerminalTask = errors.New("task is in terminal state")
)

type TaskRepository interface {
	NextID() string
	CreateWithEvent(task *domain.Task, subject string, payload []byte) error
	GetByID(id string) (*domain.Task, error)
	List(clientID string) ([]domain.Task, error)
	UpdateTask(task *domain.Task) error
	UpdateWithEvent(task *domain.Task, subject string, payload []byte) error
	DeclineAndPublish(taskID, workerID string, updatedTask *domain.Task, subject string, payload []byte) (alreadyDeclined bool, err error)
	IsDeclined(taskID, workerID string) bool
}

type TaskUseCase struct {
	repo TaskRepository
}

func NewTaskUseCase(repo TaskRepository) *TaskUseCase {
	return &TaskUseCase{repo: repo}
}

func (uc *TaskUseCase) CreateTask(description, clientID, city, cityID string) (string, error) {
	if cityID == "" {
		return "", domain.ErrInvalidInput
	}
	taskID := uc.repo.NextID()

	task := &domain.Task{
		ID:          taskID,
		Description: description,
		ClientID:    clientID,
		City:        city,
		CityID:      cityID,
		Status:      domain.TaskStatusOpen,
	}

	payload, err := json.Marshal(map[string]string{
		"task_id":     taskID,
		"description": description,
		"client_id":   clientID,
		"city":        city,
		"city_id":     cityID,
	})
	if err != nil {
		return "", err
	}

	if err := uc.repo.CreateWithEvent(task, SubjectTaskCreated, payload); err != nil {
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

// DeclineOffer declines the current offer on the task. Returns (ok, err).
// ok=true means the decline was accepted or was already processed (idempotent).
func (uc *TaskUseCase) DeclineOffer(taskID, workerID, reason string) (bool, error) {
	// Check idempotency before validating worker — after the first decline the
	// AssignedWorkerID is cleared, so a second call would fail the worker check.
	if uc.repo.IsDeclined(taskID, workerID) {
		return true, nil
	}
	task, err := uc.repo.GetByID(taskID)
	if err != nil {
		return false, err
	}
	if task.Status == StatusFailed {
		return false, ErrTerminalTask
	}
	if task.AssignedWorkerID != workerID {
		return false, ErrWrongWorker
	}

	// Archplan §Sequence line 128: check count BEFORE incrementing.
	// count 0,1,2 → increment then reassign; count==3 (already had 3 reassignments) → fail.
	if task.ReassignmentCount >= MaxReassignments {
		task.Status = StatusFailed
		task.AssignedWorkerID = ""
		payload, _ := json.Marshal(map[string]interface{}{
			"task_id":   taskID,
			"client_id": task.ClientID,
			"reason":    "max_reassignments_reached",
		})
		if err := uc.repo.UpdateWithEvent(task, SubjectTaskFailed, payload); err != nil {
			return false, err
		}
		return true, nil
	}

	task.ReassignmentCount++
	task.Status = StatusOpen
	task.AssignedWorkerID = ""
	payload, _ := json.Marshal(map[string]interface{}{
		"task_id":      taskID,
		"client_id":    task.ClientID,
		"task_city_id": task.CityID,
		"attempt":      task.ReassignmentCount,
	})
	alreadyDeclined, err := uc.repo.DeclineAndPublish(taskID, workerID, task, SubjectOfferDeclined, payload)
	if err != nil {
		return false, err
	}
	_ = alreadyDeclined
	return true, nil
}

// HandleMatchFound processes a match.found event: assigns the task to the worker.
// Idempotent: if already assigned to the same worker, no-op.
func (uc *TaskUseCase) HandleMatchFound(taskID, workerID string) error {
	task, err := uc.repo.GetByID(taskID)
	if err != nil {
		return err
	}
	if task.AssignedWorkerID == workerID {
		return nil
	}
	task.Status = StatusAssigned
	task.AssignedWorkerID = workerID
	return uc.repo.UpdateTask(task)
}

// HandleMatchExhausted processes a match.exhausted event: marks the task as failed.
func (uc *TaskUseCase) HandleMatchExhausted(taskID string) error {
	task, err := uc.repo.GetByID(taskID)
	if err != nil {
		return err
	}
	if task.Status == StatusFailed {
		return nil
	}
	task.Status = StatusFailed
	payload, _ := json.Marshal(map[string]interface{}{
		"task_id":   taskID,
		"client_id": task.ClientID,
		"reason":    "snapshot_exhausted",
	})
	return uc.repo.UpdateWithEvent(task, SubjectTaskFailed, payload)
}
