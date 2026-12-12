package rank

import (
	"fmt"
	"sort"
	"strings"

	"gtihub.com/nkrasnov/go-bdiff/internal/ssa"
)

// Finding represents a ranked function surfaced for human review.
type Finding struct {
	FuncID      string
	FilePos     string
	Score       float64
	Reasons     []string
	Entrypoints []string
}

// Diff compares base and head function profiles and ranks behavioral deltas by risk and blast radius.
func Diff(baseMap, headMap map[string]*ssa.FuncProfile) []Finding {
	var findings []Finding

	for id, head := range headMap {
		base, exists := baseMap[id]
		var deltaScore float64
		var reasons []string

		if !exists {
			deltaScore += 10
			reasons = append(reasons, "New function introduced")
			base = &ssa.FuncProfile{ExternalCalls: make(map[string]int)}
		}

		if diff := head.LoopGoroutines - base.LoopGoroutines; diff > 0 {
			deltaScore += float64(diff * 40)
			reasons = append(reasons, fmt.Sprintf("+%d goroutine(s) spawned inside loop", diff))
		}
		if diff := head.SwallowedErrs - base.SwallowedErrs; diff > 0 {
			deltaScore += float64(diff * 45)
			reasons = append(reasons, fmt.Sprintf("+%d unchecked/swallowed error return(s)", diff))
		}
		if diff := head.StateStores - base.StateStores; diff > 0 {
			deltaScore += float64(diff * 25)
			reasons = append(reasons, fmt.Sprintf("+%d pointer/field/global store(s)", diff))
		}
		if diff := head.MapUpdates - base.MapUpdates; diff > 0 {
			deltaScore += float64(diff * 25)
			reasons = append(reasons, fmt.Sprintf("+%d map mutation(s)", diff))
		}
		if diff := head.Panics - base.Panics; diff > 0 {
			deltaScore += float64(diff * 25)
			reasons = append(reasons, fmt.Sprintf("+%d panic site(s)", diff))
		}
		if diff := head.Goroutines - base.Goroutines; diff > 0 {
			deltaScore += float64(diff * 20)
			reasons = append(reasons, fmt.Sprintf("+%d goroutine spawn(s)", diff))
		}
		if diff := head.ChannelSends - base.ChannelSends; diff > 0 {
			deltaScore += float64(diff * 15)
			reasons = append(reasons, fmt.Sprintf("+%d channel send(s)", diff))
		}

		for callee, count := range head.ExternalCalls {
			if count > base.ExternalCalls[callee] {
				deltaScore += 30
				reasons = append(reasons, fmt.Sprintf("New external/interface call: %s", callee))
			}
		}

		if diff := head.BranchCount - base.BranchCount; diff >= 3 {
			deltaScore += 10
			reasons = append(reasons, fmt.Sprintf("Branch complexity surge (+%d conditionals)", diff))
		}

		if len(reasons) == 0 {
			continue
		}

		findings = append(findings, Finding{
			FuncID:      id,
			FilePos:     head.FilePos,
			Score:       deltaScore * blastMultiplier(head) * testDiscount(head),
			Reasons:     reasons,
			Entrypoints: head.Entrypoints,
		})
	}

	sortFindings(findings)
	return findings
}

func blastMultiplier(p *ssa.FuncProfile) float64 {
	if p.IsExported || p.Name == "main" {
		return 2.5
	}
	if len(p.Entrypoints) > 0 {
		m := 2.0 + float64(len(p.Entrypoints))*0.2
		if m > 3.0 {
			return 3.0
		}
		return m
	}
	return 1.0
}

func testDiscount(p *ssa.FuncProfile) float64 {
	if p.IsTest {
		return 0.2
	}
	return 1.0
}

func sortFindings(findings []Finding) {
	sort.Slice(findings, func(i, j int) bool {
		return findings[i].Score > findings[j].Score
	})
}

func formatLocs(locs []ssa.SignalLoc) string {
	if len(locs) == 0 {
		return ""
	}
	parts := make([]string, len(locs))
	for i, l := range locs {
		parts[i] = l.String()
	}
	return " [" + strings.Join(parts, ", ") + "]"
}
