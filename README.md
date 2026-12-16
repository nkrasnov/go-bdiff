# go-bdiff

**Behavioral risk triage and blast-radius ranking for Go codebases and pull requests.**

`go-bdiff` analyzes Go at the Static Single Assignment (`go/ssa`) level and ranks changes by **review priority** — telling a reviewer (human or AI) which functions to read first and how far their behavior can ripple. It's built for the era where AI writes most of the code: it surfaces the changes a tired reviewer would otherwise skim past.

## What it does

- **`diff`** — compares two Git revisions and reports `added` / `removed` / `renamed` / `changed` functions, ranked by risk.
- **`scan`** — audits a single snapshot for inherent behavioral hotspots.
- **Signals** — swallowed errors, goroutines in loops, panics, state mutation, external side effects, and *value changes* (constants, operators, timeouts, URLs).
- **Blast radius** — which entrypoints (HTTP handlers, gRPC methods, CLI commands, `main`, exported API) can reach a change, plus the changed package's architectural **impact** (fan-in band).
- **Tiers, not scores** — every finding lands in `MUST REVIEW` / `VERIFY` / `SKIM`, derived from a documented severity × exposure/impact table ([ADR-0004](docs/adr/0004-ordinal-tier-ranking.md)).
- **Machine output** — `text`, `markdown`, `json`, and `sarif` (for GitHub code scanning).
- **CI gate** — exit code `2` when findings meet a configurable `-gate` tier.

## Install

```bash
go install github.com/nkrasnov/go-bdiff/cmd/go-bdiff@latest
```

## Usage

### Diff two revisions

```bash
go-bdiff diff -repo /path/to/repo -base main -head feature/ai-refactor
```

### Audit a single snapshot

```bash
go-bdiff scan -dir /path/to/repo -pkg ./internal/...
```

### Output formats

```bash
go-bdiff diff -repo . -base main -head HEAD -format markdown   # PR comment
go-bdiff diff -repo . -base main -head HEAD -format json       # machine output
go-bdiff diff -repo . -base main -head HEAD -format sarif      # GitHub code scanning
```

### Gate a CI run

```bash
go-bdiff diff -repo . -base main -head HEAD -gate must
# exit 0 = clean · exit 2 = findings at/above the gate · exit 1 = error
```

The gate can also live in a `.go-bdiff.yml` at the repo root (the `-gate` flag overrides it):

```yaml
gate: verify
```

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-repo` | `.` | Path to the target Git repository (`diff`) |
| `-base` / `-head` | `HEAD~1` / `HEAD` | Revisions to compare (`diff`) |
| `-dir` | `.` | Path to the Go module directory (`scan`) |
| `-pkg` | `./...` | Go package pattern |
| `-format` | `text` | `text`, `markdown`, `json`, or `sarif` |
| `-gate` | `off` | `off`, `skim`, `verify`, or `must` |

## Tiers

| Tier | Meaning |
| :--- | :--- |
| **MUST REVIEW** | a CRITICAL signal, or a HIGH signal reachable from an entrypoint in a hub/foundation package |
| **VERIFY** | any other HIGH signal, or a MEDIUM signal reachable from an entrypoint |
| **SKIM** | a MEDIUM signal that is internal-only |

## Example output

```text
=== Behavioral Risk Triage (3 functions flagged) ===

1. [MUST REVIEW FIRST] pkg.(*OrderService).Checkout (checkout.go:42) [changed]
   - +1 unchecked/swallowed error return(s)
   - New external/interface call: (*sql.DB).Exec
   - Blast radius (2 entrypoints): pkg.(*Server).handleCheckout, pkg.main
   - Impact: hub
   - Value changes:
      + const:time.Duration:1000000 (duration) @ checkout.go:45
```

## GitHub Action

A reusable composite action lives in [`action.yml`](action.yml) — it posts the triage as a PR comment and fails when the gate is exceeded. In another repo:

```yaml
on:
  pull_request:

jobs:
  triage:
    runs-on: ubuntu-latest
    permissions:
      issues: write
    steps:
      - uses: actions/checkout@v4
      - uses: nkrasnov/go-bdiff@main
        with:
          gate: verify
```

## Documentation

- [`docs/adr/`](docs/adr/) — design decisions (scope, matching, entrypoints, ranking).

## Limitations

- `diff` is **signal-based triage, not a proof of semantic equivalence** (see [ADR-0001](docs/adr/0001-behavioral-risk-triage-not-semantic-diff.md)). It does not analyze reflection, `cgo`, or `unsafe`.
- Race detection is out of scope — use `go test -race`.
- Methods on *unexported* types are not analyzed (a `go/ssa` loader limitation).

## License

MIT
