# go-bdiff

**Semantic behavioral diffing and blast-radius risk ranking for Go codebases and pull requests.**

`go-bdiff` analyzes Go code at the **Static Single Assignment (`go/ssa`)** and **Variable Type Analysis (`vta`)** call-graph level rather than line-by-line syntax. It helps developers reviewing large, AI-generated PRs—or auditing unfamiliar packages—immediately spot high-risk behavioral traits and see which public entrypoints are exposed.

---

## Features

* **`diff` Mode (PR Behavioral Triage):** Compares two Git revisions (`base` vs. `head`) in isolated worktrees to surface semantic changes while ignoring cosmetic edits and variable renames.
* **`scan` Mode (Codebase Hotspot Audit):** Evaluates a single snapshot or newly generated package to highlight inherent behavioral risks and high-blast-radius hubs.
* **SSA Behavioral Profiling:**
  * **Concurrency risks:** Goroutines spawned inside loops (detected via CFG dominance), new `go` statements, and channel sends.
  * **Swallowed errors:** Function calls returning `error` (or concrete error types) whose values have zero downstream consumers—automatically filtering out idiomatic benign calls (`fmt.Print*`, `bytes.Buffer.Write*`, `strings.Builder.Write*`).
  * **State mutations:** Writes to struct fields, pointer parameters, globals, or maps.
  * **External side effects:** Calls to external packages and interface methods.
* **Blast-Radius Ranking:** Walks the reverse `vta` call graph up to exported functions and `main` entrypoints to scale risk scores by real exposure.
* **Flexible Reporting:** Outputs clean terminal triage lists (`text`) or collapsible PR summary tables (`markdown`).

---


## Installation

Requires **Go 1.21+** and `git`.

```bash
git clone https://github.com
cd go-bdiff
go build -o go-bdiff ./cmd/go-bdiff
```

---

## Usage

### 1. Diff Two Git Revisions (`diff`)

Compare a feature branch or PR against a base branch:

```bash
./go-bdiff diff -repo /path/to/repo -base main -head feature/ai-refactor
```

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-repo` | `.` | Path to the target Git repository |
| `-base` | `HEAD~1` | Base Git revision (branch, tag, or commit SHA) |
| `-head` | `HEAD` | Head Git revision to compare against `base` |
| `-pkg` | `./...` | Go package pattern to analyze |
| `-format` | `text` | Output format (`text` or `markdown`) |

### 2. Audit a Single Codebase or Package (`scan`)

Scan an existing repo or a brand-new AI-generated package without a base commit:

```bash
./go-bdiff scan -dir /path/to/repo -pkg ./internal/...
```

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-dir` | `.` | Path to the target Go module directory |
| `-pkg` | `./...` | Go package pattern to analyze |
| `-format` | `text` | Output format (`text` or `markdown`) |

### 3. Generate Markdown for PR Comments

```bash
./go-bdiff diff -repo . -base main -head HEAD -format markdown
```

---

## Example Output

```text
=== PR Behavioral Risk Triage (main -> feature/ai-refactor) (2 functions flagged) ===

1. [MUST REVIEW FIRST | Score: 187.5] (*OrderService).Checkout (checkout.go:42)
   - +1 unchecked/swallowed error return(s)
   - New external/interface call: (*sql.DB).Exec
   - Blast radius (2 entrypoints): HandleCheckoutHTTP, RunBatchOrders

2. [VERIFY BEHAVIOR | Score: 40.0] (*Worker).syncCache (worker.go:88)
   - +1 goroutine(s) spawned inside loop
```

### Review Priority Tiers

* **`MUST REVIEW FIRST` (Score ≥ 60):** High-impact behavioral risks or deltas reachable from public entrypoints.
* **`VERIFY BEHAVIOR` (Score 20–59):** Moderate side-effect, state mutation, or concurrency signals.
* **`SKIM` (Score < 20):** Low-risk or test-only (`_test.go`) changes.

---

## Current Limitations

* Analyzes the full `-pkg` pattern without incremental `git diff` package scoping yet.
* Tracks direct instruction counts per function without transitive rollup of extracted private helpers.
* Does not analyze reflection-based calls or `cgo`.

---

## License

MIT
