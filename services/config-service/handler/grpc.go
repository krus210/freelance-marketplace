package handler

import (
	"context"

	configv1 "github.com/sskorolev/freelance-marketplace/gen/config/v1"
	"github.com/sskorolev/freelance-marketplace/services/config-service/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ConfigUseCase interface {
	GetFlag(name string) (*domain.FeatureFlag, error)
	IsEnabled(name string) (bool, error)
}

type ConfigHandler struct {
	configv1.UnimplementedConfigServiceServer
	uc ConfigUseCase
}

func NewConfigHandler(uc ConfigUseCase) *ConfigHandler {
	return &ConfigHandler{uc: uc}
}

func (h *ConfigHandler) GetFeatureFlag(_ context.Context, req *configv1.GetFeatureFlagRequest) (*configv1.GetFeatureFlagResponse, error) {
	flag, err := h.uc.GetFlag(req.GetFlagName())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "feature flag %q not found", req.GetFlagName())
	}
	return toProtoFlag(flag), nil
}

func (h *ConfigHandler) IsEnabled(_ context.Context, req *configv1.IsEnabledRequest) (*configv1.IsEnabledResponse, error) {
	enabled, err := h.uc.IsEnabled(req.GetFlagName())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "feature flag %q not found", req.GetFlagName())
	}
	return &configv1.IsEnabledResponse{Enabled: enabled}, nil
}

func toProtoFlag(f *domain.FeatureFlag) *configv1.GetFeatureFlagResponse {
	return &configv1.GetFeatureFlagResponse{
		FlagName: f.Name,
		Value:    f.Value,
		Enabled:  f.Enabled,
	}
}
