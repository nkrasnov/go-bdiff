# Cross-revision function matching: stable ID, then structural fingerprint

`diff` pairs base↔head functions by stable SSA identity first, then pairs unmatched leftovers by a normalized structural fingerprint, so renames, moves, and extractions keep their behavioral delta instead of reading as "new function".

**Considered Options:**
- Stable ID only (current) — rejected: renames/moves lose their delta, and deleted functions are invisible.
- Full edit-distance diffing — rejected for v1: more robust but far more complex; fingerprints are the right precision/recall trade-off.

**Consequences:** any base function with no match becomes a `removed` finding; a matched pair whose fingerprints differ is labeled `renamed`/`moved`.
