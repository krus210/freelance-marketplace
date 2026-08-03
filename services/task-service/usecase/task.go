package usecase

import (
	"encoding/json"
	"errors"
	"log"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
)

const (
	natsSubjectTaskCreated  = "task.created"
	natsSubjectTaskRejected = "task.rejected"
	natsSubjectTaskFailed   = "task.failed"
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

func (uc *TaskUseCase) GetTask(id string) (*domain.Task, error) {
	return uc.repo.GetByID(id)
}

func (uc *TaskUseCase) ListTasks(clientID string) ([]domain.Task, error) {
	return uc.repo.List(clientID)
}

func (uc *TaskUseCase) HandleOfferRejected(taskID, workerID string) {
	task, err := uc.repo.GetByID(taskID)
	if err != nil {
		log.Printf("HandleOfferRejected: task %s not found: %v", taskID, err)
		return
	}

	if err := task.Reject(workerID); err != nil {
		if errors.Is(err, &domain.ErrAlreadyRejected{}) {
			log.Printf("HandleOfferRejected: worker %s already rejected task %s, ignoring", workerID, taskID)
		} else {
			log.Printf("HandleOfferRejected: failed to reject worker %s for task %s: %v", workerID, taskID, err)
		}
		return
	}

	if task.ReassignmentCount > domain.MaxReassignments {
		if err := task.Fail(); err != nil {
			log.Printf("HandleOfferRejected: failed to fail task %s: %v", taskID, err)
			return
		}
		payload, err := json.Marshal(struct {
			TaskID   string `json:"task_id"`
			ClientID string `json:"client_id"`
			Reason   string `json:"reason"`
		}{
			TaskID:   taskID,
			ClientID: task.ClientID,
			Reason:   "max_reassignments_exceeded",
		})
		if err != nil {
			log.Printf("HandleOfferRejected: failed to marshal task.failed: %v", err)
			return
		}
		if err := uc.repo.UpdateWithEvent(task, natsSubjectTaskFailed, payload); err != nil {
			log.Printf("HandleOfferRejected: failed to update task %s: %v", taskID, err)
			return
		}
		log.Printf("task %s failed: max reassignments exceeded", taskID)
		return
	}

	payload, err := json.Marshal(struct {
		TaskID             string   `json:"task_id"`
		ClientID           string   `json:"client_id"`
		Description        string   `json:"description"`
		City               string   `json:"city"`
		RejectedWorkerIDs  []string `json:"rejected_worker_ids"`
		ReassignmentCount  int32    `json:"reassignment_count"`
	}{
		TaskID:            taskID,
		ClientID:          task.ClientID,
		Description:       task.Description,
		City:              task.City,
		RejectedWorkerIDs: task.RejectedWorkerIDs,
		ReassignmentCount: task.ReassignmentCount,
	})
	if err != nil {
		log.Printf("HandleOfferRejected: failed to marshal task.rejected: %v", err)
		return
	}
	if err := uc.repo.UpdateWithEvent(task, natsSubjectTaskRejected, payload); err != nil {
		log.Printf("HandleOfferRejected: failed to update task %s: %v", taskID, err)
		return
	}
	log.Printf("task %s rejected by worker %s, triggering reassignment %d", taskID, workerID, task.ReassignmentCount)
}

func (uc *TaskUseCase) HandleMatchNotFound(taskID string) {
	task, err := uc.repo.GetByID(taskID)
	if err != nil {
		log.Printf("HandleMatchNotFound: task %s not found: %v", taskID, err)
		return
	}

	if err := task.Fail(); err != nil {
		log.Printf("HandleMatchNotFound: failed to fail task %s: %v", taskID, err)
		return
	}

	payload, err := json.Marshal(struct {
		TaskID   string `json:"task_id"`
		ClientID string `json:"client_id"`
		Reason   string `json:"reason"`
	}{
		TaskID:   taskID,
		ClientID: task.ClientID,
		Reason:   "no_candidates",
	})
	if err != nil {
		log.Printf("HandleMatchNotFound: failed to marshal task.failed: %v", err)
		return
	}
	if err := uc.repo.UpdateWithEvent(task, natsSubjectTaskFailed, payload); err != nil {
		log.Printf("HandleMatchNotFound: failed to update task %s: %v", taskID, err)
		return
	}
	log.Printf("task %s failed: no candidates available", taskID)
}
