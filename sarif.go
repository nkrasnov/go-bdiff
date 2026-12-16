package bdiff

import (
	"encoding/json"
	"io"
	"strconv"
	"strings"
)

// SARIF (Static Analysis Results Interchange Format) output types. Only the
// fields go-bdiff needs are modeled; the result is a valid SARIF 2.1.0 document
// suitable for GitHub code scanning.

type sarifLog struct {
	Version string     `json:"version"`
	Schema  string     `json:"$schema"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string `json:"name"`
	InformationURI string `json:"informationUri,omitempty"`
}

type sarifResult struct {
	RuleID    string          `json:"ruleId"`
	Level     string          `json:"level"`
	Message   sarifMessage    `json:"message"`
	Locations []sarifLocation `json:"locations,omitempty"`
}

type sarifMessage struct {
	Text string `json:"text"`
}

type sarifLocation struct {
	PhysicalLocation sarifPhysicalLocation `json:"physicalLocation"`
}

type sarifPhysicalLocation struct {
	ArtifactLocation sarifArtifactLocation `json:"artifactLocation"`
	Region           sarifRegion           `json:"region,omitempty"`
}

type sarifArtifactLocation struct {
	URI string `json:"uri"`
}

type sarifRegion struct {
	StartLine int `json:"startLine,omitempty"`
}

func printSARIF(w io.Writer, findings []Finding) error {
	results := make([]sarifResult, 0, len(findings))
	for _, f := range findings {
		file, line := splitPos(f.Position)
		msg := f.Function
		if len(f.Reasons) > 0 {
			msg += ": " + strings.Join(f.Reasons, "; ")
		}
		results = append(results, sarifResult{
			RuleID:  sarifRuleID(f.Tier),
			Level:   sarifLevel(f.Tier),
			Message: sarifMessage{Text: msg},
			Locations: []sarifLocation{{
				PhysicalLocation: sarifPhysicalLocation{
					ArtifactLocation: sarifArtifactLocation{URI: file},
					Region:           sarifRegion{StartLine: line},
				},
			}},
		})
	}

	log := sarifLog{
		Version: "2.1.0",
		Schema:  "https://json.schemastore.org/sarif-2.1.0.json",
		Runs: []sarifRun{{
			Tool: sarifTool{Driver: sarifDriver{
				Name:           "go-bdiff",
				InformationURI: "https://github.com/nkrasnov/go-bdiff",
			}},
			Results: results,
		}},
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(log)
}

func sarifLevel(t Tier) string {
	switch t {
	case TierMustReview:
		return "error"
	case TierVerify:
		return "warning"
	default:
		return "note"
	}
}

func sarifRuleID(t Tier) string {
	switch t {
	case TierMustReview:
		return "must-review"
	case TierVerify:
		return "verify-behavior"
	default:
		return "skim"
	}
}

// splitPos splits a "file.go:line" position into its parts; line is 0 if absent
// or unparsable.
func splitPos(pos string) (string, int) {
	i := strings.LastIndex(pos, ":")
	if i < 0 {
		return pos, 0
	}
	line, err := strconv.Atoi(pos[i+1:])
	if err != nil {
		return pos, 0
	}
	return pos[:i], line
}
