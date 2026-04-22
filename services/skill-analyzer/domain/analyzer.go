package domain

import "strings"

var (
	backendSkills  = []string{"go", "golang", "python", "java", "rust", "c++", "php", "ruby", "node.js", "nodejs"}
	frontendSkills = []string{"react", "vue", "angular", "javascript", "typescript", "html", "css", "svelte"}
	devopsSkills   = []string{"kubernetes", "k8s", "docker", "terraform", "ansible", "ci/cd", "jenkins", "gitlab-ci", "helm"}
	knownSkills    = concatSkills(backendSkills, frontendSkills, devopsSkills)

	seniorKeywords  = []string{"senior", "lead", "principal", "architect", "experienced"}
	urgencyKeywords = []string{"urgent", "asap"}

	knownCities = []string{
		"moscow", "saint petersburg", "novosibirsk", "kazan", "ekaterinburg",
	}

	femaleKeywords = []string{"female"}
	maleKeywords   = []string{"male"}
)

func concatSkills(lists ...[]string) []string {
	var result []string
	for _, l := range lists {
		result = append(result, l...)
	}
	return result
}

func AnalyzeText(text string) AnalysisResult {
	lowered := strings.ToLower(text)

	return AnalysisResult{
		Requirements: ExtractSkills(lowered),
		Level:        DetectLevel(lowered),
		Urgency:      DetectUrgency(lowered),
		Category:     DetectCategory(lowered),
		GenderPref:   DetectGenderPref(lowered),
		City:         DetectCity(lowered),
	}
}

func ExtractSkills(text string) []string {
	var found []string
	for _, skill := range knownSkills {
		if strings.Contains(text, skill) {
			found = append(found, skill)
		}
	}
	return found
}

func DetectLevel(text string) string {
	for _, kw := range seniorKeywords {
		if strings.Contains(text, kw) {
			return "senior"
		}
	}
	return "middle"
}

func DetectUrgency(text string) bool {
	for _, kw := range urgencyKeywords {
		if strings.Contains(text, kw) {
			return true
		}
	}
	return false
}

func DetectCategory(text string) string {
	for _, skill := range devopsSkills {
		if strings.Contains(text, skill) {
			return "devops"
		}
	}
	for _, skill := range frontendSkills {
		if strings.Contains(text, skill) {
			return "frontend"
		}
	}
	for _, skill := range backendSkills {
		if strings.Contains(text, skill) {
			return "backend"
		}
	}
	return ""
}

func DetectGenderPref(text string) string {
	for _, kw := range femaleKeywords {
		if strings.Contains(text, kw) {
			return "F"
		}
	}
	for _, kw := range maleKeywords {
		if strings.Contains(text, kw) {
			return "M"
		}
	}
	return ""
}

func DetectCity(text string) string {
	for _, city := range knownCities {
		if strings.Contains(text, city) {
			return city
		}
	}
	return ""
}
