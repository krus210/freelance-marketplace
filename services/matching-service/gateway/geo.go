package gateway

import (
	"context"

	geov1 "github.com/sskorolev/freelance-marketplace/gen/geo/v1"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/domain"
)

type GeoGateway struct {
	client geov1.GeoServiceClient
}

func NewGeoGateway(client geov1.GeoServiceClient) *GeoGateway {
	return &GeoGateway{client: client}
}

func (g *GeoGateway) GetCityByName(ctx context.Context, name string) (string, float64, float64, error) {
	resp, err := g.client.GetCityByName(ctx, &geov1.GetCityByNameRequest{Name: name})
	if err != nil {
		return "", 0, 0, err
	}
	return resp.GetCityId(), resp.GetLatitude(), resp.GetLongitude(), nil
}

func (g *GeoGateway) GetDistancesBatch(ctx context.Context, pairs []domain.CityPair) ([]float64, error) {
	protoPairs := make([]*geov1.DistancePair, 0, len(pairs))
	for _, p := range pairs {
		protoPairs = append(protoPairs, &geov1.DistancePair{
			CityFrom: p.FromID,
			CityTo:   p.ToID,
		})
	}
	resp, err := g.client.GetDistancesBatch(ctx, &geov1.GetDistancesBatchRequest{Pairs: protoPairs})
	if err != nil {
		return nil, err
	}
	return resp.GetDistances(), nil
}
