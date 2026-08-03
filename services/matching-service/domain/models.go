package domain

const (
	MatchStatusCompleted = "completed"
	MatchStatusPending   = "pending"

	TaskCreatedSubject       = "task.created"
	TaskOfferRejectedSubject = "task.offer-rejected"
	MatchFoundSubject        = "match.found"
	MatchNoneFoundSubject    = "match.none-found"
)

type MatchCandidate struct {
	WorkerID   string
	Name       string
	Score      float64
	DistanceKm float64
}

type MatchResult struct {
	MatchID            string
	TaskID             string
	ReassignmentCount  int32
	Candidates         []MatchCandidate
	Status             string
}

func (m *MatchResult) IsCompleted() bool {
	return m.Status == MatchStatusCompleted
}

func (m *MatchResult) BestCandidate() *MatchCandidate {
	if len(m.Candidates) == 0 {
		return nil
	}
	return &m.Candidates[0]
}

func (m *MatchResult) Complete(candidates []MatchCandidate) {
	m.Candidates = candidates
	m.Status = MatchStatusCompleted
}

type TaskCreatedEvent struct {
	TaskID      string
	Description string
	ClientID    string
	City        string
}

type TaskOfferRejectedEvent struct {
	TaskID             string   `json:"task_id"`
	Description        string   `json:"description"`
	ClientID           string   `json:"client_id"`
	City               string   `json:"city"`
	RejectedWorkerID   string   `json:"rejected_worker_id"`
	ReassignmentCount  int32    `json:"reassignment_count"`
	AttemptedWorkerIDs []string `json:"attempted_worker_ids"`
}

type MatchFoundEvent struct {
	TaskID            string `json:"task_id"`
	WorkerID          string `json:"worker_id"`
	WorkerName        string `json:"worker_name"`
	MatchID           string `json:"match_id"`
	ClientID          string `json:"client_id"`
	ReassignmentCount int32  `json:"reassignment_count"`
}

type MatchNoneFoundEvent struct {
	TaskID            string `json:"task_id"`
	ClientID          string `json:"client_id"`
	ReassignmentCount int32  `json:"reassignment_count"`
}

type WorkerInfo struct {
	ID     string
	Name   string
	Skills []string
	CityID string
}

type CityPair struct {
	FromID string
	ToID   string
}

type AnalysisResult struct {
	Requirements []string
	Level        string
	Urgency      bool
	Category     string
	GenderPref   string
	City         string
}

func (a *AnalysisResult) HasRequirements() bool {
	return len(a.Requirements) > 0
}

type OutboxEvent struct {
	ID        string
	Subject   string
	Payload   []byte
	Published bool
}
