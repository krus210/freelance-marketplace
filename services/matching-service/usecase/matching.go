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
	searchBySkillsLimit = 10
)

type MatchRepository interface {
	CreatePendingIfAbsent(taskID string, reassignmentCount int32) (matchID string, alreadyCompleted bool)
	CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string) bool
	GetByID(id string) (*domain.MatchResult, error)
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
	ResolveCityByName(ctx context.Context, cityName string) (string, error)
	GetDistancesBatch(ctx context.Context, pairs []domain.CityPair) ([]float64, error)
}

type MatchingUseCase struct {
	repo     MatchRepository
	analyzer SkillAnalyzer
	searcher WorkerSearcher
	ratings  RatingProvider
	geo      GeoProvider
}

type rankedCandidate struct {
	workerID   string
	name       string
	rating     float64
	distanceKm float64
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

func (uc *MatchingUseCase) ProcessTaskCreated(taskID, description, clientID, city string) {
	uc.processMatch(taskID, description, clientID, city, 0, nil, false)
}

func (uc *MatchingUseCase) ProcessTaskOfferRejected(event domain.TaskOfferRejectedEvent) {
	uc.processMatch(
		event.TaskID,
		event.Description,
		event.ClientID,
		event.City,
		event.ReassignmentCount,
		event.AttemptedWorkerIDs,
		true,
	)
}

func (uc *MatchingUseCase) processMatch(taskID, description, clientID, city string, reassignmentCount int32, attemptedWorkerIDs []string, publishNoneFound bool) {
	ctx := context.Background()

	log.Printf("processing match request: task_id=%s reassignment_count=%d", taskID, reassignmentCount)

	matchID, alreadyCompleted := uc.repo.CreatePendingIfAbsent(taskID, reassignmentCount)
	if alreadyCompleted {
		log.Printf("task %s already matched for reassignment_count=%d (match_id=%s), skipping", taskID, reassignmentCount, matchID)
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
	filteredWorkers := excludeAttemptedWorkers(workers, attemptedWorkerIDs)
	if len(filteredWorkers) == 0 {
		log.Printf("no workers found for task %s", taskID)
		if publishNoneFound {
			uc.publishMatchNoneFound(matchID, taskID, clientID, reassignmentCount)
		}
		return
	}
	log.Printf("found %d candidate workers for task %s", len(filteredWorkers), taskID)

	var candidates []rankedCandidate
	for _, w := range filteredWorkers {
		rating, err := uc.ratings.GetAverageRating(ctx, w.ID)
		if err != nil {
			log.Printf("failed to get rating for worker %s: %v", w.ID, err)
			continue
		}
		candidates = append(candidates, rankedCandidate{
			workerID:   w.ID,
			name:       w.Name,
			rating:     rating,
			distanceKm: math.Inf(1),
		})
	}

	if len(candidates) == 0 {
		log.Printf("no rated candidates for task %s", taskID)
		if publishNoneFound {
			uc.publishMatchNoneFound(matchID, taskID, clientID, reassignmentCount)
		}
		return
	}

	if hasRatingTie(candidates) {
		if err := uc.applyDistances(ctx, city, filteredWorkers, candidates); err != nil {
			log.Printf("failed to apply distances for task %s: %v", taskID, err)
			if publishNoneFound {
				uc.publishMatchNoneFound(matchID, taskID, clientID, reassignmentCount)
			}
			return
		}
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].rating == candidates[j].rating {
			if candidates[i].distanceKm == candidates[j].distanceKm {
				return candidates[i].workerID < candidates[j].workerID
			}
			return candidates[i].distanceKm < candidates[j].distanceKm
		}
		return candidates[i].rating > candidates[j].rating
	})

	best := candidates[0]
	log.Printf("best match for task %s: worker %s (%s) with rating %.2f and distance %.2f", taskID, best.workerID, best.name, best.rating, best.distanceKm)

	matchCandidates := make([]domain.MatchCandidate, len(candidates))
	for i, c := range candidates {
		matchCandidates[i] = domain.MatchCandidate{
			WorkerID:   c.workerID,
			Name:       c.name,
			Score:      c.rating,
			DistanceKm: c.distanceKm,
		}
	}

	payload, err := json.Marshal(domain.MatchFoundEvent{
		TaskID:            taskID,
		WorkerID:          best.workerID,
		WorkerName:        best.name,
		MatchID:           matchID,
		ClientID:          clientID,
		ReassignmentCount: reassignmentCount,
	})
	if err != nil {
		log.Printf("failed to marshal match.found: %v", err)
		return
	}

	if !uc.repo.CompleteWithEvent(matchID, matchCandidates, payload, domain.MatchFoundSubject) {
		log.Printf("task %s: match %s already completed by another handler, skipping", taskID, matchID)
		return
	}
	log.Printf("completed match %s for task %s", matchID, taskID)
}

func (uc *MatchingUseCase) FindMatch(taskID, description, city string) string {
	matchID, alreadyCompleted := uc.repo.CreatePendingIfAbsent(taskID, 0)
	if !alreadyCompleted {
		uc.ProcessTaskCreated(taskID, description, "", city)
	}
	return matchID
}

func (uc *MatchingUseCase) GetMatchResult(matchID string) (*domain.MatchResult, error) {
	return uc.repo.GetByID(matchID)
}

func excludeAttemptedWorkers(workers []domain.WorkerInfo, attemptedWorkerIDs []string) []domain.WorkerInfo {
	if len(attemptedWorkerIDs) == 0 {
		return workers
	}

	attempted := make(map[string]struct{}, len(attemptedWorkerIDs))
	for _, workerID := range attemptedWorkerIDs {
		attempted[workerID] = struct{}{}
	}

	filtered := make([]domain.WorkerInfo, 0, len(workers))
	for _, worker := range workers {
		if _, seen := attempted[worker.ID]; seen {
			continue
		}
		filtered = append(filtered, worker)
	}
	return filtered
}

func hasRatingTie(candidates []rankedCandidate) bool {
	if len(candidates) < 2 {
		return false
	}
	seen := make(map[float64]struct{}, len(candidates))
	for _, candidate := range candidates {
		if _, exists := seen[candidate.rating]; exists {
			return true
		}
		seen[candidate.rating] = struct{}{}
	}
	return false
}

func (uc *MatchingUseCase) applyDistances(ctx context.Context, city string, workers []domain.WorkerInfo, candidates []rankedCandidate) error {
	taskCityID, err := uc.geo.ResolveCityByName(ctx, city)
	if err != nil {
		return err
	}

	pairs := make([]domain.CityPair, 0, len(candidates))
	candidateIndexes := make([]int, 0, len(candidates))
	workerByID := make(map[string]domain.WorkerInfo, len(workers))
	for _, worker := range workers {
		workerByID[worker.ID] = worker
	}

	for i, candidate := range candidates {
		worker := workerByID[candidate.workerID]
		if worker.CityID == "" {
			continue
		}
		pairs = append(pairs, domain.CityPair{FromID: taskCityID, ToID: worker.CityID})
		candidateIndexes = append(candidateIndexes, i)
	}
	if len(pairs) == 0 {
		return nil
	}

	distances, err := uc.geo.GetDistancesBatch(ctx, pairs)
	if err != nil {
		return err
	}
	for i, distance := range distances {
		candidates[candidateIndexes[i]].distanceKm = distance
	}
	return nil
}

func (uc *MatchingUseCase) publishMatchNoneFound(matchID, taskID, clientID string, reassignmentCount int32) {
	payload, err := json.Marshal(domain.MatchNoneFoundEvent{
		TaskID:            taskID,
		ClientID:          clientID,
		ReassignmentCount: reassignmentCount,
	})
	if err != nil {
		log.Printf("failed to marshal match.none-found: %v", err)
		return
	}
	if !uc.repo.CompleteWithEvent(matchID, nil, payload, domain.MatchNoneFoundSubject) {
		log.Printf("task %s: no-match event for %s already completed by another handler, skipping", taskID, matchID)
	}
}
