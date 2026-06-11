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
	searchBySkillsLimit    = 10
	SubjectMatchFound      = "match.found"
	SubjectMatchExhausted  = "match.exhausted"
)

type MatchRepository interface {
	CreatePendingIfAbsent(taskID string) (matchID string, alreadyCompleted bool)
	CreateAttemptPendingIfAbsent(taskID string, attempt int32) (matchID string, alreadyCompleted bool)
	CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string, clientID string, taskCityID string) bool
	GetByID(id string) (*domain.MatchResult, error)
	GetCandidatesByTaskID(taskID string) ([]domain.MatchCandidate, error)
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

type GeoDistanceProvider interface {
	GetDistances(ctx context.Context, taskCityID string, workerCityIDs []string) ([]float64, error)
}

type MatchingUseCase struct {
	repo     MatchRepository
	analyzer SkillAnalyzer
	searcher WorkerSearcher
	ratings  RatingProvider
	geo      GeoDistanceProvider // may be nil — degraded mode
}

func NewMatchingUseCase(repo MatchRepository, analyzer SkillAnalyzer, searcher WorkerSearcher, ratings RatingProvider, geo GeoDistanceProvider) *MatchingUseCase {
	return &MatchingUseCase{
		repo:     repo,
		analyzer: analyzer,
		searcher: searcher,
		ratings:  ratings,
		geo:      geo,
	}
}

func (uc *MatchingUseCase) ProcessTaskCreated(taskID, description, city, cityID, clientID string) {
	ctx := context.Background()

	log.Printf("processing task.created: task_id=%s", taskID)

	matchID, alreadyCompleted := uc.repo.CreatePendingIfAbsent(taskID)
	if alreadyCompleted {
		log.Printf("task %s already matched (match_id=%s), skipping", taskID, matchID)
		return
	}

	candidates, err := uc.buildCandidates(ctx, description, cityID)
	if err != nil {
		log.Printf("failed to build candidates for task %s: %v", taskID, err)
		return
	}

	if len(candidates) == 0 {
		log.Printf("no candidates for task %s, publishing match.exhausted", taskID)
		payload, _ := json.Marshal(map[string]string{
			"task_id":   taskID,
			"client_id": clientID,
		})
		uc.repo.CompleteWithEvent(matchID, nil, payload, SubjectMatchExhausted, clientID, cityID)
		return
	}

	payload := buildMatchFoundPayload(taskID, clientID, matchID, candidates[0], 0)
	if !uc.repo.CompleteWithEvent(matchID, candidates, payload, SubjectMatchFound, clientID, cityID) {
		log.Printf("task %s: match %s already completed by another handler, skipping", taskID, matchID)
		return
	}
	log.Printf("completed match %s for task %s, best candidate: %s", matchID, taskID, candidates[0].WorkerID)
}

// ProcessOfferDeclined dispatches the next candidate from the pre-computed snapshot.
func (uc *MatchingUseCase) ProcessOfferDeclined(taskID, clientID, taskCityID string, attempt int32) {
	matchID, alreadyCompleted := uc.repo.CreateAttemptPendingIfAbsent(taskID, attempt)
	if alreadyCompleted {
		log.Printf("task %s attempt %d already dispatched (match_id=%s), skipping", taskID, attempt, matchID)
		return
	}

	snapshot, err := uc.repo.GetCandidatesByTaskID(taskID)
	if err != nil {
		log.Printf("failed to get snapshot for task %s: %v", taskID, err)
		return
	}

	if int(attempt) >= len(snapshot) {
		log.Printf("snapshot exhausted for task %s at attempt %d (len=%d)", taskID, attempt, len(snapshot))
		payload, _ := json.Marshal(map[string]string{
			"task_id":   taskID,
			"client_id": clientID,
		})
		uc.repo.CompleteWithEvent(matchID, snapshot, payload, SubjectMatchExhausted, clientID, taskCityID)
		return
	}

	next := snapshot[attempt]
	payload := buildMatchFoundPayload(taskID, clientID, matchID, next, attempt)
	if !uc.repo.CompleteWithEvent(matchID, snapshot, payload, SubjectMatchFound, clientID, taskCityID) {
		log.Printf("task %s attempt %d: already completed, skipping", taskID, attempt)
		return
	}
	log.Printf("dispatched next candidate %s for task %s (attempt %d)", next.WorkerID, taskID, attempt)
}

func (uc *MatchingUseCase) FindMatch(taskID, description, city string) string {
	matchID, alreadyCompleted := uc.repo.CreatePendingIfAbsent(taskID)
	if !alreadyCompleted {
		uc.ProcessTaskCreated(taskID, description, city, "", "")
	}
	return matchID
}

func (uc *MatchingUseCase) GetMatchResult(matchID string) (*domain.MatchResult, error) {
	return uc.repo.GetByID(matchID)
}

func (uc *MatchingUseCase) buildCandidates(ctx context.Context, description, taskCityID string) ([]domain.MatchCandidate, error) {
	analysis, err := uc.analyzer.AnalyzeText(ctx, description)
	if err != nil {
		return nil, err
	}

	workers, err := uc.searcher.SearchBySkills(ctx, analysis.Requirements, searchBySkillsLimit)
	if err != nil {
		return nil, err
	}
	if len(workers) == 0 {
		return nil, nil
	}

	type rankedWorker struct {
		w      domain.WorkerInfo
		rating float64
	}
	ranked := make([]rankedWorker, 0, len(workers))
	for _, w := range workers {
		r, err := uc.ratings.GetAverageRating(ctx, w.ID)
		if err != nil {
			log.Printf("failed to get rating for worker %s: %v", w.ID, err)
			continue
		}
		ranked = append(ranked, rankedWorker{w: w, rating: r})
	}
	if len(ranked) == 0 {
		return nil, nil
	}

	sort.SliceStable(ranked, func(i, j int) bool {
		return ranked[i].rating > ranked[j].rating
	})

	// Geo tie-breaking: call geo-service once for all workers.
	var distances []float64
	if uc.geo != nil && taskCityID != "" {
		cityIDs := make([]string, len(ranked))
		for i, r := range ranked {
			cityIDs[i] = r.w.CityID
		}
		distances, _ = uc.geo.GetDistances(ctx, taskCityID, cityIDs)
	}

	workers2 := make([]domain.WorkerInfo, len(ranked))
	for i, r := range ranked {
		workers2[i] = r.w
	}
	if len(distances) == len(workers2) {
		return SortCandidatesByGeo(taskCityID, workers2, distances), nil
	}

	candidates := make([]domain.MatchCandidate, len(ranked))
	for i, r := range ranked {
		candidates[i] = domain.MatchCandidate{WorkerID: r.w.ID, Name: r.w.Name, Score: r.rating}
	}
	return candidates, nil
}

// SortCandidatesByGeo sorts workers by geo distance; workers with empty CityID sort last.
// distances must be the same length as workers.
func SortCandidatesByGeo(taskCityID string, workers []domain.WorkerInfo, distances []float64) []domain.MatchCandidate {
	type entry struct {
		w        domain.WorkerInfo
		distance float64
	}
	entries := make([]entry, len(workers))
	for i, w := range workers {
		d := math.MaxFloat64
		if w.CityID != "" && i < len(distances) {
			d = distances[i]
		}
		entries[i] = entry{w, d}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].distance != entries[j].distance {
			return entries[i].distance < entries[j].distance
		}
		return entries[i].w.ID < entries[j].w.ID
	})
	out := make([]domain.MatchCandidate, len(entries))
	for i, e := range entries {
		out[i] = domain.MatchCandidate{WorkerID: e.w.ID, Name: e.w.Name}
	}
	return out
}

func buildMatchFoundPayload(taskID, clientID, matchID string, candidate domain.MatchCandidate, attempt int32) []byte {
	b, _ := json.Marshal(map[string]interface{}{
		"task_id":     taskID,
		"worker_id":   candidate.WorkerID,
		"worker_name": candidate.Name,
		"match_id":    matchID,
		"client_id":   clientID,
		"attempt":     attempt,
	})
	return b
}
