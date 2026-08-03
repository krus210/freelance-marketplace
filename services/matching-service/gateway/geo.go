package gateway

import (
	"context"
	"math"

	geov1 "github.com/sskorolev/freelance-marketplace/gen/geo/v1"
)

type GeoGateway struct {
	client geov1.GeoServiceClient
}

func NewGeoGateway(client geov1.GeoServiceClient) *GeoGateway {
	return &GeoGateway{client: client}
}

func (g *GeoGateway) GetDistancesBatch(ctx context.Context, taskCity string, workerCities []string) ([]float64, error) {
	pairs := make([]*geov1.DistancePair, 0, len(workerCities))
	for _, wc := range workerCities {
		pairs = append(pairs, &geov1.DistancePair{
			CityFrom: taskCity,
			CityTo:   wc,
		})
	}

	resp, err := g.client.GetDistancesBatch(ctx, &geov1.GetDistancesBatchRequest{Pairs: pairs})
	if err != nil {
		return nil, err
	}

	distances := resp.GetDistances()
	result := make([]float64, len(workerCities))
	for i := range workerCities {
		if i < len(distances) {
			result[i] = distances[i]
		} else {
			result[i] = math.Inf(1)
		}
	}
	return result, nil
}
