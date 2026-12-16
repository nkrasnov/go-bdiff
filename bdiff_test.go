package bdiff

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestScanAndWrite(t *testing.T) {
	snap, err := Load(context.Background(), "internal/ssa/testdata/fixtures", ".")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	findings, err := Scan(context.Background(), snap)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(findings) == 0 {
		t.Fatal("Scan returned no findings for the fixture package")
	}

	var buf bytes.Buffer
	if err := Write(&buf, FormatText, findings); err != nil {
		t.Fatalf("Write: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "SwallowedError") {
		t.Errorf("text output missing SwallowedError:\n%s", out)
	}
	if !strings.Contains(out, "MUST REVIEW FIRST") {
		t.Errorf("text output missing MUST REVIEW FIRST tier:\n%s", out)
	}
}

func TestDiffIdentical(t *testing.T) {
	snap, err := Load(context.Background(), "internal/ssa/testdata/fixtures", ".")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	findings, err := Diff(context.Background(), snap, snap)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if len(findings) != 0 {
		t.Errorf("diffing a snapshot against itself should yield no findings, got %d", len(findings))
	}
}

func TestWriteFormats(t *testing.T) {
	findings := []Finding{
		{
			Function:   "pkg.Foo",
			Position:   "foo.go:42",
			Tier:       TierMustReview,
			Reasons:    []string{"+1 unchecked/swallowed error return(s)"},
			Exposure:   []string{"pkg.Handler"},
			ChangeKind: ChangeChanged,
			Impact:     "hub",
			ValueChanges: []ValueChange{
				{ID: "const:untyped int:5", Sink: "literal", Pos: "foo.go:42", Added: true},
			},
		},
	}

	var buf bytes.Buffer
	if err := Write(&buf, FormatJSON, findings); err != nil {
		t.Fatalf("Write json: %v", err)
	}
	var decoded []Finding
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid JSON output: %v\n%s", err, buf.String())
	}
	if len(decoded) != 1 || decoded[0].Function != "pkg.Foo" || decoded[0].Tier != TierMustReview {
		t.Errorf("JSON roundtrip mismatch: %+v", decoded)
	}

	buf.Reset()
	if err := Write(&buf, FormatSARIF, findings); err != nil {
		t.Fatalf("Write sarif: %v", err)
	}
	var sarifOut map[string]any
	if err := json.Unmarshal(buf.Bytes(), &sarifOut); err != nil {
		t.Fatalf("invalid SARIF output: %v\n%s", err, buf.String())
	}
	if sarifOut["version"] != "2.1.0" {
		t.Errorf("SARIF version = %v, want 2.1.0", sarifOut["version"])
	}
}
