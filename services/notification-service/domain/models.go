package domain

type MatchFoundEvent struct {
	TaskID     string
	WorkerID   string
	WorkerName string
	MatchID    string
}
