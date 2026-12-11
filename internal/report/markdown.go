package report

import (
	"fmt"
	"io"
	"strings"

	"gtihub.com/nkrasnov/go-bdiff/internal/rank"
)

func PrintMarkdown(w io.Writer, title string, findings []rank.Finding) {
	fmt.Fprintf(w, "## %s\n\n", title)
	if len(findings) == 0 {
		fmt.Fprintln(w, "No behavioral risks detected.")
		return
	}

	fmt.Fprintln(w, "| Priority | Score | Function | Location | Behavioral Signals | Blast Radius |")
	fmt.Fprintln(w, "| :--- | :--- | :--- | :--- | :--- | :--- |")
	for _, f := range findings {
		signals := strings.Join(f.Reasons, "; ")
		blast := "Internal only"
		if len(f.Entrypoints) > 0 {
			limit := len(f.Entrypoints)
			if limit > 3 {
				limit = 3
			}
			blast = fmt.Sprintf("%d entrypoints (`%s`)", len(f.Entrypoints), strings.Join(f.Entrypoints[:limit], "`, `"))
		}
		fmt.Fprintf(w, "| **%s** | %.1f | `%s` | `%s` | %s | %s |\n",
			tierLabel(f.Score), f.Score, f.FuncID, f.FilePos, signals, blast)
	}
}
