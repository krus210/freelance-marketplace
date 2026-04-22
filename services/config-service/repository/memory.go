package repository

import (
	"fmt"

	"github.com/sskorolev/freelance-marketplace/services/config-service/domain"
)

type MemoryRepository struct {
	flags map[string]domain.FeatureFlag
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		flags: map[string]domain.FeatureFlag{
			"matching_v2":           {Name: "matching_v2", Value: "true", Enabled: true},
			"notifications_enabled": {Name: "notifications_enabled", Value: "true", Enabled: true},
			"geo_filtering":         {Name: "geo_filtering", Value: "true", Enabled: true},
			"batch_mode":            {Name: "batch_mode", Value: "false", Enabled: false},
		},
	}
}

func (r *MemoryRepository) GetFlag(name string) (*domain.FeatureFlag, error) {
	flag, ok := r.flags[name]
	if !ok {
		return nil, fmt.Errorf("feature flag %q not found", name)
	}
	return &flag, nil
}

func (r *MemoryRepository) IsEnabled(name string) (bool, error) {
	flag, ok := r.flags[name]
	if !ok {
		return false, fmt.Errorf("feature flag %q not found", name)
	}
	return flag.Enabled, nil
}
