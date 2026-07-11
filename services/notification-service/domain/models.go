package domain

type MatchFoundEvent struct {
	TaskID            string
	WorkerID          string
	WorkerName        string
	MatchID           string
	ClientID          string
	ReassignmentCount int32
}

type OfferRejectedEvent struct {
	TaskID   string
	WorkerID string
	Reason   string
}

type TaskFailedEvent struct {
	TaskID   string
	ClientID string
	Reason   string
}
