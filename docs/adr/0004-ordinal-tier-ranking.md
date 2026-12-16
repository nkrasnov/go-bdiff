# Ordinal tier ranking over numeric scores

Findings are ranked by a documented severity × exposure/impact lookup table that yields a tier (`MUST REVIEW` / `VERIFY` / `SKIM`) and an integer sort key, instead of the MVP's hardcoded decimal "score". Weights are configurable.

**Considered Options:**
- Keep hardcoded magic weights — rejected: the `187.5`-style numbers imply precision that doesn't exist and are unvalidated against any real PR.
- Calibrate against a labeled PR corpus — deferred: the right idea, but needs a dataset that doesn't exist yet.

**Consequences:** tiers are stable and explainable; when a corpus is assembled, the table (not the code) is what gets re-tuned.
