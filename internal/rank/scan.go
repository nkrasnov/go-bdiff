package rank

import (
	"fmt"

	"gtihub.com/nkrasnov/go-bdiff/internal/ssa"
)

// Scan evaluates a single snapshot of function profiles to surface high-risk behavioral hotspots.
func Scan(profiles map[string]*ssa.FuncProfile) []Finding {
	var findings []Finding

	for id, p := range profiles {
		var baseScore float64
		var reasons []string

		if p.LoopGoroutines > 0 {
			baseScore += float64(p.LoopGoroutines * 40)
			reasons = append(reasons, fmt.Sprintf("%d goroutine(s) spawned inside loop", p.LoopGoroutines))
		}
		if p.SwallowedErrs > 0 {
			baseScore += float64(p.SwallowedErrs * 45)
			reasons = append(reasons, fmt.Sprintf("%d unchecked/swallowed error return(s)", p.SwallowedErrs))
		}
		if p.Panics > 0 {
			baseScore += float64(p.Panics * 25)
			reasons = append(reasons, fmt.Sprintf("%d panic site(s)", p.Panics))
		}
		if p.StateStores+p.MapUpdates >= 3 {
			total := p.StateStores + p.MapUpdates
			baseScore += float64(total * 10)
			reasons = append(reasons, fmt.Sprintf("Heavy state mutation (%d stores/map updates)", total))
		}
		if len(p.ExternalCalls) >= 3 {
			baseScore += float64(len(p.ExternalCalls) * 10)
			reasons = append(reasons, fmt.Sprintf("High external coupling (%d distinct external/interface calls)", len(p.ExternalCalls)))
		}
		if p.BranchCount >= 8 {
			baseScore += 15
			reasons = append(reasons, fmt.Sprintf("High branch complexity (%d conditionals)", p.BranchCount))
		}

		if len(reasons) == 0 {
			continue
		}

		findings = append(findings, Finding{
			FuncID:      id,
			FilePos:     p.FilePos,
			Score:       baseScore * blastMultiplier(p) * testDiscount(p),
			Reasons:     reasons,
			Entrypoints: p.Entrypoints,
		})
	}

	sortFindings(findings)
	return findings
}
