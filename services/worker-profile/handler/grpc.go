package handler

import (
	"context"

	workerprofilev1 "github.com/sskorolev/freelance-marketplace/gen/worker-profile/v1"
	"github.com/sskorolev/freelance-marketplace/services/worker-profile/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ProfileUseCase interface {
	GetProfile(id string) (*domain.WorkerProfile, error)
	UpdateProfile(profile *domain.WorkerProfile) error
	SearchByPersonalData(city, region string) ([]domain.WorkerProfile, error)
}

type GRPCHandler struct {
	workerprofilev1.UnimplementedWorkerProfileServiceServer
	uc ProfileUseCase
}

func NewGRPCHandler(uc ProfileUseCase) *GRPCHandler {
	return &GRPCHandler{uc: uc}
}

func (h *GRPCHandler) GetProfile(_ context.Context, req *workerprofilev1.GetProfileRequest) (*workerprofilev1.GetProfileResponse, error) {
	profile, err := h.uc.GetProfile(req.GetWorkerId())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "%s", err.Error())
	}
	return &workerprofilev1.GetProfileResponse{Profile: domainToProto(profile)}, nil
}

func (h *GRPCHandler) UpdateProfile(_ context.Context, req *workerprofilev1.UpdateProfileRequest) (*workerprofilev1.UpdateProfileResponse, error) {
	p := req.GetProfile()
	if p == nil || p.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "profile with id is required")
	}

	dp := protoToDomain(p)
	if err := h.uc.UpdateProfile(dp); err != nil {
		return nil, status.Errorf(codes.Internal, "%s", err.Error())
	}
	return &workerprofilev1.UpdateProfileResponse{Success: true}, nil
}

func (h *GRPCHandler) SearchByPersonalData(_ context.Context, req *workerprofilev1.SearchByPersonalDataRequest) (*workerprofilev1.SearchByPersonalDataResponse, error) {
	results, err := h.uc.SearchByPersonalData(req.GetCityName(), req.GetRegionName())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%s", err.Error())
	}

	protos := make([]*workerprofilev1.WorkerProfile, 0, len(results))
	for i := range results {
		protos = append(protos, domainToProto(&results[i]))
	}
	return &workerprofilev1.SearchByPersonalDataResponse{Profiles: protos}, nil
}

func domainToProto(p *domain.WorkerProfile) *workerprofilev1.WorkerProfile {
	return &workerprofilev1.WorkerProfile{
		Id:         p.ID,
		Name:       p.Name,
		Skills:     p.Skills,
		CityId:     p.CityID,
		CityName:   p.CityName,
		RegionName: p.RegionName,
		Timezone:   p.Timezone,
		Email:      p.Email,
		Phone:      p.Phone,
	}
}

func protoToDomain(p *workerprofilev1.WorkerProfile) *domain.WorkerProfile {
	return &domain.WorkerProfile{
		ID:         p.GetId(),
		Name:       p.GetName(),
		Skills:     p.GetSkills(),
		CityID:     p.GetCityId(),
		CityName:   p.GetCityName(),
		RegionName: p.GetRegionName(),
		Timezone:   p.GetTimezone(),
		Email:      p.GetEmail(),
		Phone:      p.GetPhone(),
	}
}
