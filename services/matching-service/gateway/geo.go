package gateway

import (
	"context"

	geov1 "github.com/sskorolev/freelance-marketplace/gen/geo/v1"
	"github.com/sskorolev/freelance-marketplace/services/matching-service/usecase"
)

type GeoGateway struct {
	client geov1.GeoServiceClient
}

func NewGeoGateway(client geov1.GeoServiceClient) *GeoGateway {
	return &GeoGateway{client: client}
}

func (g *GeoGateway) GetDistancesBatch(ctx context.Context, pairs []usecase.DistancePair) ([]float64, error) {
	protoPairs := make([]*geov1.DistancePair, len(pairs))
	for i, p := range pairs {
		protoPairs[i] = &geov1.DistancePair{
			CityFrom: p.FromCityID,
			CityTo:   p.ToCityID,
		}
	}
	resp, err := g.client.GetDistancesBatch(ctx, &geov1.GetDistancesBatchRequest{Pairs: protoPairs})
	if err != nil {
		return nil, err
	}
	return resp.GetDistances(), nil
}
