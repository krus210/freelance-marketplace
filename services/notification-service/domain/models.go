package domain

type MatchFoundEvent struct {
	TaskID     string
	WorkerID   string
	WorkerName string
	MatchID    string
}

type TaskFailedEvent struct {
	TaskID   string
	ClientID string
}
