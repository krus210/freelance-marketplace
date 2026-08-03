package domain

type MatchFoundEvent struct {
	TaskID     string
	WorkerID   string
	WorkerName string
	MatchID    string
}

type TaskRejectedEvent struct {
	TaskID            string
	ClientID          string
	ReassignmentCount int32
}

type TaskFailedEvent struct {
	TaskID   string
	ClientID string
	Reason   string
}
