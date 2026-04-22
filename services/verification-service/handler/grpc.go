package handler

import (
	"context"

	verificationv1 "github.com/sskorolev/freelance-marketplace/gen/verification/v1"
	"github.com/sskorolev/freelance-marketplace/services/verification-service/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type VerificationUseCase interface {
	GetStatus(workerID string) (*domain.VerificationRecord, error)
	Verify(workerID, docType, docID string) (*domain.VerificationRecord, error)
}

type GRPCHandler struct {
	verificationv1.UnimplementedVerificationServiceServer
	uc VerificationUseCase
}

func NewGRPCHandler(uc VerificationUseCase) *GRPCHandler {
	return &GRPCHandler{uc: uc}
}

func (h *GRPCHandler) GetVerificationStatus(_ context.Context, req *verificationv1.GetVerificationStatusRequest) (*verificationv1.GetVerificationStatusResponse, error) {
	rec, err := h.uc.GetStatus(req.GetWorkerId())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "worker %s not found", req.GetWorkerId())
	}
	return toProtoStatus(rec), nil
}

func (h *GRPCHandler) VerifyIdentity(_ context.Context, req *verificationv1.VerifyIdentityRequest) (*verificationv1.VerifyIdentityResponse, error) {
	if req.GetWorkerId() == "" || req.GetDocumentType() == "" || req.GetDocumentId() == "" {
		return nil, status.Error(codes.InvalidArgument, "worker_id, document_type, and document_id are required")
	}

	rec, err := h.uc.Verify(req.GetWorkerId(), req.GetDocumentType(), req.GetDocumentId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "verification failed: %v", err)
	}
	return toProtoVerify(rec), nil
}

func toProtoStatus(rec *domain.VerificationRecord) *verificationv1.GetVerificationStatusResponse {
	return &verificationv1.GetVerificationStatusResponse{
		WorkerId:   rec.WorkerID,
		Verified:   rec.Verified,
		VerifiedAt: rec.VerifiedAt,
		Method:     rec.Method,
	}
}

func toProtoVerify(rec *domain.VerificationRecord) *verificationv1.VerifyIdentityResponse {
	return &verificationv1.VerifyIdentityResponse{
		Success:    true,
		VerifiedAt: rec.VerifiedAt,
	}
}
