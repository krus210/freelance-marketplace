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

func (g *GeoGateway) ResolveCityByName(ctx context.Context, cityName string) (string, error) {
	resp, err := g.client.ResolveCityByName(ctx, &geov1.ResolveCityByNameRequest{CityName: cityName})
	if err != nil {
		return "", err
	}
	return resp.GetCityId(), nil
}

func (g *GeoGateway) GetDistancesBatch(ctx context.Context, pairs []domain.CityPair) ([]float64, error) {
	reqPairs := make([]*geov1.DistancePair, 0, len(pairs))
	for _, pair := range pairs {
		reqPairs = append(reqPairs, &geov1.DistancePair{
			CityFrom: pair.FromID,
			CityTo:   pair.ToID,
		})
	}
	resp, err := g.client.GetDistancesBatch(ctx, &geov1.GetDistancesBatchRequest{Pairs: reqPairs})
	if err != nil {
		return nil, err
	}
	return resp.GetDistances(), nil
}
