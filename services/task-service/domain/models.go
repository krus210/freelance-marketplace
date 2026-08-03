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

func (t *Task) Reject(workerID string) error {
	if t.Status != TaskStatusAssigned {
		return &ErrInvalidStatus{From: t.Status, To: TaskStatusOpen}
	}
	if t.AssignedWorkerID != workerID {
		return &ErrInvalidStatus{From: t.Status, To: TaskStatusOpen}
	}
	t.Status = TaskStatusOpen
	t.AssignedWorkerID = ""
	t.ReassignmentCount++
	return nil
}

func (t *Task) Fail() error {
	if t.Status == TaskStatusFailed {
		return &ErrInvalidStatus{From: t.Status, To: TaskStatusFailed}
	}
	t.Status = TaskStatusFailed
	t.AssignedWorkerID = ""
	return nil
}

type TaskCreatedEvent struct {
	TaskID      string
	Description string
	ClientID    string
	City        string
}

type TaskRejectedEvent struct {
	TaskID            string
	RejectedWorkerID  string
	ReassignmentCount int32
	ExcludedWorkers   []string
	ClientID          string
	City              string
}

type TaskFailedEvent struct {
	TaskID   string
	ClientID string
	Reason   string
}

type OutboxEvent struct {
	ID        string
	Subject   string
	Payload   []byte
	Published bool
}
