package gateway

import (
	"context"
	"fmt"
	"time"

	geov1 "github.com/sskorolev/freelance-marketplace/gen/geo/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const geoTimeout = 3 * time.Second

type GeoServiceGateway struct {
	client geov1.GeoServiceClient
}

func NewGeoServiceGateway(addr string) (*GeoServiceGateway, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("geo-service dial %s: %w", addr, err)
	}
	return &GeoServiceGateway{client: geov1.NewGeoServiceClient(conn)}, nil
}

// GetDistances returns distances from taskCityID to each worker city, in the same order as workerCityIDs.
// Returns (nil, nil) on timeout or unavailability — caller falls back to worker_id sort.
func (g *GeoServiceGateway) GetDistances(ctx context.Context, taskCityID string, workerCityIDs []string) ([]float64, error) {
	ctx, cancel := context.WithTimeout(ctx, geoTimeout)
	defer cancel()

	pairs := make([]*geov1.DistancePair, len(workerCityIDs))
	for i, wCityID := range workerCityIDs {
		pairs[i] = &geov1.DistancePair{CityFrom: taskCityID, CityTo: wCityID}
	}
	resp, err := g.client.GetDistancesBatch(ctx, &geov1.GetDistancesBatchRequest{Pairs: pairs})
	if err != nil {
		return nil, nil // degraded: caller falls back to worker_id sort
	}
	return resp.Distances, nil
}
