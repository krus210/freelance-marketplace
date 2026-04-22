package gateway

import (
	"context"

	workerprofilev1 "github.com/sskorolev/freelance-marketplace/gen/worker-profile/v1"
	"github.com/sskorolev/freelance-marketplace/services/worker-facade/domain"
)

type ProfileGateway struct {
	client workerprofilev1.WorkerProfileServiceClient
}

func NewProfileGateway(client workerprofilev1.WorkerProfileServiceClient) *ProfileGateway {
	return &ProfileGateway{client: client}
}

func (g *ProfileGateway) GetProfile(ctx context.Context, workerID string) (*domain.WorkerProfile, error) {
	resp, err := g.client.GetProfile(ctx, &workerprofilev1.GetProfileRequest{WorkerId: workerID})
	if err != nil {
		return nil, err
	}
	p := resp.GetProfile()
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
	}, nil
}
