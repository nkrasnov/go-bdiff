package bdiff

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

const reportTitle = "Behavioral Risk Triage"

// valueChangeLines formats value changes, capped at maxLines.
func valueChangeLines(vcs []ValueChange, maxLines int) []string {
	if len(vcs) == 0 {
		return nil
	}
	lines := []string{"   Value changes:"}
	for i, vc := range vcs {
		if i >= maxLines {
			lines = append(lines, fmt.Sprintf("      … and %d more", len(vcs)-i))
			break
		}
		dir := "-"
		if vc.Added {
			dir = "+"
		}
		loc := ""
		if vc.Pos != "" {
			loc = " @ " + vc.Pos
		}
		lines = append(lines, fmt.Sprintf("      %s %s (%s)%s", dir, vc.ID, vc.Sink, loc))
	}
	return lines
}

func printJSON(w io.Writer, findings []Finding) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(findings)
}

func printText(w io.Writer, findings []Finding) {
	if len(findings) == 0 {
		fmt.Fprintf(w, "=== %s ===\nNo behavioral risks detected.\n", reportTitle)
		return
	}

	fmt.Fprintf(w, "\n=== %s (%d functions flagged) ===\n\n", reportTitle, len(findings))
	for i, f := range findings {
		header := fmt.Sprintf("%d. [%s] %s (%s)", i+1, f.Tier, f.Function, f.Position)
		if f.ChangeKind != "" {
			header += fmt.Sprintf(" [%s]", f.ChangeKind)
		}
		fmt.Fprintln(w, header)
		for _, r := range f.Reasons {
			fmt.Fprintf(w, "   - %s\n", r)
		}
		if len(f.Exposure) > 0 {
			limit := min(len(f.Exposure), 3)
			fmt.Fprintf(w, "   - Blast radius (%d entrypoints): %s\n", len(f.Exposure), strings.Join(f.Exposure[:limit], ", "))
		}
		if f.Impact != "" {
			fmt.Fprintf(w, "   - Impact: %s\n", f.Impact)
		}
		for _, l := range valueChangeLines(f.ValueChanges, 5) {
			fmt.Fprintln(w, l)
		}
		fmt.Fprintln(w)
	}
}

func printMarkdown(w io.Writer, findings []Finding) {
	fmt.Fprintf(w, "## %s\n\n", reportTitle)
	if len(findings) == 0 {
		fmt.Fprintln(w, "No behavioral risks detected.")
		return
	}

	fmt.Fprintln(w, "| Priority | Change | Function | Location | Behavioral Signals | Blast Radius |")
	fmt.Fprintln(w, "| :--- | :--- | :--- | :--- | :--- | :--- |")
	for _, f := range findings {
		signals := strings.Join(f.Reasons, "; ")
		if len(f.ValueChanges) > 0 {
			signals += fmt.Sprintf("; %d value change(s)", len(f.ValueChanges))
		}
		blast := "Internal only"
		if len(f.Exposure) > 0 {
			limit := len(f.Exposure)
			if limit > 3 {
				limit = 3
			}
			blast = fmt.Sprintf("%d entrypoints (`%s`)", len(f.Exposure), strings.Join(f.Exposure[:limit], "`, `"))
		}
		if f.Impact != "" {
			blast += fmt.Sprintf(" · impact %s", f.Impact)
		}
		change := string(f.ChangeKind)
		if change == "" {
			change = "-"
		}
		fmt.Fprintf(w, "| **%s** | %s | `%s` | `%s` | %s | %s |\n", f.Tier, change, f.Function, f.Position, signals, blast)
	}
}
