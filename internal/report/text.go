package report

import (
	"fmt"
	"io"
	"strings"

	"gtihub.com/nkrasnov/go-bdiff/internal/rank"
)

func PrintText(w io.Writer, title string, findings []rank.Finding) {
	if len(findings) == 0 {
		fmt.Fprintf(w, "=== %s ===\nNo behavioral risks detected.\n", title)
		return
	}

	fmt.Fprintf(w, "\n=== %s (%d functions flagged) ===\n\n", title, len(findings))
	for i, f := range findings {
		fmt.Fprintf(w, "%d. [%s | Score: %.1f] %s (%s)\n", i+1, tierLabel(f.Score), f.Score, f.FuncID, f.FilePos)
		for _, r := range f.Reasons {
			fmt.Fprintf(w, "   - %s\n", r)
		}
		if len(f.Entrypoints) > 0 {

			limit := min(len(f.Entrypoints), 3)

			fmt.Fprintf(w, "   - Blast radius (%d entrypoints): %s\n", len(f.Entrypoints), strings.Join(f.Entrypoints[:limit], ", "))
		}
		fmt.Fprintln(w)
	}
}
