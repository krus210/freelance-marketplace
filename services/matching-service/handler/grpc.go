package handler

import (
	"context"
	"errors"

	matchingv1 "github.com/sskorolev/freelance-marketplace/gen/matching/v1"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type MatchingUseCase interface {
	FindMatch(taskID, clientID, description, city string) string
	GetMatchResult(matchID string) (*domain.MatchResult, error)
}

type MatchingHandler struct {
	matchingv1.UnimplementedMatchingServiceServer
	uc MatchingUseCase
}

func NewMatchingHandler(uc MatchingUseCase) *MatchingHandler {
	return &MatchingHandler{uc: uc}
}

func (h *MatchingHandler) FindMatch(_ context.Context, req *matchingv1.FindMatchRequest) (*matchingv1.FindMatchResponse, error) {
	matchID := h.uc.FindMatch(req.GetTaskId(), req.GetClientId(), req.GetDescription(), req.GetCity())
	return &matchingv1.FindMatchResponse{MatchId: matchID}, nil
}

func (h *MatchingHandler) GetMatchResult(_ context.Context, req *matchingv1.GetMatchResultRequest) (*matchingv1.GetMatchResultResponse, error) {
	result, err := h.uc.GetMatchResult(req.GetMatchId())
	if err != nil {
		return nil, domainToGRPCError(err)
	}
	return toProtoMatchResult(result), nil
}

func domainToGRPCError(err error) error {
	var notFound *domain.ErrNotFound
	if errors.As(err, &notFound) {
		return status.Error(codes.NotFound, err.Error())
	}
	return status.Error(codes.Internal, err.Error())
}

func toProtoMatchResult(r *domain.MatchResult) *matchingv1.GetMatchResultResponse {
	candidates := make([]*matchingv1.MatchCandidate, 0, len(r.Candidates))
	for _, c := range r.Candidates {
		candidates = append(candidates, &matchingv1.MatchCandidate{
			WorkerId: c.WorkerID,
			Score:    c.Score,
			Name:     c.Name,
		})
	}
	return &matchingv1.GetMatchResultResponse{
		MatchId:    r.MatchID,
		TaskId:     r.TaskID,
		Candidates: candidates,
		Status:     r.Status,
	}
}
