package domain

type MatchFoundEvent struct {
	TaskID     string
	WorkerID   string
	WorkerName string
	MatchID    string
}

type TaskReassignedEvent struct {
	TaskID      string
	ClientID    string
	NewWorkerID string
	Attempt     int32
}

type TaskFailedEvent struct {
	TaskID   string
	ClientID string
	Reason   string
}
