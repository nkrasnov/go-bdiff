package ssa

import "testing"

func TestEntrypointLabel(t *testing.T) {
	profiles := loadFixtures(t)

	cases := []struct {
		suffix string
		want   string
	}{
		{".HTTPHandler", "http"},
		{".handleGet", "http"},
		{".SwallowedError", "exported"},
	}
	for _, c := range cases {
		p := profileBySuffix(t, profiles, c.suffix)
		if p.EntrypointKind != c.want {
			t.Errorf("%s EntrypointKind = %q, want %q", c.suffix, p.EntrypointKind, c.want)
		}
	}
}

func TestImpactBand(t *testing.T) {
	cases := []struct {
		fanIn int
		want  ImpactBand
	}{
		{0, ImpactLeaf},
		{1, ImpactLeaf},
		{2, ImpactShared},
		{5, ImpactShared},
		{6, ImpactHub},
		{19, ImpactHub},
		{20, ImpactFoundation},
		{50, ImpactFoundation},
	}
	for _, c := range cases {
		if got := impactBand(c.fanIn); got != c.want {
			t.Errorf("impactBand(%d) = %q, want %q", c.fanIn, got, c.want)
		}
	}
}
