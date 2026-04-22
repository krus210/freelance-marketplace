package domain

type AnalysisResult struct {
	Requirements []string
	Level        string
	Urgency      bool
	Category     string
	GenderPref   string
	City         string
}
