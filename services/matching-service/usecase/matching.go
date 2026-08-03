package usecase

import (
	"context"
	"encoding/json"
	"log"
	"math"
	"sort"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

const (
	searchBySkillsLimit     = 10
	natsSubjectMatchFound   = "match.found"
	natsSubjectMatchNotFound = "match.not_found"
)

type MatchRepository interface {
	CreatePendingIfAbsent(taskID string) (matchID string, alreadyCompleted bool)

	CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string) bool

	GetByID(id string) (*domain.MatchResult, error)

	NextMatchID() string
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

type DistanceProvider interface {
	GetDistancesBatch(ctx context.Context, taskCity string, workerCities []string) ([]float64, error)
}

type MatchingUseCase struct {
	repo     MatchRepository
	analyzer SkillAnalyzer
	searcher WorkerSearcher
	ratings  RatingProvider
	distances DistanceProvider
}

func NewMatchingUseCase(repo MatchRepository, analyzer SkillAnalyzer, searcher WorkerSearcher, ratings RatingProvider, distances DistanceProvider) *MatchingUseCase {
	return &MatchingUseCase{
		repo:      repo,
		analyzer:  analyzer,
		searcher:  searcher,
		ratings:   ratings,
		distances: distances,
	}
}

func (uc *MatchingUseCase) ProcessTaskCreated(taskID, description, city string) {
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
	}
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
		})
	}

	if len(candidates) == 0 {
		log.Printf("no rated candidates for task %s", taskID)
		return
	}

	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].rating > candidates[j].rating
	})

	best := candidates[0]
	log.Printf("best match for task %s: worker %s (%s) with rating %.2f", taskID, best.workerID, best.name, best.rating)

	matchCandidates := make([]domain.MatchCandidate, len(candidates))
	for i, c := range candidates {
		matchCandidates[i] = domain.MatchCandidate{
			WorkerID: c.workerID,
			Name:     c.name,
			Score:    c.rating,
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

func (uc *MatchingUseCase) FindMatch(taskID, description, city string) string {

	matchID, alreadyCompleted := uc.repo.CreatePendingIfAbsent(taskID)
	if !alreadyCompleted {
		uc.ProcessTaskCreated(taskID, description, city)
	}
	return matchID
}

func (uc *MatchingUseCase) GetMatchResult(matchID string) (*domain.MatchResult, error) {
	return uc.repo.GetByID(matchID)
}

func (uc *MatchingUseCase) ProcessReassignment(taskID, description, city string, rejectedWorkerIDs []string) {
	ctx := context.Background()

	log.Printf("processing task.rejected: task_id=%s, reassignment with %d excluded workers", taskID, len(rejectedWorkerIDs))

	analysis, err := uc.analyzer.AnalyzeText(ctx, description)
	if err != nil {
		log.Printf("reassignment: failed to analyze text for task %s: %v", taskID, err)
		return
	}

	workers, err := uc.searcher.SearchBySkills(ctx, analysis.Requirements, searchBySkillsLimit)
	if err != nil {
		log.Printf("reassignment: failed to search workers for task %s: %v", taskID, err)
		return
	}

	rejectedSet := make(map[string]bool, len(rejectedWorkerIDs))
	for _, id := range rejectedWorkerIDs {
		rejectedSet[id] = true
	}

	var filtered []domain.WorkerInfo
	for _, w := range workers {
		if !rejectedSet[w.ID] {
			filtered = append(filtered, w)
		}
	}

	if len(filtered) == 0 {
		log.Printf("reassignment: no candidates remaining for task %s after exclusions", taskID)
		uc.publishMatchNotFound(taskID)
		return
	}

	type candidateWithRating struct {
		workerID string
		name     string
		rating   float64
		cityID   string
	}
	var candidates []candidateWithRating
	for _, w := range filtered {
		rating, err := uc.ratings.GetAverageRating(ctx, w.ID)
		if err != nil {
			log.Printf("reassignment: failed to get rating for worker %s: %v", w.ID, err)
			continue
		}
		candidates = append(candidates, candidateWithRating{
			workerID: w.ID,
			name:     w.Name,
			rating:   rating,
			cityID:   w.CityID,
		})
	}

	if len(candidates) == 0 {
		log.Printf("reassignment: no rated candidates for task %s", taskID)
		uc.publishMatchNotFound(taskID)
		return
	}

	workerCities := make([]string, len(candidates))
	for i, c := range candidates {
		workerCities[i] = c.cityID
	}

	distances, err := uc.distances.GetDistancesBatch(ctx, city, workerCities)
	if err != nil {
		log.Printf("reassignment: failed to get distances for task %s: %v, using infinity", taskID, err)
		distances = make([]float64, len(candidates))
		for i := range distances {
			distances[i] = math.Inf(1)
		}
	}

	for i := range distances {
		if distances[i] < 0 || distances[i] == 0 && workerCities[i] == "" {
			distances[i] = math.Inf(1)
		}
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].rating != candidates[j].rating {
			return candidates[i].rating > candidates[j].rating
		}
		return distances[i] < distances[j]
	})

	best := candidates[0]
	log.Printf("reassignment: best match for task %s: worker %s (%s) with rating %.2f", taskID, best.workerID, best.name, best.rating)

	matchID := uc.repo.NextMatchID()

	matchCandidates := make([]domain.MatchCandidate, len(candidates))
	for i, c := range candidates {
		matchCandidates[i] = domain.MatchCandidate{
			WorkerID: c.workerID,
			Name:     c.name,
			Score:    c.rating,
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
		log.Printf("reassignment: failed to marshal match.found: %v", err)
		return
	}

	if !uc.repo.CompleteWithEvent(matchID, matchCandidates, payload, natsSubjectMatchFound) {
		log.Printf("reassignment: match %s already completed, skipping", matchID)
		return
	}
	log.Printf("reassignment: completed match %s for task %s", matchID, taskID)
}

func (uc *MatchingUseCase) publishMatchNotFound(taskID string) {
	payload, err := json.Marshal(struct {
		TaskID string `json:"task_id"`
		Reason string `json:"reason"`
	}{
		TaskID: taskID,
		Reason: "no_candidates",
	})
	if err != nil {
		log.Printf("failed to marshal match.not_found: %v", err)
		return
	}

	matchID := uc.repo.NextMatchID()
	if !uc.repo.CompleteWithEvent(matchID, nil, payload, natsSubjectMatchNotFound) {
		log.Printf("match.not_found: match %s already completed, skipping", matchID)
		return
	}
	log.Printf("published match.not_found for task %s", taskID)
}
