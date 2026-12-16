package rank

import (
	"fmt"

	"github.com/nkrasnov/go-bdiff/internal/ssa"
)

// Scan evaluates a single snapshot of function profiles to surface high-risk behavioral hotspots.
func Scan(profiles map[string]*ssa.FuncProfile) []Finding {
	var findings []Finding

	for _, p := range profiles {
		var sigs []signal
		if p.LoopGoroutines > 0 {
			sigs = append(sigs, signal{sevCritical, fmt.Sprintf("%d goroutine(s) spawned inside loop", p.LoopGoroutines)})
		}
		if p.SwallowedErrs > 0 {
			sigs = append(sigs, signal{sevCritical, fmt.Sprintf("%d unchecked/swallowed error return(s)", p.SwallowedErrs)})
		}
		if p.Panics > 0 {
			sigs = append(sigs, signal{sevCritical, fmt.Sprintf("%d panic site(s)", p.Panics)})
		}
		if p.StateStores+p.MapUpdates >= 3 {
			total := p.StateStores + p.MapUpdates
			sigs = append(sigs, signal{sevHigh, fmt.Sprintf("Heavy state mutation (%d stores/map updates)", total)})
		}
		if len(p.ExternalCalls) >= 3 {
			sigs = append(sigs, signal{sevHigh, fmt.Sprintf("High external coupling (%d distinct external/interface calls)", len(p.ExternalCalls))})
		}
		if p.BranchCount >= 8 {
			sigs = append(sigs, signal{sevMedium, fmt.Sprintf("High branch complexity (%d conditionals)", p.BranchCount)})
		}

		if f := makeFinding(sigs, p, p.ID, p.FilePos, "", nil); f != nil {
			findings = append(findings, *f)
		}
	}

	sortFindings(findings)
	return findings
}
