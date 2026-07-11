package domain

const (
	MatchStatusCompleted = "completed"
	MatchStatusPending   = "pending"
)

type MatchCandidate struct {
	WorkerID string
	Name     string
	Score    float64
	Distance float64
}

type MatchResult struct {
	MatchID         string
	TaskID          string
	Candidates      []MatchCandidate
	Status          string
	RejectedWorkers []string
}

func (m *MatchResult) IsWorkerRejected(workerID string) bool {
	for _, w := range m.RejectedWorkers {
		if w == workerID {
			return true
		}
	}
	return false
}

func (m *MatchResult) AddRejectedWorker(workerID string) {
	m.RejectedWorkers = append(m.RejectedWorkers, workerID)
}

func (m *MatchResult) NextCandidate() *MatchCandidate {
	for i := range m.Candidates {
		if !m.IsWorkerRejected(m.Candidates[i].WorkerID) {
			return &m.Candidates[i]
		}
	}
	return nil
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

type MatchFoundEvent struct {
	TaskID            string
	WorkerID          string
	WorkerName        string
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
