package handler

import (
	"context"

	geov1 "github.com/sskorolev/freelance-marketplace/gen/geo/v1"
	"github.com/sskorolev/freelance-marketplace/services/geo-service/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type GeoUseCase interface {
	GetCity(id string) (*domain.City, error)
	ResolveCityByName(name string) (*domain.City, error)
	GetRegion(id string) (*domain.Region, error)
	GetTimezone(cityID string) (string, error)
	GetDistance(cityFromID, cityToID string) (float64, error)
	GetDistancesBatch(pairs []domain.CityPair) ([]float64, error)
}

type GeoHandler struct {
	geov1.UnimplementedGeoServiceServer
	uc GeoUseCase
}

func NewGeoHandler(uc GeoUseCase) *GeoHandler {
	return &GeoHandler{uc: uc}
}

func (h *GeoHandler) GetCity(_ context.Context, req *geov1.GetCityRequest) (*geov1.GetCityResponse, error) {
	city, err := h.uc.GetCity(req.GetCityId())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "city %q not found", req.GetCityId())
	}
	return cityToGetCityResponse(city), nil
}

func (h *GeoHandler) ResolveCityByName(_ context.Context, req *geov1.ResolveCityByNameRequest) (*geov1.ResolveCityByNameResponse, error) {
	city, err := h.uc.ResolveCityByName(req.GetCityName())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "city %q not found", req.GetCityName())
	}
	return &geov1.ResolveCityByNameResponse{
		CityId:    city.ID,
		Name:      city.Name,
		RegionId:  city.RegionID,
		Latitude:  city.Lat,
		Longitude: city.Lon,
	}, nil
}

func cityToGetCityResponse(city *domain.City) *geov1.GetCityResponse {
	return &geov1.GetCityResponse{
		CityId:    city.ID,
		Name:      city.Name,
		RegionId:  city.RegionID,
		Latitude:  city.Lat,
		Longitude: city.Lon,
	}
}

func (h *GeoHandler) GetRegion(_ context.Context, req *geov1.GetRegionRequest) (*geov1.GetRegionResponse, error) {
	region, err := h.uc.GetRegion(req.GetRegionId())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "region %q not found", req.GetRegionId())
	}
	return &geov1.GetRegionResponse{
		RegionId: region.ID,
		Name:     region.Name,
		Timezone: region.Timezone,
	}, nil
}

func (h *GeoHandler) GetTimezone(_ context.Context, req *geov1.GetTimezoneRequest) (*geov1.GetTimezoneResponse, error) {
	tz, err := h.uc.GetTimezone(req.GetCityId())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "city %q not found", req.GetCityId())
	}
	return &geov1.GetTimezoneResponse{
		CityId:   req.GetCityId(),
		Timezone: tz,
	}, nil
}

func (h *GeoHandler) GetDistance(_ context.Context, req *geov1.GetDistanceRequest) (*geov1.GetDistanceResponse, error) {
	dist, err := h.uc.GetDistance(req.GetCityFrom(), req.GetCityTo())
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "%v", err)
	}
	return &geov1.GetDistanceResponse{
		DistanceKm: dist,
	}, nil
}

func (h *GeoHandler) GetDistancesBatch(_ context.Context, req *geov1.GetDistancesBatchRequest) (*geov1.GetDistancesBatchResponse, error) {
	pairs := make([]domain.CityPair, 0, len(req.GetPairs()))
	for _, p := range req.GetPairs() {
		pairs = append(pairs, domain.CityPair{
			FromID: p.GetCityFrom(),
			ToID:   p.GetCityTo(),
		})
	}
	distances, err := h.uc.GetDistancesBatch(pairs)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "%v", err)
	}
	return &geov1.GetDistancesBatchResponse{Distances: distances}, nil
}
