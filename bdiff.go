// Package bdiff provides behavioral risk triage for Go code: it analyzes a
// codebase at the SSA level and ranks functions by review priority so a
// reviewer knows what to read first.
package bdiff

import (
	"context"
	"fmt"
	"io"

	"github.com/nkrasnov/go-bdiff/internal/rank"
	"github.com/nkrasnov/go-bdiff/internal/ssa"
)

// Tier is the review-priority band assigned to a Finding.
type Tier string

const (
	TierMustReview Tier = "MUST REVIEW FIRST"
	TierVerify     Tier = "VERIFY BEHAVIOR"
	TierSkim       Tier = "SKIM"
)

// Rank returns the ordering weight of the tier (higher is more urgent).
func (t Tier) Rank() int {
	switch t {
	case TierMustReview:
		return 3
	case TierVerify:
		return 2
	case TierSkim:
		return 1
	default:
		return 0
	}
}

// Format selects an output representation for Write.
type Format string

const (
	FormatText     Format = "text"
	FormatMarkdown Format = "markdown"
	FormatJSON     Format = "json"
	FormatSARIF    Format = "sarif"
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
	ID    string `json:"id"`    // normalized identity, e.g. "const:untyped int:50"
	Sink  string `json:"sink"`  // "condition", "duration", "url", "operator", "literal"
	Pos   string `json:"pos"`   // file:line
	Added bool   `json:"added"` // true if the value was added in head; false if removed
}

// Finding is one function surfaced for human review.
type Finding struct {
	Function     string        `json:"function"`               // fully qualified function identifier
	Position     string        `json:"position"`               // file:line of the function
	Tier         Tier          `json:"tier"`                   // review-priority band
	Reasons      []string      `json:"reasons"`                // human-readable behavioral signals
	Exposure     []string      `json:"exposure"`               // entrypoints that reach this function
	ChangeKind   ChangeKind    `json:"changeKind,omitempty"`   // added / removed / renamed / changed
	ValueChanges []ValueChange `json:"valueChanges,omitempty"` // constants and operators that changed
	Impact       string        `json:"impact,omitempty"`       // architectural centrality band
}

// Snapshot is a loaded and analyzed project state.
type Snapshot struct {
	profiles map[string]*ssa.FuncProfile
}

// Load analyzes the packages matching pattern under dir.
func Load(ctx context.Context, dir, pattern string) (*Snapshot, error) {
	profiles, err := ssa.AnalyzeDir(ctx, dir, pattern)
	if err != nil {
		return nil, err
	}
	return &Snapshot{profiles: profiles}, nil
}

// Diff ranks behavioral deltas between two snapshots.
func Diff(ctx context.Context, base, head *Snapshot) ([]Finding, error) {
	_ = ctx // analysis already happened in Load; ctx is kept for API symmetry
	return toFindings(rank.Diff(base.profiles, head.profiles)), nil
}

// Scan ranks hotspots in a single snapshot.
func Scan(ctx context.Context, snap *Snapshot) ([]Finding, error) {
	_ = ctx
	return toFindings(rank.Scan(snap.profiles)), nil
}

// Write renders findings in the given format.
func Write(w io.Writer, format Format, findings []Finding) error {
	switch format {
	case FormatMarkdown, "md":
		printMarkdown(w, findings)
	case FormatText:
		printText(w, findings)
	case FormatJSON:
		return printJSON(w, findings)
	case FormatSARIF:
		return printSARIF(w, findings)
	default:
		return fmt.Errorf("unknown format %q (expected text, markdown, json, or sarif)", format)
	}
	return nil
}

func toFindings(in []rank.Finding) []Finding {
	out := make([]Finding, len(in))
	for i, f := range in {
		out[i] = Finding{
			Function:     f.FuncID,
			Position:     f.FilePos,
			Tier:         Tier(f.Tier),
			Reasons:      f.Reasons,
			Exposure:     f.Entrypoints,
			ChangeKind:   ChangeKind(f.ChangeKind),
			ValueChanges: toValueChanges(f.ValueChanges),
			Impact:       string(f.Impact),
		}
	}
	return out
}

func toValueChanges(in []rank.ValueChange) []ValueChange {
	out := make([]ValueChange, len(in))
	for i, v := range in {
		out[i] = ValueChange{ID: v.ID, Sink: v.Sink, Pos: v.Pos, Added: v.Added}
	}
	return out
}
