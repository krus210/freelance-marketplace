package domain

type Task struct {
	ID               string
	Description      string
	Status           string
	AssignedWorkerID string
	ReassignmentCount int32
}

type CreateTaskParams struct {
	Description string
	ClientID    string
	City        string
}

type RejectTaskOfferParams struct {
	TaskID   string
	WorkerID string
}
