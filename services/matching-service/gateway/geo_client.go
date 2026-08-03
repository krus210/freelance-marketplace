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

func (g *GeoGateway) GetDistances(ctx context.Context, pairs []domain.CityPair) ([]float64, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	protoPairs := make([]*geov1.DistancePair, len(pairs))
	for i, p := range pairs {
		protoPairs[i] = &geov1.DistancePair{CityFrom: p.From, CityTo: p.To}
	}
	resp, err := g.client.GetDistancesBatch(ctx, &geov1.GetDistancesBatchRequest{Pairs: protoPairs})
	if err != nil {
		return nil, err
	}
	return resp.GetDistances(), nil
}
