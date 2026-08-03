package domain

const (
	MatchStatusCompleted = "completed"
	MatchStatusPending   = "pending"
)

type MatchCandidate struct {
	WorkerID string
	Name     string
	Score    float64
	CityID   string
}

type MatchResult struct {
	MatchID    string
	TaskID     string
	Candidates []MatchCandidate
	Status     string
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
	TaskID     string
	WorkerID   string
	WorkerName string
}

type TaskReassignedEvent struct {
	TaskID        string
	ClientID      string
	NewWorkerName string
}

type WorkerInfo struct {
	ID     string
	Name   string
	Skills []string
	CityID string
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
