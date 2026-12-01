# 01b select program pool — deterministic safety pool

> Authoritative: `../01b-select-program-pool.md`

READ:

- `ProgramMetadata` from `01a` → metadata columns only
- `SelectionPolicy` →
  `scope, seed, active_count (1500), reserve_count (300-450), family_cap (2), collection_minimum (300), feature_tag_minimum (50), tag_list (void_cut, kernel_face_selector, kernel_edge_selector, profile_polyline, path_curve), usable_floor (1000), required_ids (the coverage fixture source IDs)`

## 1 — Derive tier and family

TRANSFORM:

- `tier`: `source_subtree == CADEvolve-C` → `C`; `source_subtree == CADEvolve-P`
  → `P`; any other value → cache-schema failure: stop the run, name the row, and
  write no selection artifact; never infer from `source_collection` or
  `generator_id`
- `cadevolve_program_family_id` from `path_family` only: take the last
  component, strip a trailing `.py`
- `*-core`: strip a trailing `_<digits>`, lowercase, keep alphanumerics, prefix
  `cadevolve:`
- ABC: strip a trailing `_trimesh_<digits>`, prefix `abc:` on the remaining mesh
  identifier
- ShapeNet: keep the last component, prefix `shapenet:`
- empty component or unknown collection → `unknown:<source_id>`; record the
  fallback

WRITE:

- (none)

## 2 — Select

TRANSFORM:

- scope: `policy.scope`; C only for P0/P1 (`ABC-C`, `CADEvolve-C-core`,
  `ShapeNet-C`); P2 adds P as a separate pool sized inside its own tier, never
  against a combined C+P total
- select every `required_ids` program first; the run fills the field from the
  committed coverage fixture set, so the support table always has its fixture
  graphs in the run's `02c` output; a required program counts toward
  `active_count` and `family_cap`, and one that cannot be seated fails `01b`
- deduplicate by `normalized_source_code_hash` within each collection; keep the
  lexicographically smallest `source_id`; record discarded IDs and family
  conflicts; the survivor's family wins; never deduplicate across collections or
  across P and C; process collections in policy order so the artifact's row
  order and bytes are a function of the input
- hard family cap: at most `policy.family_cap` (2) active programs per
  `cadevolve_program_family_id`; reserve programs do not count toward the cap
- feature-tag reservation: at least `policy.feature_tag_minimum` (50) active
  seats for each tag in `policy.tag_list`; one program may satisfy several;
  `kernel_vertex_selector` is diagnostic with no quota
- collection minimum: `policy.collection_minimum` (300) active per in-scope
  collection; tag reservations count toward it
- order within each collection by `sha256(policy.seed || source_id)`
- fill remaining active slots proportionally to collection size
- select `policy.active_count` (1500) active; take the next rows per collection
  in the same order as reserve, up to `policy.reserve_count` (300-450)
- precedence: scope/dedupe/family cap → hard `policy.active_count` cap → tag
  minima → collection minima → proportional fill
- never exceed `policy.active_count`; a tag with fewer than
  `policy.feature_tag_minimum` eligible after the family cap → select all
  eligible and record the shortfall; a collection that cannot reach
  `policy.collection_minimum` after the family cap, tag reservations, and the
  hard cap → record the shortfall
- the active and reserve sizes come from the policy, not from a task-yield
  estimate; a changed task target does not change the initial selection, and a
  supplemental selection starts only from a `03c` capacity deficit

WRITE:

- (none)

## 3 — Supplemental delta

TRANSFORM:

- on `ProgramRequest` from `03c`: extend the existing per-collection hash order,
  or target the missing feature tag, collection, or family
- `program_floor_short` → the delta rows are fetched reserve rows marked
  active; do not select new programs
- a target request promotes the reserve rows whose metadata-visible constraint
  (family, collection, or feature tag) matches, then extends the hash order for
  the remaining count; a graph capability metadata cannot see extends the
  selection without a metadata filter
- a target request with a constraint no reserve or unselected candidate
  satisfies adds nothing and leaves the accepted miss to `03c`
- emit a `ProgramSelectionDelta`; never replace or rewrite the original
  selection
- record request ID, policy version, added IDs, and reason
- a program in an already assigned family inherits its split; a new family is
  assigned in `03a`
- an unselected candidate is not reserve; reserve is the fetched safety pool
- a delta that adds no program writes an empty `added_ids` delta part and no
  selection row, and does not move the active count; `03c` records the accepted
  miss

WRITE:

- program selection Parquet `(selection policy version, seed)` → active IDs,
  reserve IDs, supplemental deltas, `tier`, `cadevolve_program_family_id`,
  policy, seed, collection counts, family counts, exclusions
- the completion marker's `row_count` is the active set size, not the selection
  row count; reserve rows stay out of it until `03c` promotes one, because the
  `05` program chain enters at this active count
- exclusion rows `(source_id)` → `source_id, source_collection, reason`;
  `reason` is one of
  `duplicate_hash, family_cap, out_of_scope_tier, not_selected`
- counts reconcile: cache rows = active + reserve + exclusions; an exclusion is
  not a failure record
- the original selection is immutable; a delta is additive
