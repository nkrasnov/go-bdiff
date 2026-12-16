# Behavioral risk triage, not semantic equivalence

go-bdiff's job is to rank code changes by review priority for a human (or an AI agent) proof-reading AI-generated Go. We deliberately do not try to prove behavioral equivalence across revisions: it cannot be a general semantic-diff engine and should not pretend to be one.

**Considered Options:**
- Semantic equivalence over SSA IR — rejected: research-grade, and false "equivalent"/"changed" verdicts would be worse than honest triage.
- Line/syntax diffing — rejected: the whole point is to ignore cosmetic edits and renames.

**Consequences:** value changes are flagged by sink (condition, timeout, URL, …), never claimed to change behavior; the README and product language must not say "semantic diffing".
