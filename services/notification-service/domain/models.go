package domain

type MatchFoundEvent struct {
	TaskID     string
	WorkerID   string
	WorkerName string
	MatchID    string
	ClientID   string
	Attempt    int32
}

type TaskFailedEvent struct {
	TaskID   string
	ClientID string
	Reason   string
}
