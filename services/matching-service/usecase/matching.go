package usecase

import (
	"context"
	"encoding/json"
	"log"
	"sort"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

const (
	searchBySkillsLimit      = 10
	natsSubjectMatchFound    = "match.found"
	natsSubjectTaskReassigned = "task.reassigned"
	natsSubjectTaskFailed    = "task.failed"
	MaxReassignmentAttempts  = 3
)

type MatchEvent struct {
	Subject string
	Payload []byte
}

type MatchRepository interface {
	CreatePendingIfAbsent(taskID, clientID, city string) (matchID string, alreadyCompleted bool)
	CreateRetryAttempt(taskID, clientID, city string) (matchID string, err error)
	CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string) bool
	CompleteWithEvents(matchID string, candidates []domain.MatchCandidate, excluded []string, events []MatchEvent) bool
	AppendOutboxEvent(subject string, payload []byte) bool
	GetByID(id string) (*domain.MatchResult, error)
	GetByTaskID(taskID string) (*domain.MatchResult, error)
}

type SkillAnalyzer interface {
	AnalyzeText(ctx context.Context, text string) (domain.AnalysisResult, error)
}

type WorkerSearcher interface {
	SearchBySkills(ctx context.Context, skills []string, limit int) ([]domain.WorkerInfo, error)
}

type RatingProvider interface {
	GetAverageRating(ctx context.Context, workerID string) (float64, error)
}

type GeoProvider interface {
	GetDistances(ctx context.Context, pairs []domain.CityPair) ([]float64, error)
}

type candidateWithRating struct {
	workerID string
	name     string
	rating   float64
	city     string
}

type MatchingUseCase struct {
	repo     MatchRepository
	analyzer SkillAnalyzer
	searcher WorkerSearcher
	ratings  RatingProvider
	geo      GeoProvider
}

func NewMatchingUseCase(
	repo MatchRepository,
	analyzer SkillAnalyzer,
	searcher WorkerSearcher,
	ratings RatingProvider,
	geo GeoProvider,
) *MatchingUseCase {
	return &MatchingUseCase{
		repo:     repo,
		analyzer: analyzer,
		searcher: searcher,
		ratings:  ratings,
		geo:      geo,
	}
}

func (uc *MatchingUseCase) ProcessTaskCreated(taskID, clientID, description, city string) {
	ctx := context.Background()

	log.Printf("processing task.created: task_id=%s", taskID)

	matchID, alreadyCompleted := uc.repo.CreatePendingIfAbsent(taskID, clientID, city)
	if alreadyCompleted {
		log.Printf("task %s already matched (match_id=%s), skipping", taskID, matchID)
		return
	}

	analysis, err := uc.analyzer.AnalyzeText(ctx, description)
	if err != nil {
		log.Printf("failed to analyze text for task %s: %v", taskID, err)
		return
	}
	log.Printf("task %s requirements: %v, level: %s, category: %s, urgent: %v",
		taskID, analysis.Requirements, analysis.Level, analysis.Category, analysis.Urgency)

	workers, err := uc.searcher.SearchBySkills(ctx, analysis.Requirements, searchBySkillsLimit)
	if err != nil {
		log.Printf("failed to search workers for task %s: %v", taskID, err)
		return
	}
	if len(workers) == 0 {
		log.Printf("no workers found for task %s", taskID)
		return
	}
	log.Printf("found %d candidate workers for task %s", len(workers), taskID)

	var candidates []candidateWithRating
	for _, w := range workers {
		rating, err := uc.ratings.GetAverageRating(ctx, w.ID)
		if err != nil {
			log.Printf("failed to get rating for worker %s: %v", w.ID, err)
			continue
		}
		candidates = append(candidates, candidateWithRating{
			workerID: w.ID,
			name:     w.Name,
			rating:   rating,
			city:     w.City,
		})
	}

	if len(candidates) == 0 {
		log.Printf("no rated candidates for task %s", taskID)
		return
	}

	distances, distErr := uc.lookupDistances(ctx, city, candidates)
	if distErr != nil {
		log.Printf("geo lookup failed for task %s (continuing without tie-break): %v", taskID, distErr)
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].rating != candidates[j].rating {
			return candidates[i].rating > candidates[j].rating
		}
		return distances[i] < distances[j]
	})

	best := candidates[0]
	log.Printf("best match for task %s: worker %s (%s) with rating %.2f", taskID, best.workerID, best.name, best.rating)

	matchCandidates := make([]domain.MatchCandidate, len(candidates))
	for i, c := range candidates {
		matchCandidates[i] = domain.MatchCandidate{
			WorkerID: c.workerID,
			Name:     c.name,
			Score:    c.rating,
			City:     c.city,
			Distance: distances[i],
		}
	}

	payload, err := json.Marshal(struct {
		TaskID     string `json:"task_id"`
		WorkerID   string `json:"worker_id"`
		WorkerName string `json:"worker_name"`
		MatchID    string `json:"match_id"`
	}{
		TaskID:     taskID,
		WorkerID:   best.workerID,
		WorkerName: best.name,
		MatchID:    matchID,
	})
	if err != nil {
		log.Printf("failed to marshal match.found: %v", err)
		return
	}

	if !uc.repo.CompleteWithEvent(matchID, matchCandidates, payload, natsSubjectMatchFound) {
		log.Printf("task %s: match %s already completed by another handler, skipping", taskID, matchID)
		return
	}
	log.Printf("completed match %s for task %s", matchID, taskID)
}

func (uc *MatchingUseCase) lookupDistances(ctx context.Context, taskCity string, candidates []candidateWithRating) ([]float64, error) {
	pairs := make([]domain.CityPair, len(candidates))
	for i, c := range candidates {
		pairs[i] = domain.CityPair{From: taskCity, To: c.city}
	}
	distances, err := uc.geo.GetDistances(ctx, pairs)
	if err != nil {
		return nil, err
	}
	if len(distances) != len(candidates) {
		return make([]float64, len(candidates)), nil
	}
	return distances, nil
}

func (uc *MatchingUseCase) HandleTaskRejected(event domain.TaskRejectedEvent) {
	log.Printf("processing task.rejected: task_id=%s worker=%s count=%d",
		event.TaskID, event.RejectedWorkerID, event.ReassignmentCount)

	if event.ReassignmentCount > MaxReassignmentAttempts {
		log.Printf("task %s: reassignment_count %d > %d, failing",
			event.TaskID, event.ReassignmentCount, MaxReassignmentAttempts)
		uc.emitTaskFailed(event.TaskID, event.ClientID, "rejected_max_times")
		return
	}

	result, err := uc.repo.GetByTaskID(event.TaskID)
	if err != nil {
		log.Printf("task %s: no match result found: %v", event.TaskID, err)
		return
	}

	excluded := append([]string{}, result.ExcludedWorkers...)
	excluded = append(excluded, event.RejectedWorkerID)

	var next *domain.MatchCandidate
	for i := range result.Candidates {
		c := result.Candidates[i]
		if !containsString(excluded, c.WorkerID) {
			next = &c
			break
		}
	}

	if next == nil {
		log.Printf("task %s: no untried candidate remaining, failing", event.TaskID)
		uc.emitTaskFailed(event.TaskID, event.ClientID, "no_candidates")
		return
	}

	newMatchID, err := uc.repo.CreateRetryAttempt(event.TaskID, event.ClientID, event.City)
	if err != nil {
		log.Printf("task %s: failed to create retry attempt: %v", event.TaskID, err)
		return
	}

	matchPayload, err := json.Marshal(struct {
		TaskID     string `json:"task_id"`
		WorkerID   string `json:"worker_id"`
		WorkerName string `json:"worker_name"`
		MatchID    string `json:"match_id"`
	}{
		TaskID:     event.TaskID,
		WorkerID:   next.WorkerID,
		WorkerName: next.Name,
		MatchID:    newMatchID,
	})
	if err != nil {
		log.Printf("task %s: failed to marshal match.found for retry: %v", event.TaskID, err)
		return
	}

	reassignedPayload, err := json.Marshal(domain.TaskReassignedEvent{
		TaskID:      event.TaskID,
		ClientID:    event.ClientID,
		NewWorkerID: next.WorkerID,
		Attempt:     event.ReassignmentCount + 1,
	})
	if err != nil {
		log.Printf("task %s: failed to marshal task.reassigned: %v", event.TaskID, err)
		return
	}

	events := []MatchEvent{
		{Subject: natsSubjectMatchFound, Payload: matchPayload},
		{Subject: natsSubjectTaskReassigned, Payload: reassignedPayload},
	}

	if !uc.repo.CompleteWithEvents(newMatchID, result.Candidates, excluded, events) {
		log.Printf("task %s: retry match %s already completed, skipping", event.TaskID, newMatchID)
		return
	}
	log.Printf("task %s: reassigned to worker %s (match %s, attempt %d)",
		event.TaskID, next.WorkerID, newMatchID, event.ReassignmentCount+1)
}

func (uc *MatchingUseCase) emitTaskFailed(taskID, clientID, reason string) {
	payload, err := json.Marshal(domain.TaskFailedEvent{
		TaskID:   taskID,
		ClientID: clientID,
		Reason:   reason,
	})
	if err != nil {
		log.Printf("task %s: failed to marshal task.failed: %v", taskID, err)
		return
	}
	if !uc.repo.AppendOutboxEvent(natsSubjectTaskFailed, payload) {
		log.Printf("task %s: outbox append for task.failed failed", taskID)
		return
	}
	log.Printf("task %s: emitted task.failed (reason=%s)", taskID, reason)
}

func (uc *MatchingUseCase) FindMatch(taskID, clientID, description, city string) string {
	matchID, alreadyCompleted := uc.repo.CreatePendingIfAbsent(taskID, clientID, city)
	if !alreadyCompleted {
		uc.ProcessTaskCreated(taskID, clientID, description, city)
	}
	return matchID
}

func (uc *MatchingUseCase) GetMatchResult(matchID string) (*domain.MatchResult, error) {
	return uc.repo.GetByID(matchID)
}

func containsString(haystack []string, needle string) bool {
	for _, s := range haystack {
		if s == needle {
			return true
		}
	}
	return false
}
