package gateway

import (
	"context"

	geov1 "github.com/sskorolev/freelance-marketplace/gen/geo/v1"
)

type GeoGateway struct {
	client geov1.GeoServiceClient
}

func NewGeoGateway(client geov1.GeoServiceClient) *GeoGateway {
	return &GeoGateway{client: client}
}

func (g *GeoGateway) GetDistancesBatch(ctx context.Context, cityFrom string, citiesTo []string) ([]float64, error) {
	if len(citiesTo) == 0 {
		return nil, nil
	}
	pairs := make([]*geov1.DistancePair, len(citiesTo))
	for i, cityTo := range citiesTo {
		pairs[i] = &geov1.DistancePair{
			CityFrom: cityFrom,
			CityTo:   cityTo,
		}
	}
	resp, err := g.client.GetDistancesBatch(ctx, &geov1.GetDistancesBatchRequest{Pairs: pairs})
	if err != nil {
		return nil, err
	}
	return resp.GetDistances(), nil
}
