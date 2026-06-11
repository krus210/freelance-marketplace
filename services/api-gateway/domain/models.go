package domain

type Task struct {
	ID               string
	Description      string
	Status           string
	AssignedWorkerID string
}

type CreateTaskParams struct {
	Description string
	ClientID    string
	City        string
	CityID      string
}

type DeclineOfferParams struct {
	TaskID   string
	WorkerID string
	Reason   string
}
