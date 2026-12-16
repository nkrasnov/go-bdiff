package rank

import (
	"fmt"
	"sort"
	"strings"

	"github.com/nkrasnov/go-bdiff/internal/ssa"
)

// ChangeKind classifies how a function changed across revisions.
type ChangeKind string

const (
	ChangeAdded   ChangeKind = "added"
	ChangeRemoved ChangeKind = "removed"
	ChangeRenamed ChangeKind = "renamed"
	ChangeChanged ChangeKind = "changed"
)

// ValueChange is a single added or removed constant or operator.
type ValueChange struct {
	ID    string // normalized identity, e.g. "const:untyped int:50"
	Sink  string // "condition", "duration", "url", "operator", "literal"
	Pos   string // file:line
	Added bool   // true if the value was added in head; false if removed
}

// Tier is the review-priority band assigned to a Finding.
type Tier string

const (
	TierMustReview Tier = "MUST REVIEW FIRST"
	TierVerify     Tier = "VERIFY BEHAVIOR"
	TierSkim       Tier = "SKIM"
)

// severity classifies a single behavioral signal.
type severity int

const (
	sevCritical severity = iota
	sevHigh
	sevMedium
)

// signal is a single behavioral signal together with its severity.
type signal struct {
	sev  severity
	text string
}

// Finding represents a ranked function surfaced for human review.
type Finding struct {
	FuncID       string
	FilePos      string
	Tier         Tier
	SortKey      int
	Reasons      []string
	Entrypoints  []string
	ChangeKind   ChangeKind
	ValueChanges []ValueChange
	Impact       ssa.ImpactBand
}

// Diff compares base and head function profiles and ranks behavioral deltas by
// risk and blast radius. Functions are matched by stable identity first, then
// by structural fingerprint so renames and moves keep their delta.
func Diff(baseMap, headMap map[string]*ssa.FuncProfile) []Finding {
	var findings []Finding

	matched := make(map[string]string) // baseID -> headID
	usedBase := make(map[string]bool)

	fpIndex := make(map[string][]string)
	for id, p := range baseMap {
		fpIndex[p.Fingerprint] = append(fpIndex[p.Fingerprint], id)
	}

	var unmatchedHead []string
	for id := range headMap {
		if _, ok := baseMap[id]; ok {
			matched[id] = id
			usedBase[id] = true
		} else {
			unmatchedHead = append(unmatchedHead, id)
		}
	}

	var stillUnmatchedHead []string
	for _, hid := range unmatchedHead {
		hp := headMap[hid]
		baseID := ""
		for _, bid := range fpIndex[hp.Fingerprint] {
			if !usedBase[bid] {
				baseID = bid
				break
			}
		}
		if baseID != "" {
			usedBase[baseID] = true
			matched[baseID] = hid
		} else {
			stillUnmatchedHead = append(stillUnmatchedHead, hid)
		}
	}

	for bid, hid := range matched {
		if f := diffPair(baseMap[bid], headMap[hid], bid != hid); f != nil {
			findings = append(findings, *f)
		}
	}
	for _, hid := range stillUnmatchedHead {
		findings = append(findings, addedFinding(headMap[hid]))
	}
	for bid := range baseMap {
		if !usedBase[bid] {
			findings = append(findings, removedFinding(baseMap[bid]))
		}
	}

	sortFindings(findings)
	return findings
}

func diffPair(base, head *ssa.FuncProfile, renamed bool) *Finding {
	sigs := delta(base, head)
	if renamed {
		sigs = append([]signal{{sevMedium, fmt.Sprintf("Renamed/moved from %s", base.ID)}}, sigs...)
	}

	vcs := diffValues(base, head)
	if s, ok := valueSignal(vcs); ok {
		sigs = append(sigs, s)
	}

	kind := ChangeChanged
	if renamed {
		kind = ChangeRenamed
	}
	return makeFinding(sigs, head, head.ID, head.FilePos, kind, vcs)
}

func delta(base, head *ssa.FuncProfile) []signal {
	var sigs []signal
	if diff := head.LoopGoroutines - base.LoopGoroutines; diff > 0 {
		sigs = append(sigs, signal{sevCritical, fmt.Sprintf("+%d goroutine(s) spawned inside loop", diff)})
	}
	if diff := head.SwallowedErrs - base.SwallowedErrs; diff > 0 {
		sigs = append(sigs, signal{sevCritical, fmt.Sprintf("+%d unchecked/swallowed error return(s)", diff)})
	}
	if diff := head.StateStores - base.StateStores; diff > 0 {
		sigs = append(sigs, signal{sevHigh, fmt.Sprintf("+%d pointer/field/global store(s)", diff)})
	}
	if diff := head.MapUpdates - base.MapUpdates; diff > 0 {
		sigs = append(sigs, signal{sevHigh, fmt.Sprintf("+%d map mutation(s)", diff)})
	}
	if diff := head.Panics - base.Panics; diff > 0 {
		sigs = append(sigs, signal{sevCritical, fmt.Sprintf("+%d panic site(s)", diff)})
	}
	if diff := head.Goroutines - base.Goroutines; diff > 0 {
		sigs = append(sigs, signal{sevHigh, fmt.Sprintf("+%d goroutine spawn(s)", diff)})
	}
	if diff := head.ChannelSends - base.ChannelSends; diff > 0 {
		sigs = append(sigs, signal{sevHigh, fmt.Sprintf("+%d channel send(s)", diff)})
	}

	for callee, count := range head.ExternalCalls {
		if count > base.ExternalCalls[callee] {
			sigs = append(sigs, signal{sevHigh, fmt.Sprintf("New external/interface call: %s", callee)})
		}
	}

	if diff := head.BranchCount - base.BranchCount; diff >= 3 {
		sigs = append(sigs, signal{sevMedium, fmt.Sprintf("Branch complexity surge (+%d conditionals)", diff)})
	}

	return sigs
}

func valueSignal(vcs []ValueChange) (signal, bool) {
	if len(vcs) == 0 {
		return signal{}, false
	}
	sev := sevHigh
	for _, vc := range vcs {
		switch vc.Sink {
		case "condition", "duration", "url":
			sev = sevCritical
		}
	}
	return signal{sev, fmt.Sprintf("%d value/operator change(s)", len(vcs))}, true
}

func addedFinding(head *ssa.FuncProfile) Finding {
	zero := &ssa.FuncProfile{ExternalCalls: map[string]int{}, ValueFacts: map[string]ssa.ValueFact{}}
	sigs := []signal{{sevMedium, "New function introduced"}}
	sigs = append(sigs, delta(zero, head)...)
	return *makeFinding(sigs, head, head.ID, head.FilePos, ChangeAdded, nil)
}

func removedFinding(base *ssa.FuncProfile) Finding {
	carried := base.SwallowedErrs + base.Panics + base.LoopGoroutines
	sev := sevMedium
	text := "Function removed"
	if carried > 0 {
		sev = sevCritical
		text = fmt.Sprintf("Function removed (carried %d risky signal(s))", carried)
	}
	sigs := []signal{{sev, text}}
	if len(base.Entrypoints) > 0 {
		sigs = append(sigs, signal{sevMedium, fmt.Sprintf("was reachable from %d entrypoint(s)", len(base.Entrypoints))})
	}
	return *makeFinding(sigs, base, base.ID, base.FilePos, ChangeRemoved, nil)
}

// makeFinding turns a set of signals into a ranked Finding, or nil if empty.
func makeFinding(sigs []signal, p *ssa.FuncProfile, id, filePos string, kind ChangeKind, vcs []ValueChange) *Finding {
	if len(sigs) == 0 {
		return nil
	}
	exposed := p.EntrypointKind != "" || len(p.Entrypoints) > 0
	tier, key := rankTier(sigs, exposed, p.Impact)
	reasons := make([]string, len(sigs))
	for i, s := range sigs {
		reasons[i] = s.text
	}
	return &Finding{
		FuncID:       id,
		FilePos:      filePos,
		Tier:         tier,
		SortKey:      key,
		Reasons:      reasons,
		Entrypoints:  p.Entrypoints,
		ChangeKind:   kind,
		ValueChanges: vcs,
		Impact:       p.Impact,
	}
}

// rankTier derives the review tier and an integer sort key from the severity of
// the signals, whether the function is entrypoint-reachable, and its impact band.
func rankTier(sigs []signal, exposed bool, impact ssa.ImpactBand) (Tier, int) {
	var maxSev severity = sevMedium
	sum := 0
	for _, s := range sigs {
		if s.sev < maxSev {
			maxSev = s.sev
		}
		sum += sevWeight(s.sev)
	}
	if sum > 500 {
		sum = 500
	}

	key := sum
	if exposed {
		key += 60
	}
	key += impactWeight(impact)

	var tier Tier
	switch {
	case maxSev == sevCritical:
		tier = TierMustReview
	case maxSev == sevHigh && exposed && impactRank(impact) >= 2:
		tier = TierMustReview
	case maxSev == sevHigh:
		tier = TierVerify
	case exposed:
		tier = TierVerify
	default:
		tier = TierSkim
	}

	switch tier {
	case TierMustReview:
		key += 2000
	case TierVerify:
		key += 1000
	}
	return tier, key
}

func sevWeight(s severity) int {
	switch s {
	case sevCritical:
		return 100
	case sevHigh:
		return 40
	default:
		return 10
	}
}

func impactWeight(b ssa.ImpactBand) int {
	switch b {
	case ssa.ImpactFoundation:
		return 60
	case ssa.ImpactHub:
		return 35
	case ssa.ImpactShared:
		return 15
	default:
		return 0
	}
}

func impactRank(b ssa.ImpactBand) int {
	switch b {
	case ssa.ImpactFoundation:
		return 3
	case ssa.ImpactHub:
		return 2
	case ssa.ImpactShared:
		return 1
	default:
		return 0
	}
}

func diffValues(base, head *ssa.FuncProfile) []ValueChange {
	var out []ValueChange
	for id, hf := range head.ValueFacts {
		if _, ok := base.ValueFacts[id]; !ok {
			out = append(out, ValueChange{ID: id, Sink: classifySink(id), Pos: hf.Pos, Added: true})
		}
	}
	for id, bf := range base.ValueFacts {
		if _, ok := head.ValueFacts[id]; !ok {
			out = append(out, ValueChange{ID: id, Sink: classifySink(id), Pos: bf.Pos, Added: false})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return sinkRank(out[i].Sink) < sinkRank(out[j].Sink)
	})
	return out
}

func classifySink(id string) string {
	if strings.HasPrefix(id, "binop:") {
		switch strings.TrimPrefix(id, "binop:") {
		case "==", "!=", "<", "<=", ">", ">=":
			return "condition"
		default:
			return "operator"
		}
	}
	rest := strings.TrimPrefix(id, "const:")
	if strings.Contains(rest, "time.Duration") {
		return "duration"
	}
	if strings.Contains(rest, "://") {
		return "url"
	}
	return "literal"
}

func sinkRank(sink string) int {
	switch sink {
	case "condition", "duration", "url":
		return 0
	case "operator":
		return 1
	default:
		return 2
	}
}

func sortFindings(findings []Finding) {
	sort.Slice(findings, func(i, j int) bool {
		if findings[i].SortKey != findings[j].SortKey {
			return findings[i].SortKey > findings[j].SortKey
		}
		return findings[i].FuncID < findings[j].FuncID
	})
}
