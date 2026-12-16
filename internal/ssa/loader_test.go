package ssa

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func loadFixtures(t *testing.T) map[string]*FuncProfile {
	t.Helper()
	profiles, err := AnalyzeDir(context.Background(), filepath.Join("testdata", "fixtures"), ".")
	if err != nil {
		t.Fatalf("AnalyzeDir: %v", err)
	}
	return profiles
}

func profileBySuffix(t *testing.T, profiles map[string]*FuncProfile, suffix string) *FuncProfile {
	t.Helper()
	for id, p := range profiles {
		if strings.HasSuffix(id, suffix) {
			return p
		}
	}
	t.Fatalf("no function profile with suffix %q", suffix)
	return nil
}

func TestProfileSignals(t *testing.T) {
	profiles := loadFixtures(t)

	cases := []struct {
		id    string
		check func(*FuncProfile) bool
	}{
		{"SwallowedError", func(p *FuncProfile) bool { return p.SwallowedErrs >= 1 }},
		{"LoopGoroutine", func(p *FuncProfile) bool { return p.LoopGoroutines >= 1 && p.Goroutines >= 1 }},
		{"SpawnGoroutine", func(p *FuncProfile) bool { return p.Goroutines >= 1 && p.LoopGoroutines == 0 }},
		{"ChannelSend", func(p *FuncProfile) bool { return p.ChannelSends >= 1 }},
		{"StateMutation", func(p *FuncProfile) bool { return p.StateStores >= 1 }},
		{"MapUpdate", func(p *FuncProfile) bool { return p.MapUpdates >= 1 }},
		{"PanicSite", func(p *FuncProfile) bool { return p.Panics >= 1 }},
		{"ExternalCall", func(p *FuncProfile) bool { return len(p.ExternalCalls) >= 1 }},
		{"Branchy", func(p *FuncProfile) bool { return p.BranchCount >= 8 }},
	}

	for _, c := range cases {
		p := profileBySuffix(t, profiles, "."+c.id)
		if !c.check(p) {
			t.Errorf("%s did not match expectation: %+v", c.id, p)
		}
	}
}

func TestFingerprintAndValueFacts(t *testing.T) {
	profiles := loadFixtures(t)

	branchy := profileBySuffix(t, profiles, ".Branchy")
	if branchy.Fingerprint == "" {
		t.Error("Branchy has an empty structural fingerprint")
	}
	if len(branchy.ValueFacts) == 0 {
		t.Error("Branchy has no value facts (expected constants and comparisons)")
	}

	cloneA := profileBySuffix(t, profiles, ".CloneA")
	cloneB := profileBySuffix(t, profiles, ".CloneB")
	if cloneA.ID == cloneB.ID {
		t.Errorf("CloneA and CloneB should have distinct IDs, both are %q", cloneA.ID)
	}
	if cloneA.Fingerprint != cloneB.Fingerprint {
		t.Errorf("CloneA and CloneB fingerprints differ despite identical structure: %q vs %q",
			cloneA.Fingerprint, cloneB.Fingerprint)
	}
}

func TestStateMutationFalsePositive(t *testing.T) {
	profiles := loadFixtures(t)
	format := profileBySuffix(t, profiles, ".format")
	if format.StateStores != 0 {
		t.Errorf("format StateStores = %d, want 0 (fmt.Sprintf varargs packing is not mutation)", format.StateStores)
	}
}
