package domain

type Worker struct {
	ID             string
	Name           string
	Skills         []string
	CityID         string
	CityName       string
	RegionName     string
	Timezone       string
	Verified       bool
	PortfolioItems []PortfolioItem
}

func (w *Worker) IsVerified() bool {
	return w.Verified
}

type PortfolioItem struct {
	ID          string
	WorkerID    string
	Title       string
	Description string
	SkillsUsed  []string
}

type OfferRejectedEvent struct {
	TaskID   string
	WorkerID string
}

type WorkerProfile struct {
	ID         string
	Name       string
	Skills     []string
	CityID     string
	CityName   string
	RegionName string
	Timezone   string
	Email      string
	Phone      string
}
