package domain

type MatchFoundEvent struct {
	TaskID     string
	WorkerID   string
	WorkerName string
	MatchID    string
}

type OfferRejectedEvent struct {
	TaskID   string
	WorkerID string
	Reason   string
}

type TaskReassignedEvent struct {
	TaskID            string
	NewWorkerID       string
	NewWorkerName     string
	ReassignmentCount int32
	ClientID          string
}

type TaskMatchFailedEvent struct {
	TaskID            string
	ClientID          string
	ReassignmentCount int32
}
