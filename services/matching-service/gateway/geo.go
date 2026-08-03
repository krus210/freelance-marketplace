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

func (g *GeoGateway) GetDistance(ctx context.Context, cityFromID, cityToID string) (float64, error) {
	resp, err := g.client.GetDistance(ctx, &geov1.GetDistanceRequest{
		CityFrom: cityFromID,
		CityTo:   cityToID,
	})
	if err != nil {
		return 0, err
	}
	return resp.GetDistanceKm(), nil
}
