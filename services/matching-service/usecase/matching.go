package usecase

import (
	"context"
	"encoding/json"
	"log"
	"sort"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

const (
	searchBySkillsLimit   = 10
	natsSubjectMatchFound = "match.found"
)

type MatchRepository interface {
	CreatePendingIfAbsent(taskID string) (matchID string, alreadyCompleted bool)

	CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string) bool

	GetByID(id string) (*domain.MatchResult, error)
	GetByTaskID(taskID string) (*domain.MatchResult, error)
	AddEvent(subject string, payload []byte) error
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
	GetDistance(ctx context.Context, cityFromID, cityToID string) (float64, error)
}

type MatchingUseCase struct {
	repo     MatchRepository
	analyzer SkillAnalyzer
	searcher WorkerSearcher
	ratings  RatingProvider
	geo      GeoProvider
}

func NewMatchingUseCase(repo MatchRepository, analyzer SkillAnalyzer, searcher WorkerSearcher, ratings RatingProvider, geo GeoProvider) *MatchingUseCase {
	return &MatchingUseCase{
		repo:     repo,
		analyzer: analyzer,
		searcher: searcher,
		ratings:  ratings,
		geo:      geo,
	}
}

func (uc *MatchingUseCase) ProcessTaskCreated(taskID, description, city, clientID string) {
	ctx := context.Background()

	log.Printf("processing task.created: task_id=%s", taskID)

	matchID, alreadyCompleted := uc.repo.CreatePendingIfAbsent(taskID)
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

	type candidateWithRating struct {
		workerID string
		name     string
		rating   float64
		distance float64
	}
	var candidates []candidateWithRating
	for _, w := range workers {
		rating, err := uc.ratings.GetAverageRating(ctx, w.ID)
		if err != nil {
			log.Printf("failed to get rating for worker %s: %v", w.ID, err)
			continue
		}

		dist := 0.0
		if uc.geo != nil && city != "" && w.CityID != "" {
			d, err := uc.geo.GetDistance(ctx, city, w.CityID)
			if err != nil {
				log.Printf("failed to get distance from %s to %s: %v", city, w.CityID, err)
			} else {
				dist = d
			}
		}

		candidates = append(candidates, candidateWithRating{
			workerID: w.ID,
			name:     w.Name,
			rating:   rating,
			distance: dist,
		})
	}

	if len(candidates) == 0 {
		log.Printf("no rated candidates for task %s", taskID)
		return
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].rating != candidates[j].rating {
			return candidates[i].rating > candidates[j].rating
		}
		return candidates[i].distance < candidates[j].distance
	})

	best := candidates[0]
	log.Printf("best match for task %s: worker %s (%s) with rating %.2f and distance %.2f km", taskID, best.workerID, best.name, best.rating, best.distance)

	matchCandidates := make([]domain.MatchCandidate, len(candidates))
	for i, c := range candidates {
		matchCandidates[i] = domain.MatchCandidate{
			WorkerID: c.workerID,
			Name:     c.name,
			Score:    c.rating,
		}
	}

	payload, err := json.Marshal(struct {
		TaskID            string `json:"task_id"`
		WorkerID          string `json:"worker_id"`
		WorkerName        string `json:"worker_name"`
		MatchID           string `json:"match_id"`
		ReassignmentCount int32  `json:"reassignment_count"`
		ClientID          string `json:"client_id"`
	}{
		TaskID:            taskID,
		WorkerID:          best.workerID,
		WorkerName:        best.name,
		MatchID:           matchID,
		ReassignmentCount: 0,
		ClientID:          clientID,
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

func (uc *MatchingUseCase) FindMatch(taskID, description, city string) string {

	matchID, alreadyCompleted := uc.repo.CreatePendingIfAbsent(taskID)
	if !alreadyCompleted {
		uc.ProcessTaskCreated(taskID, description, city, "")
	}
	return matchID
}

func (uc *MatchingUseCase) GetMatchResult(matchID string) (*domain.MatchResult, error) {
	return uc.repo.GetByID(matchID)
}

func (uc *MatchingUseCase) ProcessTaskRejected(taskID, workerID, city, clientID string, reassignmentCount int32) {
	log.Printf("processing task.rejected: task_id=%s, worker_id=%s, reassignment_count=%d", taskID, workerID, reassignmentCount)

	match, err := uc.repo.GetByTaskID(taskID)
	if err != nil {
		log.Printf("failed to find match for task %s: %v", taskID, err)
		return
	}

	if int(reassignmentCount) < len(match.Candidates) {
		nextCandidate := match.Candidates[reassignmentCount]
		log.Printf("found next candidate for task %s: %s (%s)", taskID, nextCandidate.WorkerID, nextCandidate.Name)

		payload, err := json.Marshal(struct {
			TaskID            string `json:"task_id"`
			WorkerID          string `json:"worker_id"`
			WorkerName        string `json:"worker_name"`
			MatchID           string `json:"match_id"`
			ReassignmentCount int32  `json:"reassignment_count"`
			ClientID          string `json:"client_id"`
		}{
			TaskID:            taskID,
			WorkerID:          nextCandidate.WorkerID,
			WorkerName:        nextCandidate.Name,
			MatchID:           match.MatchID,
			ReassignmentCount: reassignmentCount,
			ClientID:          clientID,
		})
		if err != nil {
			log.Printf("failed to marshal match.found payload: %v", err)
			return
		}

		if err := uc.repo.AddEvent(natsSubjectMatchFound, payload); err != nil {
			log.Printf("failed to publish match.found event: %v", err)
		}
	} else {
		log.Printf("all candidates exhausted for task %s", taskID)
		payload, err := json.Marshal(struct {
			TaskID string `json:"task_id"`
		}{
			TaskID: taskID,
		})
		if err != nil {
			log.Printf("failed to marshal match.failed payload: %v", err)
			return
		}

		if err := uc.repo.AddEvent("match.failed", payload); err != nil {
			log.Printf("failed to publish match.failed event: %v", err)
		}
	}
}
