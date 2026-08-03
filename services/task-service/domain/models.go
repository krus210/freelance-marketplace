package domain

import "fmt"

const (
	TaskStatusOpen     = "open"
	TaskStatusAssigned = "assigned"
	TaskStatusFailed   = "failed"
)

type ErrInvalidStatus struct {
	From string
	To   string
}

func (e *ErrInvalidStatus) Error() string {
	return fmt.Sprintf("invalid task status transition from %q to %q", e.From, e.To)
}

type Task struct {
	ID                string
	Description       string
	ClientID          string
	City              string
	Status            string
	AssignedWorkerID  string
	ReassignmentCount int32
}

func (t *Task) IsOpen() bool {
	return t.Status == TaskStatusOpen
}

func (t *Task) Assign() error {
	if t.Status != TaskStatusOpen {
		return &ErrInvalidStatus{From: t.Status, To: TaskStatusAssigned}
	}
	t.Status = TaskStatusAssigned
	return nil
}

func (t *Task) AssignTo(workerID string) error {
	if t.Status != TaskStatusOpen {
		return &ErrInvalidStatus{From: t.Status, To: TaskStatusAssigned}
	}
	t.Status = TaskStatusAssigned
	t.AssignedWorkerID = workerID
	return nil
}

func (t *Task) Fail() {
	t.Status = TaskStatusFailed
	t.AssignedWorkerID = ""
}

func (t *Task) Reject(workerID string) error {
	if t.Status != TaskStatusAssigned || t.AssignedWorkerID != workerID {
		return fmt.Errorf("task is not assigned to worker %q", workerID)
	}
	t.ReassignmentCount++
	if t.ReassignmentCount > 3 {
		t.Status = TaskStatusFailed
		t.AssignedWorkerID = ""
	} else {
		t.Status = TaskStatusOpen
		t.AssignedWorkerID = ""
	}
	return nil
}

type TaskRejectedEvent struct {
	TaskID            string `json:"task_id"`
	WorkerID          string `json:"worker_id"`
	ReassignmentCount int32  `json:"reassignment_count"`
	Description       string `json:"description"`
	City              string `json:"city"`
	ClientID          string `json:"client_id"`
}

type TaskCreatedEvent struct {
	TaskID      string
	Description string
	ClientID    string
	City        string
}

type OutboxEvent struct {
	ID        string
	Subject   string
	Payload   []byte
	Published bool
}
