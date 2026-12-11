package report

func tierLabel(score float64) string {
	if score >= 60 {
		return "MUST REVIEW FIRST"
	}
	if score >= 20 {
		return "VERIFY BEHAVIOR"
	}
	return "SKIM"
}
