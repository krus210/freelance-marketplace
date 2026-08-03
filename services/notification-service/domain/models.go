package domain

type MatchFoundEvent struct {
	TaskID            string `json:"task_id"`
	WorkerID          string `json:"worker_id"`
	WorkerName        string `json:"worker_name"`
	MatchID           string `json:"match_id"`
	ClientID          string `json:"client_id"`
	ReassignmentCount int32  `json:"reassignment_count"`
}

type TaskReassignmentFailedEvent struct {
	TaskID            string `json:"task_id"`
	ClientID          string `json:"client_id"`
	ReassignmentCount int32  `json:"reassignment_count"`
}
