package domain

import "math"

const (
	earthRadiusKm = 6371.0
	degreesToRad  = math.Pi / 180.0
)

func Haversine(lat1, lon1, lat2, lon2 float64) float64 {
	dLat := (lat2 - lat1) * degreesToRad
	dLon := (lon2 - lon1) * degreesToRad

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*degreesToRad)*math.Cos(lat2*degreesToRad)*
			math.Sin(dLon/2)*math.Sin(dLon/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	return earthRadiusKm * c
}
