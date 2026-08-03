package domain

import "fmt"

const (
	TaskStatusOpen     = "open"
	TaskStatusAssigned = "assigned"
	TaskStatusFailed   = "failed"

	MaxReassignments = 3
)

type ErrInvalidStatus struct {
	From string
	To   string
}

func (e *ErrInvalidStatus) Error() string {
	return fmt.Sprintf("invalid task status transition from %q to %q", e.From, e.To)
}

type ErrAlreadyRejected struct {
	WorkerID string
}

func (e *ErrAlreadyRejected) Error() string {
	return fmt.Sprintf("worker %q has already rejected this task", e.WorkerID)
}

type Task struct {
	ID                string
	Description       string
	ClientID          string
	City              string
	Status            string
	AssignedWorkerID  string
	ReassignmentCount int32
	RejectedWorkerIDs []string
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
	for _, id := range t.RejectedWorkerIDs {
		if id == workerID {
			return &ErrAlreadyRejected{WorkerID: workerID}
		}
	}
	t.RejectedWorkerIDs = append(t.RejectedWorkerIDs, workerID)
	t.ReassignmentCount++
	return nil
}

func (t *Task) Fail() error {
	if t.Status != TaskStatusOpen {
		return &ErrInvalidStatus{From: t.Status, To: TaskStatusFailed}
	}
	t.Status = TaskStatusFailed
	return nil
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
