# go-bdiff

**Semantic behavioral diffing and blast-radius risk ranking for Go pull requests.**

`go-bdiff` compares two Git revisions (`base` vs. `head`) at the **Static Single Assignment (`go/ssa`)** and **call-graph (`vta`)** level rather than line-by-line syntax. It helps developers reviewing large, AI-generated PRs immediately spot which functions introduced high-risk behavioral changes and which public entrypoints are impacted.

---

## Why `go-bdiff`?

Line-based `git diff` struggles on large AI-generated PRs because variable renames, formatting shifts, and extracted helper functions create massive noise while hiding subtle regressions.

`go-bdiff` ignores cosmetic edits and flags **semantic behavioral deltas**, multiplied by **entrypoint reachability**:

* **Concurrency risks:** Goroutines spawned inside loops (via CFG dominance), new `go` statements, and channel sends.
* **Swallowed errors:** Function calls returning `error` whose results are never checked or propagated.
* **State mutations:** New writes to struct fields, pointer parameters, globals, or maps.
* **External side effects:** New calls to standard-library I/O, network, database, or interface methods.
* **Blast radius:** Reverse Variable Type Analysis (`vta`) call-graph traversal showing how many exported functions or `main` entrypoints reach the changed function.

---

## Installation

Requires **Go 1.21+** and `git`.

```bash
git https://github.com/nkrasnov/go-bdiff
cd go-bdiff
go build -o go-bdiff .
```

---

## Usage

Run `go-bdiff` against any local Go repository by passing `-base` and `-head` Git revisions:

```bash
./go-bdiff -repo=/path/to/your/repo --pkg=./path/to/package
```

### Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-repo` | `.` | Path to the target Git repository |
| `-base` | `HEAD~1` | Base Git revision (branch, tag, or commit SHA) |
| `-head` | `HEAD` | Head Git revision to compare against `base` |
| `-pkg` | `./...` | Go package pattern to analyze |

---

## Example Output

```text
Analyzing SSA behavioral diff: main -> feature/ai-refactor

=== PR Behavioral Risk Triage (2 functions flagged) ===

1. [MUST REVIEW FIRST | Score: 187.5] (*OrderService).Checkout (checkout.go:42)
   - +1 unchecked/swallowed error return(s)
   - New external/interface call: (*sql.DB).Exec
   - Blast radius (2 entrypoints): HandleCheckoutHTTP, RunBatchOrders

2. [VERIFY BEHAVIOR | Score: 40.0] (*Worker).syncCache (worker.go:88)
   - +1 goroutine(s) spawned inside loop
```

### Review Tiers

* **`MUST REVIEW FIRST` (Score ≥ 60):** High-impact behavioral deltas reachable from external entrypoints.
* **`VERIFY BEHAVIOR` (Score 20–59):** Moderate side-effect, state, or concurrency changes.
* **`SKIM` (Score < 20):** Low-risk or test-only changes.

---

## How It Works

1. **Isolated Worktrees:** Checks out `base` and `head` into temporary detached `git worktree` directories.
2. **SSA & VTA Construction:** Builds `*ssa.Program` (`golang.org/x/tools/go/ssa`) and a `vta` call graph for both revisions.
3. **Behavioral Profiling:** Walks each function's basic blocks and SSA instructions to extract side effects, error-handling edges, and loop dominance.
4. **Diff & Rank:** Computes semantic deltas per function and scales each score by its reverse call-graph reachability to exported entrypoints.

---

## Current Limitations (MVP)

* Analyzes the full `-pkg` pattern on both revisions without incremental diff scoping.
* Tracks direct instruction counts per function (does not yet roll up extracted private helpers).
* Does not yet track reflection-based calls or `cgo`.

---

## License

MIT
