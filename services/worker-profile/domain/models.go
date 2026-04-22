package domain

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

func (p *WorkerProfile) HasSkill(skill string) bool {
	for _, s := range p.Skills {
		if s == skill {
			return true
		}
	}
	return false
}

func (p *WorkerProfile) HasGeoData() bool {
	return p.CityName != "" && p.RegionName != ""
}
