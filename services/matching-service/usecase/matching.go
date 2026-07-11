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
	searchBySkillsLimit   = 10
	natsSubjectMatchFound = "match.found"
	natsSubjectTaskFailed = "task.failed"
	maxReassignments      = 2
)

type MatchRepository interface {
	CreatePendingIfAbsent(taskID string) (matchID string, alreadyCompleted bool)

	CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string) bool

	GetByID(id string) (*domain.MatchResult, error)

	GetByTaskID(taskID string) (*domain.MatchResult, error)

	AddRejectedWorker(matchID, workerID string) bool

	AddEvent(payload []byte, subject string)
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
	GetCityByName(ctx context.Context, name string) (cityID string, lat, lon float64, err error)
	GetDistancesBatch(ctx context.Context, pairs []domain.CityPair) ([]float64, error)
}

type TaskStateManager interface {
	IncrementReassignment(ctx context.Context, taskID string) (int32, error)
	FailTask(ctx context.Context, taskID string) error
}

type MatchingUseCase struct {
	repo            MatchRepository
	analyzer        SkillAnalyzer
	searcher        WorkerSearcher
	ratings         RatingProvider
	geo             DistanceProvider
	taskMgr         TaskStateManager
	clientIDForTask map[string]string
}

func NewMatchingUseCase(repo MatchRepository, analyzer SkillAnalyzer, searcher WorkerSearcher, ratings RatingProvider, geo DistanceProvider) *MatchingUseCase {
	return &MatchingUseCase{
		repo:            repo,
		analyzer:        analyzer,
		searcher:        searcher,
		ratings:         ratings,
		geo:             geo,
		clientIDForTask: make(map[string]string),
	}
}

func (uc *MatchingUseCase) SetTaskStateManager(tm TaskStateManager) {
	uc.taskMgr = tm
}

func (uc *MatchingUseCase) SetClientIDForTask(taskID, clientID string) {
	if uc.clientIDForTask == nil {
		uc.clientIDForTask = make(map[string]string)
	}
	uc.clientIDForTask[taskID] = clientID
}

func (uc *MatchingUseCase) ProcessTaskCreated(taskID, description, city, clientID string) {
	ctx := context.Background()

	log.Printf("processing task.created: task_id=%s", taskID)

	uc.SetClientIDForTask(taskID, clientID)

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

	type ratedCandidate struct {
		workerID string
		name     string
		rating   float64
		distance float64
	}

	taskCityID, _, _, geoErr := uc.geo.GetCityByName(ctx, city)
	if geoErr != nil {
		log.Printf("failed to resolve city %q for task %s: %v (skipping distance tie-breaker)", city, taskID, geoErr)
		taskCityID = ""
	}

	var distancePairs []domain.CityPair
	var distanceIndices []int
	for i, w := range workers {
		if w.CityID == "" || taskCityID == "" {
			continue
		}
		distancePairs = append(distancePairs, domain.CityPair{FromID: taskCityID, ToID: w.CityID})
		distanceIndices = append(distanceIndices, i)
	}

	distances := make([]float64, len(workers))
	for i := range distances {
		distances[i] = math.MaxFloat64
	}
	if len(distancePairs) > 0 {
		batchDistances, err := uc.geo.GetDistancesBatch(ctx, distancePairs)
		if err != nil {
			log.Printf("failed to get distances batch for task %s: %v (using max distances)", taskID, err)
		} else {
			for i, idx := range distanceIndices {
				distances[idx] = batchDistances[i]
			}
		}
	}

	var candidates []ratedCandidate
	for i, w := range workers {
		rating, err := uc.ratings.GetAverageRating(ctx, w.ID)
		if err != nil {
			log.Printf("failed to get rating for worker %s: %v", w.ID, err)
			continue
		}
		candidates = append(candidates, ratedCandidate{
			workerID: w.ID,
			name:     w.Name,
			rating:   rating,
			distance: distances[i],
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
	log.Printf("best match for task %s: worker %s (%s) with rating %.2f, distance %.2f km",
		taskID, best.workerID, best.name, best.rating, best.distance)

	matchCandidates := make([]domain.MatchCandidate, len(candidates))
	for i, c := range candidates {
		matchCandidates[i] = domain.MatchCandidate{
			WorkerID: c.workerID,
			Name:     c.name,
			Score:    c.rating,
			Distance: c.distance,
		}
	}

	payload, err := json.Marshal(struct {
		TaskID            string `json:"task_id"`
		WorkerID          string `json:"worker_id"`
		WorkerName        string `json:"worker_name"`
		MatchID           string `json:"match_id"`
		ClientID          string `json:"client_id"`
		ReassignmentCount int32  `json:"reassignment_count"`
	}{
		TaskID:            taskID,
		WorkerID:          best.workerID,
		WorkerName:        best.name,
		MatchID:           matchID,
		ClientID:          clientID,
		ReassignmentCount: 0,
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

func (uc *MatchingUseCase) ProcessOfferRejection(taskID, workerID string) {
	ctx := context.Background()

	log.Printf("processing offer.rejected: task_id=%s, worker_id=%s", taskID, workerID)

	result, err := uc.repo.GetByTaskID(taskID)
	if err != nil {
		log.Printf("offer.rejected: match not found for task %s: %v", taskID, err)
		return
	}

	if !uc.repo.AddRejectedWorker(result.MatchID, workerID) {
		log.Printf("offer.rejected: worker %s already rejected for task %s, skipping (idempotent)", workerID, taskID)
		return
	}

	clientID := uc.clientIDForTask[taskID]

	count, err := uc.taskMgr.IncrementReassignment(ctx, taskID)
	if err != nil {
		log.Printf("offer.rejected: failed to increment reassignment for task %s: %v", taskID, err)
		return
	}

	next := result.NextCandidate()
	if next == nil || count > maxReassignments {
		uc.failTask(taskID, clientID)
		return
	}

	log.Printf("reassigning task %s to worker %s (%s), reassignment_count=%d", taskID, next.WorkerID, next.Name, count)

	payload, err := json.Marshal(struct {
		TaskID            string `json:"task_id"`
		WorkerID          string `json:"worker_id"`
		WorkerName        string `json:"worker_name"`
		MatchID           string `json:"match_id"`
		ClientID          string `json:"client_id"`
		ReassignmentCount int32  `json:"reassignment_count"`
	}{
		TaskID:            taskID,
		WorkerID:          next.WorkerID,
		WorkerName:        next.Name,
		MatchID:           result.MatchID,
		ClientID:          clientID,
		ReassignmentCount: count,
	})
	if err != nil {
		log.Printf("offer.rejected: failed to marshal match.found: %v", err)
		return
	}

	uc.repo.AddEvent(payload, natsSubjectMatchFound)
	log.Printf("published reassignment match.found for task %s to worker %s", taskID, next.WorkerID)
}

func (uc *MatchingUseCase) failTask(taskID, clientID string) {
	ctx := context.Background()

	log.Printf("failing task %s: all reassignments exhausted", taskID)

	if err := uc.taskMgr.FailTask(ctx, taskID); err != nil {
		log.Printf("failed to fail task %s: %v", taskID, err)
		return
	}

	payload, err := json.Marshal(struct {
		TaskID   string `json:"task_id"`
		ClientID string `json:"client_id"`
		Reason   string `json:"reason"`
	}{
		TaskID:   taskID,
		ClientID: clientID,
		Reason:   "all_reassignments_exhausted",
	})
	if err != nil {
		log.Printf("failed to marshal task.failed: %v", err)
		return
	}

	uc.repo.AddEvent(payload, natsSubjectTaskFailed)
	log.Printf("published task.failed for task %s", taskID)
}

func (uc *MatchingUseCase) GetMatchResult(matchID string) (*domain.MatchResult, error) {
	return uc.repo.GetByID(matchID)
}
