package usecase

import (
	"context"
	"encoding/json"
	"log"
	"sort"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

const (
	searchBySkillsLimit    = 10
	natsSubjectMatchFound  = "match.found"
	natsSubjectReassigned  = "task.reassigned"
)

type candidateWithRating struct {
	workerID string
	name     string
	rating   float64
	city     string
}

type MatchRepository interface {
	CreatePendingIfAbsent(taskID, clientID string) (matchID string, alreadyCompleted bool)

	CompleteWithEvent(matchID string, candidates []domain.MatchCandidate, payload []byte, subject string) bool

	GetByID(id string) (*domain.MatchResult, error)

	StoreCandidates(taskID string, candidates []domain.MatchCandidate)

	GetCandidates(taskID string) []domain.MatchCandidate

	GetMatchResultByTaskID(taskID string) (*domain.MatchResult, bool)

	MarkWorkerRejected(taskID, workerID string)

	GetNextCandidate(taskID string) (*domain.MatchCandidate, bool)

	AddOutboxEvent(subject string, payload []byte) string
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

type GeoGateway interface {
	GetDistancesBatch(ctx context.Context, cityFrom string, citiesTo []string) ([]float64, error)
}

type TaskServiceGateway interface {
	RecordRejection(ctx context.Context, taskID string) (count int32, limitReached bool, err error)
}

type MatchingUseCase struct {
	repo         MatchRepository
	analyzer     SkillAnalyzer
	searcher     WorkerSearcher
	ratings      RatingProvider
	geo          GeoGateway
	taskService  TaskServiceGateway
}

func NewMatchingUseCase(repo MatchRepository, analyzer SkillAnalyzer, searcher WorkerSearcher, ratings RatingProvider, geo GeoGateway, taskService TaskServiceGateway) *MatchingUseCase {
	return &MatchingUseCase{
		repo:        repo,
		analyzer:    analyzer,
		searcher:    searcher,
		ratings:     ratings,
		geo:         geo,
		taskService: taskService,
	}
}

func (uc *MatchingUseCase) ProcessTaskCreated(taskID, description, city, clientID string) {
	ctx := context.Background()

	log.Printf("processing task.created: task_id=%s", taskID)

	matchID, alreadyCompleted := uc.repo.CreatePendingIfAbsent(taskID, clientID)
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

	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].rating > candidates[j].rating
	})

	candidates = uc.applyGeoTiebreak(ctx, candidates, city)

	best := candidates[0]
	log.Printf("best match for task %s: worker %s (%s) with rating %.2f", taskID, best.workerID, best.name, best.rating)

	matchCandidates := make([]domain.MatchCandidate, len(candidates))
	for i, c := range candidates {
		matchCandidates[i] = domain.MatchCandidate{
			WorkerID: c.workerID,
			Name:     c.name,
			Score:    c.rating,
			City:     c.city,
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

	uc.repo.StoreCandidates(taskID, matchCandidates)
	log.Printf("completed match %s for task %s, cached %d candidates", matchID, taskID, len(matchCandidates))
}

func (uc *MatchingUseCase) applyGeoTiebreak(ctx context.Context, candidates []candidateWithRating, taskCity string) []candidateWithRating {
	if uc.geo == nil || taskCity == "" {
		return candidates
	}

	type ratingGroup struct {
		start     int
		end       int
		rating    float64
		hasGeo    bool
	}
	var groups []ratingGroup

	for i := 0; i < len(candidates); {
		group := ratingGroup{start: i, end: i + 1, rating: candidates[i].rating}
		j := i + 1
		for j < len(candidates) && candidates[j].rating == candidates[i].rating {
			group.end = j + 1
			j++
		}
		group.hasGeo = false
		for k := group.start; k < group.end; k++ {
			if candidates[k].city != "" {
				group.hasGeo = true
				break
			}
		}
		groups = append(groups, group)
		i = j
	}

	for gi := range groups {
		g := &groups[gi]
		if g.end-g.start <= 1 || !g.hasGeo {
			continue
		}

		citiesTo := make([]string, 0, g.end-g.start)
		for k := g.start; k < g.end; k++ {
			citiesTo = append(citiesTo, candidates[k].city)
		}

		distances, err := uc.geo.GetDistancesBatch(ctx, taskCity, citiesTo)
		if err != nil {
			log.Printf("geo tiebreak failed for task city %s: %v, skipping geo sort", taskCity, err)
			continue
		}

		type indexedDist struct {
			idx int
			dist float64
		}
		var dists []indexedDist
		for i, d := range distances {
			dists = append(dists, indexedDist{idx: g.start + i, dist: d})
		}
		sort.Slice(dists, func(a, b int) bool {
			return dists[a].dist < dists[b].dist
		})

		sorted := make([]candidateWithRating, len(dists))
		for i, d := range dists {
			sorted[i] = candidates[d.idx]
		}
		copy(candidates[g.start:g.end], sorted)
	}

	return candidates
}

func (uc *MatchingUseCase) FindMatch(taskID, description, city string) string {

	matchID, alreadyCompleted := uc.repo.CreatePendingIfAbsent(taskID, "")
	if !alreadyCompleted {
		uc.ProcessTaskCreated(taskID, description, city, "")
	}
	return matchID
}

func (uc *MatchingUseCase) GetMatchResult(matchID string) (*domain.MatchResult, error) {
	return uc.repo.GetByID(matchID)
}

type RejectionResult struct {
	Candidate       *domain.MatchCandidate
	ClientID        string
	Count           int32
	LimitReached    bool
}

func (uc *MatchingUseCase) ProcessRejection(taskID, workerID string) (*RejectionResult, error) {
	log.Printf("processing rejection: task_id=%s, worker_id=%s", taskID, workerID)

	result, ok := uc.repo.GetMatchResultByTaskID(taskID)
	if !ok {
		log.Printf("no match result found for task %s, skipping rejection", taskID)
		return nil, nil
	}

	uc.repo.MarkWorkerRejected(taskID, workerID)

	next, ok := uc.repo.GetNextCandidate(taskID)
	if !ok {
		log.Printf("no more candidates for task %s after rejecting worker %s", taskID, workerID)
		return nil, nil
	}

	res := &RejectionResult{
		Candidate: next,
		ClientID:  result.ClientID,
	}

	if uc.taskService == nil {
		log.Printf("task-service gateway not available, skipping reassignment count check for task %s", taskID)
		return res, nil
	}

	count, limitReached, err := uc.taskService.RecordRejection(context.Background(), taskID)
	if err != nil {
		log.Printf("failed to record rejection for task %s: %v", taskID, err)
		return nil, err
	}

	res.Count = count
	res.LimitReached = limitReached

	if limitReached {
		log.Printf("task %s reached max reassignment count (%d), skipping reassignment", taskID, count)
		return res, nil
	}

	log.Printf("next candidate for task %s: worker %s (%s) with score %.2f, attempt %d", taskID, next.WorkerID, next.Name, next.Score, count)
	return res, nil
}

func (uc *MatchingUseCase) GetNextCandidate(taskID string) (*domain.MatchCandidate, error) {
	next, ok := uc.repo.GetNextCandidate(taskID)
	if !ok {
		return nil, domain.NewMatchNotFound(taskID)
	}
	return next, nil
}

func (uc *MatchingUseCase) PublishReassigned(taskID, newWorkerID, newWorkerName, clientID string, reassignmentCount int32) {
	payload, err := json.Marshal(struct {
		TaskID            string `json:"task_id"`
		NewWorkerID       string `json:"new_worker_id"`
		NewWorkerName     string `json:"new_worker_name"`
		ReassignmentCount int32  `json:"reassignment_count"`
		ClientID          string `json:"client_id"`
	}{
		TaskID:            taskID,
		NewWorkerID:       newWorkerID,
		NewWorkerName:     newWorkerName,
		ReassignmentCount: reassignmentCount,
		ClientID:          clientID,
	})
	if err != nil {
		log.Printf("failed to marshal task.reassigned: %v", err)
		return
	}
	uc.repo.AddOutboxEvent(natsSubjectReassigned, payload)
	log.Printf("published task.reassigned for task %s, worker %s, attempt %d", taskID, newWorkerID, reassignmentCount)
}
