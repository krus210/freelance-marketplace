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
	taskStatusFailed      = "failed"
)

type MatchRepository interface {
	CreatePendingIfAbsent(taskID string) (matchID string, alreadyCompleted bool)
	CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string) bool
	GetByID(id string) (*domain.MatchResult, error)
	GetByTaskID(taskID string) (*domain.MatchResult, error)
	AppendOutboxEvent(subject string, payload []byte)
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

type GeoService interface {
	GetDistancesBatch(ctx context.Context, pairs [][2]string) ([]float64, error)
}

type TaskService interface {
	RecordRejection(ctx context.Context, taskID, workerID string) (reassignmentCount int32, status string, err error)
}

type MatchingUseCase struct {
	repo     MatchRepository
	analyzer SkillAnalyzer
	searcher WorkerSearcher
	ratings  RatingProvider
	geo      GeoService
	taskSvc  TaskService
}

func NewMatchingUseCase(
	repo MatchRepository,
	analyzer SkillAnalyzer,
	searcher WorkerSearcher,
	ratings RatingProvider,
	geo GeoService,
	taskSvc TaskService,
) *MatchingUseCase {
	return &MatchingUseCase{repo: repo, analyzer: analyzer, searcher: searcher, ratings: ratings, geo: geo, taskSvc: taskSvc}
}

type candidateEntry struct {
	workerID   string
	name       string
	cityID     string
	rating     float64
	distanceKm float64
}

func (uc *MatchingUseCase) ProcessTaskCreated(taskID, description, city string) {
	ctx := context.Background()
	log.Printf("processing task.created: task_id=%s", taskID)

	matchID, alreadyCompleted := uc.repo.CreatePendingIfAbsent(taskID)
	if alreadyCompleted {
		log.Printf("task %s already matched, skipping", taskID)
		return
	}

	analysis, err := uc.analyzer.AnalyzeText(ctx, description)
	if err != nil {
		log.Printf("failed to analyze task %s: %v", taskID, err)
		return
	}

	workers, err := uc.searcher.SearchBySkills(ctx, analysis.Requirements, searchBySkillsLimit)
	if err != nil {
		log.Printf("failed to search workers for task %s: %v", taskID, err)
		return
	}
	if len(workers) == 0 {
		log.Printf("no workers found for task %s", taskID)
		return
	}

	candidates := make([]candidateEntry, 0, len(workers))
	for _, w := range workers {
		rating, err := uc.ratings.GetAverageRating(ctx, w.ID)
		if err != nil {
			log.Printf("failed to get rating for worker %s: %v", w.ID, err)
			continue
		}
		candidates = append(candidates, candidateEntry{
			workerID:   w.ID,
			name:       w.Name,
			cityID:     w.CityID,
			rating:     rating,
			distanceKm: math.Inf(1),
		})
	}
	if len(candidates) == 0 {
		log.Printf("no rated candidates for task %s", taskID)
		return
	}

	pairs := make([][2]string, len(candidates))
	for i, c := range candidates {
		pairs[i] = [2]string{c.cityID, city}
	}
	var distances []float64
	if uc.geo != nil {
		distances, err = uc.geo.GetDistancesBatch(ctx, pairs)
		if err != nil {
			log.Printf("geo unavailable for task %s, using rating-only sort: %v", taskID, err)
		}
	}
	if len(distances) > 0 {
		for i := range candidates {
			if i < len(distances) {
				candidates[i].distanceKm = distances[i]
			}
		}
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].rating != candidates[j].rating {
			return candidates[i].rating > candidates[j].rating
		}
		return candidates[i].distanceKm < candidates[j].distanceKm
	})

	best := candidates[0]
	log.Printf("best match for task %s: worker %s, rating=%.2f, distance=%.1fkm", taskID, best.workerID, best.rating, best.distanceKm)

	matchCandidates := make([]domain.MatchCandidate, len(candidates))
	for i, c := range candidates {
		matchCandidates[i] = domain.MatchCandidate{WorkerID: c.workerID, Name: c.name, Score: c.rating}
	}

	payload, err := json.Marshal(struct {
		TaskID     string `json:"task_id"`
		WorkerID   string `json:"worker_id"`
		WorkerName string `json:"worker_name"`
		MatchID    string `json:"match_id"`
	}{TaskID: taskID, WorkerID: best.workerID, WorkerName: best.name, MatchID: matchID})
	if err != nil {
		log.Printf("failed to marshal match.found for task %s: %v", taskID, err)
		return
	}

	if !uc.repo.CompleteWithEvent(matchID, matchCandidates, payload, natsSubjectMatchFound) {
		log.Printf("task %s: match %s already completed, skipping", taskID, matchID)
	}
}

func (uc *MatchingUseCase) ProcessOfferDeclined(taskID, workerID string) {
	ctx := context.Background()

	if uc.taskSvc == nil {
		log.Printf("ProcessOfferDeclined: taskSvc not configured, skipping task %s", taskID)
		return
	}

	count, taskStatus, err := uc.taskSvc.RecordRejection(ctx, taskID, workerID)
	if err != nil {
		log.Printf("ProcessOfferDeclined: failed to record rejection for task %s: %v", taskID, err)
		return
	}

	if taskStatus == taskStatusFailed {
		log.Printf("task %s failed after %d rejections", taskID, count)
		return
	}

	result, err := uc.repo.GetByTaskID(taskID)
	if err != nil {
		log.Printf("ProcessOfferDeclined: match result not found for task %s: %v", taskID, err)
		return
	}

	if int(count) >= len(result.Candidates) {
		log.Printf("ProcessOfferDeclined: candidates exhausted for task %s (count=%d, candidates=%d)", taskID, count, len(result.Candidates))
		return
	}

	next := result.Candidates[count]
	payload, err := json.Marshal(struct {
		TaskID     string `json:"task_id"`
		WorkerID   string `json:"worker_id"`
		WorkerName string `json:"worker_name"`
		MatchID    string `json:"match_id"`
	}{TaskID: taskID, WorkerID: next.WorkerID, WorkerName: next.Name, MatchID: result.MatchID})
	if err != nil {
		log.Printf("ProcessOfferDeclined: failed to marshal match.found for task %s: %v", taskID, err)
		return
	}

	uc.repo.AppendOutboxEvent(natsSubjectMatchFound, payload)
	log.Printf("reassigned task %s to worker %s (reassignment #%d)", taskID, next.WorkerID, count)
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
