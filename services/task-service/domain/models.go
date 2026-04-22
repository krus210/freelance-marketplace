package domain

import "fmt"

const (
	TaskStatusOpen     = "open"
	TaskStatusAssigned = "assigned"
	TaskStatusFailed   = "failed"

	// maxReassignments is the number of reassignments allowed after the initial offer.
	// ExhaustedCandidates returns true when ReassignmentCount > maxReassignments (4th rejection).
	maxReassignments = 3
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

func (t *Task) RecordRejection(workerID string) bool {
	for _, id := range t.RejectedWorkerIDs {
		if id == workerID {
			return true
		}
	}
	t.RejectedWorkerIDs = append(t.RejectedWorkerIDs, workerID)
	t.ReassignmentCount++
	return false
}

func (t *Task) ExhaustedCandidates() bool {
	return t.ReassignmentCount > maxReassignments
}

func (t *Task) Fail() {
	t.Status = TaskStatusFailed
}

type TaskCreatedEvent struct {
	TaskID      string
	Description string
	ClientID    string
	City        string
}

type TaskFailedEvent struct {
	TaskID   string
	ClientID string
}

type OutboxEvent struct {
	ID        string
	Subject   string
	Payload   []byte
	Published bool
}
