# 03b/a construction — binding, clues, validity, sampling

> Authoritative:
> `../../../03-task-generation/03b-construct-task-definitions/a-construction.md`
> Models: `../../models/03-task-generation.md`

## 1 — Possible answers, facts, and the cover

READ:

- `CadGraph` from `02c` → nodes, relations, measurements, point probes
- one `QuotaTarget` from `TaskQuotaPlan` → `task_reasoning_step_count`,
  `quota_dimension`, `dimension_value`, `minimum`, `quota_target_count`,
  `maximum`, `priority`
- `ProgramCapabilityCensus` from `TaskQuotaPlan.program_census` for the program

TRANSFORM:

- decode each `02c` part once and build every program's view from its rows;
  decoded parts stay live and construct concurrently within half of available
  memory, charged at eight times their Parquet bytes, with `--jobs` programs in
  total (`TG-16`, `TG-38`)
- for one quota target, `possible_answers` = all entities of the target category
  in `state_scope`; `state_scope = final` in P0; a scalar target is deferred and
  no P0 task uses one; a region is a candidate only when its operation's after
  state is the final state or an ancestor of it, read from
  `region.in_final_chain` (`DS-REQ-47`), so a tool body is excluded; an edge or
  vertex candidate is never a pure seam artifact, derived from the graph's
  `has_edge` and `has_vertex` sources (`graph-content.md` section 2.3), while a
  seam endpoint that meets another face is a genuine junction
- for an edge Position cell, a closed edge is not a possible answer: its start
  and end are the same parameterization point, so the kernel can split it into
  arcs and move the selected edge's length centroid; a closed edge stays a
  Length, Identity, Rank, and reference candidate (`DS-REQ-56`)
- for the bound state, derive `target_state_multi_body` from the connected
  components of the face `adjacent_to` graph; the graph has no body entity, and
  a state whose faces split into more than one component is a compound
  (`prompt-content.md` section 1.1)
- project candidate rows once per pass: stable row order, fact bitsets, and the
  canonical answer plus its `same_answer` group for each answer meaning in the
  plan; never recompute `answer(candidate)` inside the witness or cover loop
  (`TG-11`)
- `facts(candidate)` = the true facts of the graph, each with the candidate set
  it selects; a fact exists only when the graph asserts it and its measurement
  is present, so an unsupported predicate is never attempted
- the fact vocabulary is closed (`TG-13`): a categorical feature equality (face
  surface kind, face position, edge curve kind), a measurement threshold or
  range, or a named relation to a filtered reference set; a reference set is one
  category plus at most one condition, enumerated in both directions and only
  when non-empty
- a fact names only a labelled value: a categorical feature, a filtered
  reference set, and a provenance expression name only a value with a label in
  `prompts.yaml`, so a graph catch-all (`face_surface_kind = other`,
  `profile_kind = other`) builds no clue and no reference set; both fact paths
  consult one predicate per catch-all (`LabeledFaceSurfaceKind`,
  `LabeledCadQueryProfileKind`)
- `adjacent_to` is symmetric, so one direction is emitted and evaluation reads
  both the forward and reverse indexes; the stored row's orientation is a
  topology artifact, not a property of the clue
- a measurement threshold is the canonical midpoint between two adjacent
  distinct candidate values and is emitted only when it is at least 1% relative
  from both (`DS-REQ-53`); a fact is kept only when it is true of the witness
  and its extension is a proper, non-empty subset of the possible set; facts are
  ordered by extension size ascending, then stable hash, so
  `max_construction_facts` drops the least discriminating first (`TG-13`)
- for each candidate as witness, `wrong` = the rows outside the witness's answer
  group;
  `chain = cover(wrong, facts(witness), target_clue_steps = task_reasoning_step_count - task_answer_step)`;
  the target is a number of clue and reference condition steps, not a clue
  count: the search tries clue counts from `min(target, m - 1)` down to
  `ceil(target / 2)`, and for a clue count `k` it requires exactly `target - k`
  reference-carrying clues, because a clue with a reference contributes two
  steps; the search returns a chain of exactly the target steps, because every
  clue narrows and is necessary, and a bounded search never enumerates the space
- the search checks coverage at every depth; a branch that first covers before
  the target is a dead end for the target, and is emitted at its own step count
  only when the category, answer meaning, and answer format rows at that step
  still have remaining capacity, capped by the program's remaining task
  capacity; the target row is unchanged and the harvest spends only the work
  already done
- order the chain by dependency first, then narrowed-set size descending,
  tie-break by stable hash; this canonical order is identity-bearing and
  validity is checked against it
- no chain at the target step count writes one `no_cover` failure row and leaves
  the target as a deficit for `03a`/`03c`; never accept a longer task, and never
  treat a harvested shorter task as filling the target
- construction is deterministic for the graph, plan version, definition-schema
  version, and seed; candidate order, fact order, tie-breaks, and the cover
  search are fixed by `constructor_version`
- skip a clue reduction form the census does not support before any construction
  attempt
- the search is bounded by `max_construction_candidates`,
  `max_construction_facts`, `max_cover_expansions`, and `max_validity_rechecks`;
  exhausting a budget records the matching stop detail (`attempt_gate`,
  `search_budget`, `answer_candidates_exhausted`, or `no_cover`), not a failure
  row
- a failed request does not ladder; the only extra search is a bounded probe at
  `measured_max + 1` with one witness and the cell's search budget, which
  writes no definition and records `probe_status = measured | none |
  unknown_budget`; only `measured` moves the measured maximum; the ledger's
  `program_probes` bounds the probes per program at `fill.exploration_budget`
- every limit is a count; no wall-clock deadline
A candidate without the measurement is not selected by a fact on it; one
absent reading does not remove the measurement from the cell.

WRITE:

- (none)

## 2 — Target binding and clue schema

TRANSFORM:

- bind the target directly when the category has exactly one instance, otherwise
  by the ordered clues; the binding resolves to exactly one entity
- never bind a CadQuery profile target: its only answer meaning is its area or
  perimeter, a 2D sketch property read from the program text, so the task is a
  program-construction shortcut and a clue does not rescue it; reject as
  `no_cover` with detail "a CadQuery profile target needs a shape-derived
  reading" until one lands (`DS-REQ-49`)
- never bind an CAD feature-added region target directly: a 0-clue
  added-material region task is rejected as `no_cover` with detail "a region
  target needs a clue", because the direct binding selects the first primitive's
  material and its answer is readable from the program text (a construction-only
  shortcut); a CAD feature-removed region may bind directly, but a clue-bearing
  region task is not automatically shape-derived: a literal removed volume is
  still rejected by the gold review (`DS-REQ-49`)
- bind a CadQuery workplane target as a face-derived CadQuery workplane:
  identify the face it is derived from with the face clues, measure the frame
  from the built face (`workplane_kind = face`), and reject a named or custom
  CadQuery workplane whose frame the program states (`DS-REQ-49`)
- a value answer binds the entity the clues end on; the answer-equivalent set
  may hold several equal-answer entities, and the kept definition binds the
  first witness in stable candidate order (`DS-REQ-15`, `DS-REQ-35`); a scalar
  target is deferred
- build each clue as one typed predicate:
  `clue_id, order, clue_type, subject, check, result`; clue types are
  `property, relation, comparison, aggregation, provenance`
- check fields by clue type: property is either a measurement
  (`measurement, comparator, threshold | range`) or a categorical feature
  (`feature, value` from face surface kind or position); a direction is the
  derived `angle` predicate against a program axis; relation
  `relation_type, direction, object` or `angle, comparator, threshold, object`
  (derived predicate); comparison `measurement, comparator, reference`;
  aggregation `scope, aggregation_kind, measurement, rank | extreme`; provenance
  `operation_id | profile_id`
- position is set-valued: every face touching a bounding-box extreme, and
  several faces may share one
- a clue kind needs a capability witness: set-narrowing (a case leaving at least
  two), computed selection (input at least two, selection one), or it is a
  global identity name and inadmissible; a pre-registered unique name is not a
  clue
- a clue with a reference binding other than the task target carries
  `clue_reduction_form`:
  `filtered, selected_in_earlier_clue, aggregated, or cross_state`; a clue with
  no reference has no form
- a region reference carries `region_sign` (`added` or `removed`) and is the
  material a CadQuery operation adds/removes; a region target carries the same
  sign on `TargetBinding`, so `04` renders "added material"/"removed material"
  and never "region" (`DS-REQ-47`); a region binding with no sign is rejected
- no task uses these combinations: property with any reduction form; comparison
  with `selected_in_earlier_clue` (the set an earlier clue left makes the
  comparison an ordering predicate); aggregation with `aggregated`;
  `selected_in_earlier_clue` at step count 1; `cross_state` in P0 and P1
- a list item that states two conditions is two clues; a property clue that
  refers to another entity is two clues
- every clue narrows the possible answers: `after < before`; a clue that does
  not narrow rejects the definition
- derive `clue_reduction_form_profile` as the ordered
  `(clue_type, clue_reduction_form)` pair for every clue; never author it
  separately
- every target, clue reference, answer value, and answer evidence resolves to a
  graph entity, relation, or measurement; a missing element rejects the
  definition
- `possible_answer_count` = the size of `possible_answers` for the target
  category and `state_scope`, before any clue narrows it
- `task_clue_step_count` = number of clues plus their reference condition steps
  (an inline reference adds one, an earlier-clue reference adds none, a named
  set adds one declaration condition and one per set clue);
  `task_reasoning_step_count = task_clue_step_count + 1` when an answer step
  exists, otherwise `task_clue_step_count`; the minimum is 1 and the maximum is
  10 (value answer: at most 9 non-answer steps; identity answer: at most 10)

WRITE:

- (none)

## 3 — Validity gates

TRANSFORM:

- valid only when these named checks pass:
  `clue_satisfied, clue_narrows, clue_necessary` (removing any clue leaves at
  least two distinct answers or changes the answer; `DS-REQ-34`, `TG-1`),
  `predicate_margin, answer_equivalence` (every candidate agrees under
  `same_answer`; identity is a singleton), `scalar_target_agrees` (every
  remaining instance has the same value),
  `single_gold_answer, target_binding_unambiguous, family_and_split_present, split_matches_assignment, answer_evidence_present, choice_pool_valid, geometry_required_recorded, definition_unique`;
  P1 adds `shortcut_resistance`; P2 adds `near_miss_valid`
- `geometry_required` is computed from the solution sequence and stored as its
  own field, not a checks entry: true when at least one clue step, reference
  condition step, or the answer step reads the built shape; an answer step reads
  it for every meaning except `Identity`; a `CadQuery workplane state` reads it
  when the CadQuery workplane is face-derived, because the program-stated frame
  is a construction-only shortcut (`DS-REQ-49`), and its dependency chain
  follows the face it is derived from, so a single-primitive face still fails
  the P1 floor; a
  clue step reads it for every clue type except `provenance`
- P1: `shortcut_resistance` calls
  `evaluateShortcutResistance(subject, graph)` in `shortcut_resistance.go`;
  it resolves the answer dependency chain from the subject's containing state
  (the operation that produced it and every earlier solid state producing
  operation in the state sequence), records the operation count and topology
  flag, and
  rejects a shape-required definition whose verdict is `fail` or `unknown`; it
  stores no chain and does not execute CadQuery (`TG-12`). The rule, the closed
  topology list, the verdicts, and the threshold are in
  [`../../../../../requirements/shortcut-resistance.md`](../../../../../requirements/shortcut-resistance.md).
- the pass reads the run's `implementation_scope`; a P0 run does not evaluate
  `shortcut_resistance` and records no entry, and a P1 or P2 run carries it as a
  normal check with the count, topology flag, verdict, and reason in its detail
  (`verdict=… count=… topology=… reason=…`)
- `validity_record` = `checks` (one entry per named check: name, outcome,
  detail), `answer_equivalent_size` (entries in `answer_equivalent_set`), and
  `same_answer_holds` (whether every entry's answer equals the answer value)
- an accepted definition's `validity_record.checks` carries every named check
  except `geometry_required_recorded`, each with outcome `pass`; a missing check
  is a defect; a P0 run has no `shortcut_resistance` entry
- an invalid definition writes a failure row naming the failed check, or
  `no_cover` when the cover search found no chain; the definition does not
  consume quota and does not reach `04`
- a definition whose prompt identity (program, target category, a region
  target's sign, canonical clue sequence, answer meaning, answer format, choice
  pool) is already accepted is a `prompt_unique` duplicate and is not accepted;
  a prompt identity whose gold answers disagree is `prompt_ambiguous` and none
  of its definitions is accepted (`DS-REQ-35`)
- a state without a surviving probe is a `probe_deficit` in the target ledger,
  not a failure row
- the failure reason set is closed: a check name from this section, `no_cover`,
  `unsupported_clue_combination`, `prompt_ambiguous`, or `internal`; a check
  name, `no_cover`, `unsupported_clue_combination`, or `prompt_ambiguous` is
  `by_design`, and `internal` is `extractor_gap`

WRITE:

- (none)

## 4 — Sample into the plan

TRANSFORM:

- fill targets through the fill scheduler's priority order (coverage, then
  balance, then volume); within a tier the scheduler ranks by the normalized
  deficit and the program's share penalty, not by a fixed program order or a
  scarcity count (`d-fill-scheduler.md`, `TG-25`)
- accept a definition only when it fills an unfilled target and pushes no
  requested row (split, step, target category, answer meaning, answer format)
  past its candidate maximum; a clue row over its candidate maximum is recorded
  on the definition, not rejected
- the scheduler issues one request per program, cell, and step count with an
  `attempt_budget` and a `search_budget`; the program's effort ceiling bounds
  its requests and the run totals are persisted across re-entries
- a pass is one program's construction pass for one request; the graph and
  census are loaded once, and the program's targets at that step count are
  filled from the same pass
- on resume, reconcile accepted counts from the committed `TaskDefinition`
  parts, then construct only the remaining target count
- a `task_id` already present in the parts or the failure partition is skipped
  when its `definition_sha256` agrees; a later revision supersedes a row whose
  content hash changed; a later revision appends a part instead of rewriting an
  accepted one, and the plan version is not part of the row identity
  (`DS-ADR-07`,
  `../../../../decisions.md#ds-adr-07--unit-identity-is-content-the-plan-is-a-work-list`)
- extra accepted definitions become reserve; they are not release rows
- an underfilled target is a deficit for `03c`; do not loop inside `03b`

WRITE:

- (none)
