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

// GetDistancesBatch returns distances (km) for each (cityFrom, cityTo) pair.
func (g *GeoGateway) GetDistancesBatch(ctx context.Context, pairs [][2]string) ([]float64, error) {
	distPairs := make([]*geov1.DistancePair, 0, len(pairs))
	for _, p := range pairs {
		distPairs = append(distPairs, &geov1.DistancePair{CityFrom: p[0], CityTo: p[1]})
	}
	resp, err := g.client.GetDistancesBatch(ctx, &geov1.GetDistancesBatchRequest{Pairs: distPairs})
	if err != nil {
		return nil, err
	}
	return resp.GetDistances(), nil
}
