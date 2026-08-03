package usecase

import (
	"fmt"

	"github.com/sskorolev/freelance-marketplace/services/geo-service/domain"
)

type GeoRepository interface {
	GetCity(id string) (*domain.City, error)
	ResolveCityByName(name string) (*domain.City, error)
	GetRegion(id string) (*domain.Region, error)
}

type GeoUseCase struct {
	repo GeoRepository
}

func NewGeoUseCase(repo GeoRepository) *GeoUseCase {
	return &GeoUseCase{repo: repo}
}

func (uc *GeoUseCase) GetCity(id string) (*domain.City, error) {
	return uc.repo.GetCity(id)
}

func (uc *GeoUseCase) ResolveCityByName(name string) (*domain.City, error) {
	return uc.repo.ResolveCityByName(name)
}

func (uc *GeoUseCase) GetRegion(id string) (*domain.Region, error) {
	return uc.repo.GetRegion(id)
}

func (uc *GeoUseCase) GetTimezone(cityID string) (string, error) {
	city, err := uc.repo.GetCity(cityID)
	if err != nil {
		return "", err
	}
	return city.Timezone, nil
}

func (uc *GeoUseCase) GetDistance(cityFromID, cityToID string) (float64, error) {
	from, err := uc.repo.GetCity(cityFromID)
	if err != nil {
		return 0, fmt.Errorf("origin: %w", err)
	}
	to, err := uc.repo.GetCity(cityToID)
	if err != nil {
		return 0, fmt.Errorf("destination: %w", err)
	}
	return domain.Haversine(from.Lat, from.Lon, to.Lat, to.Lon), nil
}

func (uc *GeoUseCase) GetDistancesBatch(pairs []domain.CityPair) ([]float64, error) {
	distances := make([]float64, 0, len(pairs))
	for _, pair := range pairs {
		d, err := uc.GetDistance(pair.FromID, pair.ToID)
		if err != nil {
			return nil, err
		}
		distances = append(distances, d)
	}
	return distances, nil
}
