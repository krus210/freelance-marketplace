package domain

import "fmt"

const (
	TaskStatusOpen     = "open"
	TaskStatusAssigned = "assigned"
	TaskStatusFailed   = "failed"

	TaskCreatedSubject            = "task.created"
	TaskOfferRejectedSubject      = "task.offer-rejected"
	TaskReassignmentFailedSubject = "task.reassignment-failed"
	MatchFoundSubject             = "match.found"
	MatchNoneFoundSubject         = "match.none-found"
	MaxReassignments       int32  = 3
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
	AttemptedWorkerIDs []string
}

func (t *Task) IsOpen() bool {
	return t.Status == TaskStatusOpen
}

func (t *Task) Assign(workerID string) error {
	if t.Status != TaskStatusOpen {
		return &ErrInvalidStatus{From: t.Status, To: TaskStatusAssigned}
	}
	t.Status = TaskStatusAssigned
	t.AssignedWorkerID = workerID
	t.addAttemptedWorker(workerID)
	return nil
}

func (t *Task) ReopenForReassignment(workerID string) (bool, error) {
	if t.Status != TaskStatusAssigned {
		return false, &ErrInvalidStatus{From: t.Status, To: TaskStatusOpen}
	}
	if t.AssignedWorkerID != workerID {
		return false, &ErrInvalidStatus{From: t.Status, To: TaskStatusOpen}
	}

	t.ReassignmentCount++
	t.AssignedWorkerID = ""
	if t.ReassignmentCount > MaxReassignments {
		t.Status = TaskStatusFailed
		return false, nil
	}

	t.Status = TaskStatusOpen
	return true, nil
}

func (t *Task) Fail() {
	t.Status = TaskStatusFailed
	t.AssignedWorkerID = ""
}

func (t *Task) HasAttemptedWorker(workerID string) bool {
	for _, attempted := range t.AttemptedWorkerIDs {
		if attempted == workerID {
			return true
		}
	}
	return false
}

func (t *Task) addAttemptedWorker(workerID string) {
	if workerID == "" || t.HasAttemptedWorker(workerID) {
		return
	}
	t.AttemptedWorkerIDs = append(t.AttemptedWorkerIDs, workerID)
}

type TaskCreatedEvent struct {
	TaskID      string
	Description string
	ClientID    string
	City        string
}

type TaskOfferRejectedEvent struct {
	TaskID              string   `json:"task_id"`
	Description         string   `json:"description"`
	ClientID            string   `json:"client_id"`
	City                string   `json:"city"`
	RejectedWorkerID    string   `json:"rejected_worker_id"`
	ReassignmentCount   int32    `json:"reassignment_count"`
	AttemptedWorkerIDs  []string `json:"attempted_worker_ids"`
}

type TaskReassignmentFailedEvent struct {
	TaskID            string `json:"task_id"`
	ClientID          string `json:"client_id"`
	ReassignmentCount int32  `json:"reassignment_count"`
}

type MatchFoundEvent struct {
	TaskID            string `json:"task_id"`
	WorkerID          string `json:"worker_id"`
	WorkerName        string `json:"worker_name"`
	MatchID           string `json:"match_id"`
	ClientID          string `json:"client_id"`
	ReassignmentCount int32  `json:"reassignment_count"`
}

type MatchNoneFoundEvent struct {
	TaskID            string `json:"task_id"`
	ClientID          string `json:"client_id"`
	ReassignmentCount int32  `json:"reassignment_count"`
}

type OutboxEvent struct {
	ID        string
	Subject   string
	Payload   []byte
	Published bool
}
