package usecase

import (
	"encoding/json"
	"log"

	"github.com/sskorolev/freelance-marketplace/services/task-service/domain"
)

type TaskRepository interface {
	NextID() string
	CreateWithEvent(task *domain.Task, subject string, payload []byte) error
	SaveWithEvents(task *domain.Task, events []domain.OutboxEvent) error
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

	if err := uc.repo.CreateWithEvent(task, domain.TaskCreatedSubject, payload); err != nil {
		return "", err
	}

	log.Printf("created task %s with outbox event", taskID)
	return taskID, nil
}

func (uc *TaskUseCase) RejectTaskOffer(taskID, workerID string) (*domain.Task, error) {
	task, err := uc.repo.GetByID(taskID)
	if err != nil {
		return nil, err
	}

	shouldReassign, err := task.ReopenForReassignment(workerID)
	if err != nil {
		return nil, err
	}

	events := make([]domain.OutboxEvent, 0, 1)
	if shouldReassign {
		payload, err := json.Marshal(domain.TaskOfferRejectedEvent{
			TaskID:             task.ID,
			Description:        task.Description,
			ClientID:           task.ClientID,
			City:               task.City,
			RejectedWorkerID:   workerID,
			ReassignmentCount:  task.ReassignmentCount,
			AttemptedWorkerIDs: append([]string(nil), task.AttemptedWorkerIDs...),
		})
		if err != nil {
			return nil, err
		}
		events = append(events, domain.OutboxEvent{Subject: domain.TaskOfferRejectedSubject, Payload: payload})
	} else {
		payload, err := json.Marshal(domain.TaskReassignmentFailedEvent{
			TaskID:            task.ID,
			ClientID:          task.ClientID,
			ReassignmentCount: task.ReassignmentCount,
		})
		if err != nil {
			return nil, err
		}
		events = append(events, domain.OutboxEvent{Subject: domain.TaskReassignmentFailedSubject, Payload: payload})
	}

	if err := uc.repo.SaveWithEvents(task, events); err != nil {
		return nil, err
	}
	return task, nil
}

func (uc *TaskUseCase) ApplyMatchFound(event domain.MatchFoundEvent) error {
	task, err := uc.repo.GetByID(event.TaskID)
	if err != nil {
		return err
	}
	if event.ReassignmentCount < task.ReassignmentCount {
		return nil
	}
	if task.AssignedWorkerID == event.WorkerID && task.Status == domain.TaskStatusAssigned {
		return nil
	}
	if err := task.Assign(event.WorkerID); err != nil {
		return err
	}
	return uc.repo.SaveWithEvents(task, nil)
}

func (uc *TaskUseCase) ApplyMatchNoneFound(event domain.MatchNoneFoundEvent) error {
	task, err := uc.repo.GetByID(event.TaskID)
	if err != nil {
		return err
	}
	if event.ReassignmentCount != task.ReassignmentCount || task.Status == domain.TaskStatusFailed {
		return nil
	}

	task.Fail()
	payload, err := json.Marshal(domain.TaskReassignmentFailedEvent{
		TaskID:            task.ID,
		ClientID:          task.ClientID,
		ReassignmentCount: task.ReassignmentCount,
	})
	if err != nil {
		return err
	}

	return uc.repo.SaveWithEvents(task, []domain.OutboxEvent{
		{Subject: domain.TaskReassignmentFailedSubject, Payload: payload},
	})
}

func (uc *TaskUseCase) GetTask(id string) (*domain.Task, error) {
	return uc.repo.GetByID(id)
}

func (uc *TaskUseCase) ListTasks(clientID string) ([]domain.Task, error) {
	return uc.repo.List(clientID)
}
