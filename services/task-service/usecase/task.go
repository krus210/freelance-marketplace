package usecase

import (
	"encoding/json"
	"log"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
)

const natsSubjectTaskCreated = "task.created"

type TaskRepository interface {
	NextID() string
	CreateWithEvent(task *domain.Task, subject string, payload []byte) error
	GetByID(id string) (*domain.Task, error)
	List(clientID string) ([]domain.Task, error)
	Update(task *domain.Task) error
	UpdateWithEvent(task *domain.Task, subject string, payload []byte) error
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

func (uc *TaskUseCase) RejectTask(taskID, workerID string) (string, error) {
	task, err := uc.repo.GetByID(taskID)
	if err != nil {
		return "", err
	}

	err = task.Reject(workerID)
	if err != nil {
		return "", err
	}

	if task.Status == domain.TaskStatusOpen {
		payload, err := json.Marshal(domain.TaskRejectedEvent{
			TaskID:            task.ID,
			WorkerID:          workerID,
			ReassignmentCount: task.ReassignmentCount,
			Description:       task.Description,
			City:              task.City,
			ClientID:          task.ClientID,
		})
		if err != nil {
			return "", err
		}

		err = uc.repo.UpdateWithEvent(task, "task.rejected", payload)
		if err != nil {
			return "", err
		}
		log.Printf("rejected task %s by worker %s, reassignment_count=%d", task.ID, workerID, task.ReassignmentCount)
	} else {
		err = uc.repo.Update(task)
		if err != nil {
			return "", err
		}
		log.Printf("failed task %s as reassignment count exceeded limit", task.ID)
	}

	return task.Status, nil
}

func (uc *TaskUseCase) ProcessMatchFound(taskID, workerID string) {
	task, err := uc.repo.GetByID(taskID)
	if err != nil {
		log.Printf("ProcessMatchFound: failed to get task %s: %v", taskID, err)
		return
	}

	err = task.AssignTo(workerID)
	if err != nil {
		log.Printf("ProcessMatchFound: failed to assign task %s to worker %s: %v", taskID, workerID, err)
		return
	}

	err = uc.repo.Update(task)
	if err != nil {
		log.Printf("ProcessMatchFound: failed to update task %s: %v", taskID, err)
		return
	}
	log.Printf("ProcessMatchFound: task %s successfully assigned to worker %s", taskID, workerID)
}

func (uc *TaskUseCase) ProcessMatchFailed(taskID string) {
	task, err := uc.repo.GetByID(taskID)
	if err != nil {
		log.Printf("ProcessMatchFailed: failed to get task %s: %v", taskID, err)
		return
	}

	task.Fail()

	err = uc.repo.Update(task)
	if err != nil {
		log.Printf("ProcessMatchFailed: failed to update task %s: %v", taskID, err)
		return
	}
	log.Printf("ProcessMatchFailed: task %s set to failed status", taskID)
}
