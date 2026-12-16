package rank

import (
	"strings"
	"testing"

	"github.com/nkrasnov/go-bdiff/internal/ssa"
)

func mkProfile(id, fp string, facts map[string]ssa.ValueFact) *ssa.FuncProfile {
	return &ssa.FuncProfile{
		ID:            id,
		Fingerprint:   fp,
		ValueFacts:    facts,
		ExternalCalls: map[string]int{},
	}
}

func findBySuffix(t *testing.T, findings []Finding, suffix string) *Finding {
	t.Helper()
	for i := range findings {
		if strings.HasSuffix(findings[i].FuncID, suffix) {
			return &findings[i]
		}
	}
	t.Fatalf("no finding with FuncID suffix %q", suffix)
	return nil
}

func TestDiffMatching(t *testing.T) {
	const5 := map[string]ssa.ValueFact{
		"const:untyped int:5": {ID: "const:untyped int:5", Pos: "base.go:10"},
	}
	const50 := map[string]ssa.ValueFact{
		"const:untyped int:50": {ID: "const:untyped int:50", Pos: "head.go:10"},
	}

	base := map[string]*ssa.FuncProfile{
		"pkg.Checkout":    mkProfile("pkg.Checkout", "fp-shared", const5),
		"pkg.ToBeRemoved": mkProfile("pkg.ToBeRemoved", "fp-removed", nil),
		"pkg.Unchanged":   mkProfile("pkg.Unchanged", "fp-unchanged", nil),
	}
	head := map[string]*ssa.FuncProfile{
		"pkg.ProcessOrder": mkProfile("pkg.ProcessOrder", "fp-shared", const50),
		"pkg.Added":        mkProfile("pkg.Added", "fp-added", nil),
		"pkg.Unchanged":    mkProfile("pkg.Unchanged", "fp-unchanged", nil),
	}

	findings := Diff(base, head)

	r := findBySuffix(t, findings, ".ProcessOrder")
	if r.ChangeKind != ChangeRenamed {
		t.Errorf("ProcessOrder ChangeKind = %q, want %q", r.ChangeKind, ChangeRenamed)
	}
	added, removed := 0, 0
	for _, vc := range r.ValueChanges {
		if vc.Added {
			added++
		} else {
			removed++
		}
	}
	if added != 1 || removed != 1 {
		t.Errorf("ProcessOrder value changes: want 1 added + 1 removed, got %d/%d: %+v", added, removed, r.ValueChanges)
	}

	if f := findBySuffix(t, findings, ".ToBeRemoved"); f.ChangeKind != ChangeRemoved {
		t.Errorf("ToBeRemoved ChangeKind = %q, want %q", f.ChangeKind, ChangeRemoved)
	}
	if f := findBySuffix(t, findings, ".Added"); f.ChangeKind != ChangeAdded {
		t.Errorf("Added ChangeKind = %q, want %q", f.ChangeKind, ChangeAdded)
	}

	for _, f := range findings {
		if f.FuncID == "pkg.Unchanged" {
			t.Errorf("Unchanged produced a finding: %+v", f)
		}
	}
}

func TestClassifySink(t *testing.T) {
	cases := []struct {
		id, want string
	}{
		{"binop:>", "condition"},
		{"binop:>=", "condition"},
		{"binop:+", "operator"},
		{"const:time.Duration:1000000000", "duration"},
		{`const:string:"http://example.com"`, "url"},
		{"const:untyped int:5", "literal"},
	}
	for _, c := range cases {
		if got := classifySink(c.id); got != c.want {
			t.Errorf("classifySink(%q) = %q, want %q", c.id, got, c.want)
		}
	}
}

func TestRankTier(t *testing.T) {
	cases := []struct {
		name    string
		sigs    []signal
		exposed bool
		impact  ssa.ImpactBand
		want    Tier
	}{
		{"critical always must", []signal{{sevCritical, "x"}}, false, ssa.ImpactLeaf, TierMustReview},
		{"high exposed hub -> must", []signal{{sevHigh, "x"}}, true, ssa.ImpactHub, TierMustReview},
		{"high internal -> verify", []signal{{sevHigh, "x"}}, false, ssa.ImpactLeaf, TierVerify},
		{"high exposed leaf -> verify", []signal{{sevHigh, "x"}}, true, ssa.ImpactLeaf, TierVerify},
		{"medium exposed -> verify", []signal{{sevMedium, "x"}}, true, ssa.ImpactLeaf, TierVerify},
		{"medium internal -> skim", []signal{{sevMedium, "x"}}, false, ssa.ImpactLeaf, TierSkim},
	}
	for _, c := range cases {
		tier, _ := rankTier(c.sigs, c.exposed, c.impact)
		if tier != c.want {
			t.Errorf("%s: rankTier = %q, want %q", c.name, tier, c.want)
		}
	}
}
