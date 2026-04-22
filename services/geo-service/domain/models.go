package domain

type City struct {
	ID       string
	Name     string
	RegionID string
	Lat      float64
	Lon      float64
	Timezone string
}

type Region struct {
	ID       string
	Name     string
	Timezone string
}

type CityPair struct {
	FromID string
	ToID   string
}
