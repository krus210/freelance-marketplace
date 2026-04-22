package domain

type PortfolioItem struct {
	ID          string
	WorkerID    string
	Title       string
	Description string
	SkillsUsed  []string
	CompletedAt string
}
