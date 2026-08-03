package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sort"

	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

const (
	natsSubjectTaskReassigned  = "task.reassigned"
	maxReassignmentCount       = 3
)

type DistancePair struct {
	FromCityID string
	ToCityID   string
}

type DistanceProvider interface {
	GetDistancesBatch(ctx context.Context, pairs []DistancePair) ([]float64, error)
}

type TaskInfo struct {
	ID                string
	ClientID          string
	City              string
	ReassignmentCount int32
}

type TaskClient interface {
	GetTask(ctx context.Context, taskID string) (*TaskInfo, error)
	IncrementReassignmentCount(ctx context.Context, taskID string) (int32, error)
	MarkFailed(ctx context.Context, taskID string) error
}

type ReassignmentUseCase struct {
	repo       MatchRepository
	taskClient TaskClient
	distances  DistanceProvider
}

func NewReassignmentUseCase(repo MatchRepository, taskClient TaskClient, distances DistanceProvider) *ReassignmentUseCase {
	return &ReassignmentUseCase{
		repo:       repo,
		taskClient: taskClient,
		distances:  distances,
	}
}

func (uc *ReassignmentUseCase) ProcessOfferRejected(taskID, rejectedWorkerID string) {
	ctx := context.Background()

	dedupKey := fmt.Sprintf("rejection:%s:%s", taskID, rejectedWorkerID)
	if !uc.repo.MarkRejectionProcessed(dedupKey) {
		log.Printf("duplicate rejection event for task %s worker %s, skipping", taskID, rejectedWorkerID)
		return
	}

	task, err := uc.taskClient.GetTask(ctx, taskID)
	if err != nil {
		log.Printf("failed to get task %s: %v", taskID, err)
		return
	}

	if task.ReassignmentCount >= maxReassignmentCount {
		log.Printf("task %s reached reassignment limit (%d), marking failed", taskID, task.ReassignmentCount)
		if err := uc.taskClient.MarkFailed(ctx, taskID); err != nil {
			log.Printf("failed to mark task %s as failed: %v", taskID, err)
		}
		return
	}

	originalMatch, err := uc.repo.GetFirstByTaskID(taskID)
	if err != nil {
		log.Printf("failed to get match for task %s: %v", taskID, err)
		return
	}

	remaining := filterCandidates(originalMatch.Candidates, rejectedWorkerID)
	if len(remaining) == 0 {
		log.Printf("no more candidates for task %s, marking failed", taskID)
		if err := uc.taskClient.MarkFailed(ctx, taskID); err != nil {
			log.Printf("failed to mark task %s as failed: %v", taskID, err)
		}
		return
	}

	ranked, err := uc.rankWithDistance(ctx, remaining, task.City)
	if err != nil {
		log.Printf("distance ranking failed for task %s, using rating order: %v", taskID, err)
		ranked = remaining
	}

	best := ranked[0]

	newCount, err := uc.taskClient.IncrementReassignmentCount(ctx, taskID)
	if err != nil {
		log.Printf("failed to increment reassignment count for task %s: %v", taskID, err)
		return
	}

	matchID := uc.repo.CreateNewMatch(taskID)

	matchFoundPayload, err := json.Marshal(struct {
		TaskID     string `json:"task_id"`
		WorkerID   string `json:"worker_id"`
		WorkerName string `json:"worker_name"`
		MatchID    string `json:"match_id"`
	}{
		TaskID:     taskID,
		WorkerID:   best.WorkerID,
		WorkerName: best.Name,
		MatchID:    matchID,
	})
	if err != nil {
		log.Printf("failed to marshal match.found for task %s: %v", taskID, err)
		return
	}

	taskReassignedPayload, err := json.Marshal(struct {
		TaskID        string `json:"task_id"`
		ClientID      string `json:"client_id"`
		NewWorkerName string `json:"new_worker_name"`
	}{
		TaskID:        taskID,
		ClientID:      task.ClientID,
		NewWorkerName: best.Name,
	})
	if err != nil {
		log.Printf("failed to marshal task.reassigned for task %s: %v", taskID, err)
		return
	}

	if !uc.repo.CompleteWithEvent(matchID, ranked, matchFoundPayload, natsSubjectMatchFound) {
		log.Printf("task %s: new match %s already completed, skipping", taskID, matchID)
		return
	}
	uc.repo.AddOutboxEvent(natsSubjectTaskReassigned, taskReassignedPayload)

	log.Printf("task %s reassigned to worker %s (attempt %d)", taskID, best.WorkerID, newCount)
}

func filterCandidates(candidates []domain.MatchCandidate, excludeWorkerID string) []domain.MatchCandidate {
	result := make([]domain.MatchCandidate, 0, len(candidates))
	for _, c := range candidates {
		if c.WorkerID != excludeWorkerID {
			result = append(result, c)
		}
	}
	return result
}

func (uc *ReassignmentUseCase) rankWithDistance(ctx context.Context, candidates []domain.MatchCandidate, taskCity string) ([]domain.MatchCandidate, error) {
	if len(candidates) <= 1 {
		return candidates, nil
	}

	type group struct {
		score      float64
		candidates []domain.MatchCandidate
	}

	var groups []group
	for _, c := range candidates {
		if len(groups) == 0 || groups[len(groups)-1].score != c.Score {
			groups = append(groups, group{score: c.Score, candidates: []domain.MatchCandidate{c}})
		} else {
			groups[len(groups)-1].candidates = append(groups[len(groups)-1].candidates, c)
		}
	}

	result := make([]domain.MatchCandidate, 0, len(candidates))
	for _, g := range groups {
		if len(g.candidates) == 1 {
			result = append(result, g.candidates...)
			continue
		}

		pairs := make([]DistancePair, len(g.candidates))
		for i, c := range g.candidates {
			pairs[i] = DistancePair{FromCityID: c.CityID, ToCityID: taskCity}
		}
		distances, err := uc.distances.GetDistancesBatch(ctx, pairs)
		if err != nil {
			return nil, err
		}

		type withDist struct {
			c    domain.MatchCandidate
			dist float64
		}
		wd := make([]withDist, len(g.candidates))
		for i, c := range g.candidates {
			wd[i] = withDist{c: c, dist: distances[i]}
		}
		sort.Slice(wd, func(i, j int) bool { return wd[i].dist < wd[j].dist })
		for _, w := range wd {
			result = append(result, w.c)
		}
	}
	return result, nil
}
