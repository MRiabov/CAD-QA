# Task generation decisions

**Parent:** [`README.md`](README.md).

**Status:** active, 2026-11-20.

This document records decisions scoped to the `03` task-generation module. A
decision here explains why the module contract has its current shape; the
contract remains normative. An accepted decision is not silently rewritten. A
change adds a new decision and marks the old one superseded.

Requirements-level decisions belong in
[`../../../requirements/decisions.md`](../../../requirements/decisions.md) and
implementation decisions that span pipeline stages in
[`../../../implementation/decisions.md`](../../../implementation/decisions.md).
Unanswered questions belong in the `## Open questions` section of the document
that owns them.

## TG-1 — Every task clue must be necessary

- **Status:** accepted (2026-11-20).
- **Context:** A clue that narrows at its position can still be redundant:
  dropping it may leave the task answer-unique, so the chain is longer than the
  reasoning it encodes. The weaker rule "each non-final clue leaves at least two
  answers" constrains only where the chain ends, and a redundant middle clue
  passes it.
- **Decision:** Every task clue must be necessary. Removing it from the chain
  must leave at least two distinct answers, or change the answer. Distinct
  answers are compared with `same_answer` at the stated precision. A redundant
  clue is dropped and the task shortened, or the chain is rejected.
- **Consequences:** The achievable step count is the number of necessary clues
  plus their reference condition steps plus the answer step, so a quota target
  above it is a deficit. Long chains
  over continuous answers need a candidate set that shrinks gradually, so
  continuous-answer tasks are shorter on average than identity tasks.

## TG-2 — Fill targets by priority, then scarcity, and reject overfill

- **Status:** accepted (2026-11-20); the scarcity tie-break is superseded by
  `TG-25`.
- **Context:** One task counts toward several quota targets at once: target
  category, clue type, answer meaning, answer format, and task reasoning step
  count. `03a` defines a minimum, a target count, and a maximum for each target,
  plus a priority tier (coverage, then balance, then volume), but it does not
  define the order in which targets are filled or what to do when one acceptance
  would affect several targets at once.
- **Decision:** Fill targets in the `03a` priority order, and within a tier
  process the scarcest targets first, where scarcity is the number of active
  programs whose graph can support the target. A task is accepted when it fills
  an unfilled target and does not push any cell past its maximum. An acceptance
  that would overfill is rejected and recorded.
- **Consequences:** The scheduler is deterministic given the plan, the ledger,
  and the program order. Scarcity-first takes rare targets early, so a later
  volume sweep cannot starve them. Overfill is visible in the ledger rather than
  silently absorbed.

## TG-3 — Definition identity excludes assignment

- **Status:** accepted (2026-11-20).
- **Context:** A definition carries both content and assignment. The content is
  the task: state scope, binding, clues, answer, evidence, choices. The
  assignment is which plan version, family, split, and subset the task landed
  in. `03a` re-enters with a new plan version whenever a deficit is resolved,
  and accepted definitions must stay valid across that re-entry. Hashing the
  whole record would change every `definition_sha256` on every replan, so the
  immutability rule in `03a` could never hold.
- **Decision:** `definition_sha256` covers the content and the inputs that
  change it — program hash, graph schema version, runtime extraction hash,
  constructor version, definition schema version, and construction seed. It
  excludes `plan_version`, the program family, the split, and the subset.
  `task_id` covers the canonical task identity only, so it is stable across a
  replan. `answer_sha256` covers the answer and scoring fields and excludes
  answer evidence.
- **Consequences:** A replan preserves accepted definitions and their hashes. A
  hash mismatch means the content or one of its inputs changed, and the
  provenance block names which. Assignment changes are visible in the plan and
  the release row, not in the definition hash. The run-level rule for a unit
  identity and the plan as a work list is
  [`DS-ADR-07`](../../decisions.md#ds-adr-07--unit-identity-is-content-the-plan-is-a-work-list).

## TG-4 — `03` writes task definitions; the task reasoning step support table is a QA projection

- **Status:** accepted (2026-10-21).
- **Context:** The task reasoning step support tables had become a hand-authored
  generator input and crowded out the actual task-definition contract. That
  inverted the source of truth: a value is feasible because the task rules can
  construct it, not because a support row allows it.
- **Decision:** `03` defines task definitions and emits persisted
  `TaskDefinition` records. The task reasoning step support table is derived
  from those rules as a separate QA baseline. It is not a pipeline stage and
  not a generator input; `03a` derives it, writes it as a run artifact, and
  plans from it; `03b` constructs, `04` renders, and `05` reads the table to
  check the release.
- **Consequences:** `03` does not read the task reasoning step support table as
  data. `03a` calls the derivation that writes it, so the plan and the QA
  projection cannot disagree; `05` reads the persisted table and verifies its
  hash. The table is not copied into the release; coverage and balance rows
  carry its per-cell support status. A supported value missing from the dataset
  is a coverage gap; a released value the table marks unsupported is a
  specification or generator defect. Dataset quantity remains a separate
  coverage question.

## TG-5 — Plan quotas before constructing task definitions

- **Status:** accepted (2026-10-21).
- **Superseded by:** `TG-21`; the quota-first rule stands, the "no separate
  post-construction selection stage" consequence does not.
- **Context:** The valid-task set is combinatorial. Enumerating every task and
  selecting afterward wastes work and can exceed any practical budget.
- **Decision:** Plan task quotas first with independent quota targets, family
  profiles, split assignment, and attempt budgets. Construct and sample task
  definitions into that plan. Use `03c` to replan or expand the program data
  when quotas cannot be filled.
- **Consequences:** There is no separate post-construction release-selection
  pipeline stage. `03c` is a bounded loop back through supplemental `01b`
  selection, `01c`/`01d` delta processing, `02` graph building, and an updated
  plan. Deficits are recorded and either filled or accepted.

## TG-6 — Task generation is supply-driven with capability-aware deficits

- **Status:** accepted (2026-11-20).
- **Revised by:** `TG-9`; the census is derived from the graph, not emitted by
  `02c`.
- **Superseded by:** `TG-20`; task generation is demand-led over measured
  supply.
- **Context:** A full demand-driven planner would specify a task cell up front
  and query a capability index for programs that can support it. The capability
  census needs the graph, but `01b` selects the program pool before `02` builds
  graphs, so the planner either reverses pipeline stage order or forces a larger
  execution pass. A capability in the pool is also not a constructed task.
- **Decision:** `03b` constructs tasks supply-driven by default, from the facts
  a graph actually has. The census is derived from the graph; `TG-9` supersedes
  the earlier sentence that had `02c` emit it as a by-product. `03a` and `03c`
  use that census only for deficits: when a quota target is underfilled, they
  query it for capable programs and request supplemental programs through the
  existing slow loop. A cell-level demand query is a last resort and carries a
  `forced` flag and a naturalness check.
- **Consequences:** `01b` stays metadata-based. `capability_deficit` becomes a
  deficit reason. Forced tasks are confined to the deficit path, where review
  can see them, and a miss is recorded rather than filled with an unnatural
  task.

## TG-7 — Canonical clue order is identity-bearing; prompt order is a permutation

- **Status:** accepted (2026-11-20).
- **Context:** Clues are conjunctive conditions on one target, so the prompt can
  present them in any order that respects references. The construction record
  needs a stable order, because identity, deduplication, the narrowing record,
  and the strict-narrowing check all depend on it. Treating the two as one order
  either freezes the prompt, which leaks that the last clue is the
  discriminator, or makes identity depend on rendering.
- **Decision:** The task definition stores a canonical clue order: dependency
  order first, then broad-to-narrow by the size of the narrowed set, descending,
  with a stable hash as the tie-break. Validity checks, the narrowing record,
  and `task_id` use this order. The prompt may render a permutation that
  respects reference dependencies. P0 renders the canonical order; P1 may render
  a seeded permutation recorded as the render seed.
- **Consequences:** The render seed and the presentation order belong to
  provenance, not to `task_id`. Clue wording uses presentation positions ("the
  face from clue 2"), never canonical positions. Strict narrowing is checked in
  canonical order only, so a permuted prompt may contain a clue that does not
  narrow at its position; the conjunction is unchanged. The multiple-choice pool
  stays the canonical penultimate set, so after a shuffle the choices are no
  longer "what the prompt's last clue discriminated between".

## TG-8 — Multiple-choice options come from the penultimate answer candidate set

- **Status:** accepted (2026-11-20).
- **Context:** `prompt-content.md` fixes the count (at least five, seven as the
  goal), the labels, uniqueness, leakage, and ordering. It does not say which
  candidates become options, so a renderer could draw from anywhere in the
  graph, including entities the last clue already excluded.
- **Decision:** Identity answers draw options from the penultimate answer
  candidate set, the entities the last clue discriminated between. Numeric
  answers draw options from the distinct answers of that set, so the options are
  comparable numbers. If fewer than five real options exist, the task is
  rejected; options are never padded.
- **Consequences:** The choice pool is a construction output, not a rendering
  choice: `03b` orders it and assigns its labels, so a multiple-choice task's
  `gold_answer` is a label before the definition is hashed. `04` renders that
  order and must not reorder, relabel, re-bind, or extend it. A task whose
  penultimate set is smaller than five is a deficit, not a padded task.

## TG-9 — The capability census is derived, not emitted

- **Status:** accepted (2026-11-20).
- **Context:** `TG-6` said `02c` emits a capability census as a by-product of
  graph construction. That implied an artifact, and left open whether it was a
  fourth graph table or a sidecar. The census is a pure function of the graph,
  so a stored copy can only be stale or redundant. The graph tables are
  per-entity and the census is per-program, so it also has no existing row to
  extend.
- **Decision:** The census is a typed function of the graph, derived on demand.
  It is not an artifact and has no schema version of its own. `03a` derives it
  for all active programs and stores the per-program census in
  `TaskQuotaPlan.program_census` and the union per family in
  `TaskQuotaPlan.family_profiles`; `03b` reads its program's entry from
  `program_census`; `03c` reads `family_profiles`.
- **Consequences:** One fewer artifact, schema, and staleness rule, and no
  change to `io-contracts.md` or `artifacts.md`. The cost is one pass per graph
  batch plus a pass over the programs a slow-loop round adds. A replan derives
  nothing, because the graph batch has not changed and `family_profiles` is
  already in the plan.

## TG-10 — One construction pass per program, budgeted per family and step

- **Status:** accepted (2026-11-21).
- **Context:** `03a` budgeted `ceil(target_count * 1.5)` construction attempts
  for every quota target, while one accepted definition fills several targets.
  The budgets therefore summed to roughly 1.2–1.5 × 10^5 attempts for a
  10^4-task release. `03-task-generation.md` also made construction parallel per
  quota target, which invites a graph re-read per target, and `03a` and `03b`
  each derived the capability census. The cover search had no bound beyond
  `max_state_entities`, which bounds one input, not the search.
- **Decision:** Construction is one pass per program and plan revision: load the
  graph and census once and fill every target assigned to the program at that
  step count. The attempt budget is per `(family, task reasoning step count)`
  and is
  `ceil(family_task_reasoning_step_quota * construction_attempt_multiplier)`;
  one acceptance decrements every target it fills. The plan carries the
  per-program census (`program_census`) and `03b` reads it. The cover search
  runs under count-based scope constants (`max_construction_candidates`,
  `max_construction_facts`, `max_cover_expansions`, `max_validity_rechecks`),
  and exhaustion is a `construction_deficit` with detail `construction_budget`.
  The constants are part of `constructor_version`.
- **Consequences:** A 10,000-task release budgets on the order of 20,000–30,000
  attempts instead of 1.2 × 10^5. Each program graph is read once per revision.
  The census is derived once per graph version. The search has a deterministic
  bound, so a pathological graph becomes a recorded deficit rather than an
  unbounded run. A budget change is a new `constructor_version`, so it cannot
  silently change an accepted definition.

## TG-11 — One pass projects candidate answers once

- **Status:** accepted (2026-11-25).
- **Context:** The cover search compares every candidate's answer with the
  witness. Resolving the answer per comparison turns one pass into quadratic
  graph reads, and `DS-REQ-15` allows several candidates to share one answer, so
  the comparison is needed for every candidate. `DS-REQ-35` also needs one
  definition per prompt identity.
- **Decision:** A pass projects the candidate rows once: stable row order, fact
  bitsets, and, for each answer meaning in the plan, the canonical answer and
  its `same_answer` group. The witness loop and the cover search read masks over
  the same rows; answer uniqueness and clue necessity are group counts over the
  surviving mask. The pass dedups accepted definitions by prompt identity.
- **Consequences:** Answer resolution is linear in candidates per answer
  meaning; `max_cover_expansions` remains the only super-linear bound. Candidate
  row order is the stable hash order, so the projection is deterministic and
  part of `constructor_version`.

## TG-12 — R-5 is a P1 quality gate, not a symbolic engine

- **Status:** accepted (2026-11-25); implemented (2026-12-03).
- **Context:** R-5 was P0 and phrased as LLM-model behaviour. A per-task check
  of whether an answer is text-derivable would need closed forms for booleans,
  CadQuery selectors, and topology, which is a symbolic CAD kernel. The CAD
  graph already records the operation that produced each entity and the state
  chain, so the answer's dependency depth is available without a second geometry
  engine. The check must reject before the definition is persisted; an audit
  after `03b` would persist a task it already knows is shortcut-prone.
- **Decision:** `03b` runs a P1 `shortcut_resistance` validity rule. It calls
  the standalone `evaluateShortcutResistance(subject, graph)` function in
  `shortcut_resistance.go`; the policy is the closed `r5-v1` record in that
  file, not a per-call argument, so two callers cannot disagree about the floor
  or the topology list. The function resolves the answer dependency chain from
  the subject's containing state, records the operation count and topology flag,
  and returns `pass`, `fail`, `not_applicable`, or `unknown`. `fail` and
  `unknown` reject a shape-required definition; the failure row names the check
  and carries the count, the topology flag, and the reason. No chain is stored
  and CadQuery is not executed. A P0 run does not evaluate the rule; the pass
  reads the run's `implementation_scope`.
- **Consequences:** A shortcut-prone definition is a failure row, not a
  `TaskDefinition`. The release schema and the release-check policy are
  unchanged. The P1 release report counts the rejections and records the
  threshold and topology list. The function stays in `03b` until a second
  consumer appears; only then does it move to a shared package.

## TG-13 — The M2 fact vocabulary is closed and its thresholds are midpoints

- **Status:** accepted (2026-11-27).
- **Context:** "Construction is supply-driven from the facts a graph actually
  has" (`TG-6`) does not say which facts exist. Without a closed vocabulary two
  constructors over one graph produce different tasks, `max_construction_facts`
  truncates an arbitrary order, and there is no rule for the threshold of a
  property clue about the target itself. `DS-REQ-31` fixes the threshold rule
  for a reference ("between two candidate values at least the clear-case margin
  from each") but the constructor applies the same rule to the target's own
  measurement, and that application was unwritten.
- **Decision:** The fact vocabulary is closed per `constructor_version` and
  listed in
  [`a-construction.md`](03b-construct-task-definitions/a-construction.md#fact-vocabulary):
  a categorical feature equality, a measurement threshold or range, and a named
  relation to a filtered reference set. A categorical value is emitted only when
  `prompts.yaml` has a label for it. A relation fact is emitted only for a
  relation whose phrase is in the P0 clue vocabulary and only in the direction
  that phrase reads: `P0-W4a` uses `adjacent_to` between faces and `has_edge`
  with the target edge on the contained side. A measurement threshold is the
  canonical midpoint between two adjacent distinct candidate values and is
  emitted only when it is at least the clear-case margin from both. A fact is
  kept only when it is true of the witness and its extension is a proper,
  non-empty subset of the possible set. Facts are ordered by extension size
  ascending, then by the stable hash of the typed check, so the truncation keeps
  the most discriminating facts.
- **Consequences:** A graph with `n` distinct values of one measurement supplies
  at most `n - 1` one-sided threshold facts per witness, so the fact count is
  linear in the candidate set and the cover bound stays meaningful. The
  vocabulary and the order are part of `constructor_version`: adding a fact kind
  is a new constructor version and a new decision. `P0-W4a` implements the
  vocabulary for `solid_state`, `face`, and `edge` targets and the `volume`,
  `area`, and `length` answer meanings, with the face surface kind and face
  position reference conditions. `P0-W4b` extends it with comparison,
  measured-angle relation, provenance, and direction properties, and with the
  face-direction, measured-value, and earlier-clue reference conditions
  (`TG-14`). Aggregation stays P1.

## TG-14 — The `P0-W4b` fact vocabulary is the closed base plus seven additions

- **Status:** accepted (2026-11-28).
- **Context:** `TG-13` closed the four `P0-W4a` facts and said `P0-W4b` would
  add comparison, measured-angle relation, provenance, and direction facts, and
  the face-direction, measured-value, and earlier-clue reference conditions, but
  no contract named
  their predicates, thresholds, reference conditions, or prompt templates. A
  constructor version that adds a fact kind without those four columns is not
  reproducible: two implementations disagree about what a fact means and which
  facts are renderable.
- **Decision:** The `P0-W4b` fact vocabulary is the `P0-W4a` base plus seven
  fact kinds: direction property, measured-angle relation, comparison,
  provenance, face-direction reference, measured-value reference, and
  earlier-clue reference. The full table, with clue type, predicate, reference
  condition, threshold rule, and template ID per kind, is
  [`a-construction.md`](03b-construct-task-definitions/a-construction.md#fact-vocabulary).
  A measured reference and an angle use the `TG-13` midpoint rule over their own
  distinct value pool, at least the clear-case margin from every value; a
  comparison has no cut because it compares two measured values and the
  difference must clear the margin. A provenance fact carries a typed operation
  or CadQuery profile expression, not a graph entity ID (`MC-99`). A fact whose
  template ID is absent from `prompts.yaml` is not emitted. Aggregation stays
  P1.
- **Consequences:** The vocabulary is closed at `constructor_version`, and a
  later kind is a new decision and a new version. The constructor, the
  support-table derivation, and `04` read the same table: a fact that cannot be
  rendered is not a fact. The P0-W4b matrix rows for comparison, provenance, and
  the three reference conditions are covered by a fact kind rather than by a
  per-task exception.

## TG-15 — A census read is per shard part, not per program

- **Status:** accepted (2026-11-28).
- **Context:** `02c` writes one part per shard, with many programs in the same
  `nodes`, `relations`, and `measurements` files
  ([`run-contract.md#42-flush-rule`](../../run-contract.md#42-flush-rule)).
  `03a` receives one program entry per program, each naming its shard part, and
  decoded that part once per program before filtering rows by `program_id`. On
  the `P0-W4b` full pool (1,222 programs in 16 parts, 3.0 GB of graph Parquet)
  that decoded 239.7 GB; one 226 MB part measured 4.39 s and 4.21 GB of
  allocations, so the census alone was a 65-minute single-core stage at 84% of
  one core. The census is a per-program function; only the allocation is
  global.
- **Decision:** `03a` groups programs by their `02c` part, decodes each part
  once, and derives every held program's census from that decode. Parts decode
  concurrently up to `min(--jobs, part count, floor(available_memory / 1.3
  GiB))`; entries merge in `program_sha256` order, so the plan is byte-identical
  to a serial read. The row type names only the columns the census reads.
  Cancellation is checked between parts and between programs. `03b` has the
  same read shape; extending the rule to its pass is a separate change because
  its pass keeps a program's full graph view, not only the census indexes.
- **Consequences:** A full-pool census decodes 3.0 GB instead of 239.7 GB, at
  the same decode rate about 50 seconds single-core and less in parallel. One
  decoded part measured 1.23 GiB peak RSS, so the decode concurrency is
  `min(--jobs, part count, floor(available_memory / 1.3 GiB))`. This is a
  conformance fix to `TG-10` ("each program graph is read once per revision"),
  not a performance proposal under `DS-ADR-15`: it changes no graph row and no
  graph contract, and it cites the measured reduction. The remaining cost is
  Parquet decode itself, which the row projection bounds.

## TG-16 — A construction pass decodes its 02c part once

- **Status:** accepted (2026-11-28).
- **Context:** `TG-15` fixed the census read, but `03b` still called
  `loadGraph` once per program, and each call decoded the program's whole shard
  part. On the same 1,222-program pool that is another 239.7 GB of decode. The
  part holds about 80 programs, so holding a decoded part is a real memory
  bound, while the construction search is the CPU work that must stay parallel.
- **Decision:** `03b` groups its input by `02c` part, decodes one part at a
  time, partitions the rows by `program_id`, and runs up to `--jobs` programs
  of that part against the shared decode. A program's census, projection,
  clues, and answer read the view built from its partition; the decoded part is
  released before the next part starts. A shard read failure becomes an
  `internal` failure for each program in that part, and each program keeps its
  input index so accepted definitions merge in the deterministic order
  [`TG-3`](#tg-3--definition-identity-excludes-assignment) defines.
- **Consequences:** One 226 MB part measured 4.28 s, 5.2 GB allocated, and
  2.0 GB peak RSS with all 88 views live. The pool decodes 3.0 GB instead of
  239.7 GB. Parts do not decode concurrently: the decoded rows are the memory
  bound, so a second part would double the live set. Construction still uses up
  to `--jobs` cores within the part, and the next part starts only after the
  current one finishes. This changes 03b's scheduling rule, so
  `run-contract.md` §4.5 names the one-part-at-a-time decode.

## TG-17 — A dev run reuses a program's definitions under a vocabulary identity

- **Status:** accepted (2026-11-29).
- **Context:** A `03b` pass over the pool is 384.8 s on the reference host, and
  `constructor_version` is part of `definition_sha256`, so a one-line
  constructor change rewrites every definition and re-runs the pass. `02b`
  answers the same cost with a dev key that omits the atoms a declared rule
  narrows (`DR1`–`DR2b` of the dev reuse plan). `03b` cannot copy that key: its
  exact unit is one task's definition, and a task cannot be recomputed without
  the construction search that produced it (`TG-10`).
- **Decision:** A dev run reuses one program's whole construction pass under a
  dev key. The key names the graph identity, the plan inputs that decide the
  program's task count, the definition and answer schema versions, and a
  constructor vocabulary version. It does not name `constructor_version`, the
  construction seed, or the search limits; those are atoms a declared
  invalidation rule narrows. The vocabulary version moves only when the closed
  fact, clue, and answer vocabulary or the choice-pool rule changes, so a
  vocabulary change is always a new key and a full pass, while a search,
  validity, or serialization change bumps `constructor_version` alone.
- **Consequences:** A constructor code change recomputes the units a rule
  selects and reuses the rest, and `units_reused`/`units_recomputed` report the
  split. A vocabulary change is a full pass, and an author who changes the
  vocabulary must bump both constants, because `TG-13` already requires the
  constructor version bump; a vocabulary change without the vocabulary bump
  would reuse stale rows. Assignment fields are in the key, so a replan that
  moves a split or a subset recomputes the affected families, while a plan
  revision that changes no request, attempt budget, subset, or split reuses
  every unit. A reused unit contributes its definitions, rejection rows, and
  deficits, but no construction cost sample, because it did not search.

## TG-18 — A class's retries are spent on no progress, not on the first request

- **Status:** accepted (2026-11-30).
- **Context:** `03c` incremented the retry counter of every entry it decided in
  a pass, while the controller applied one request. A construction class
  with 1,492 deficits therefore spent one full `03b` pass, recorded a retry
  against 1,488 entries whose change never ran, and could only retry the same
  first entry on the next run. The same pass also asked for a larger attempt
  budget for deficits whose candidate set was already exhausted, which no
  budget can enlarge.
- **Decision:** Only the entry the controller acts on records a retry. The
  controller measures the total remaining count before and after the `03b`
  re-entry; when it does not fall, the controller spends the retry budget of
  every remaining entry in that class in one ledger write. A construction
  reassignment is requested only for detail `construction_budget`; witness
  exhaustion records the `03b` fix. The escalation order and the one-program-
  request-per-round rule are unchanged.
- **Consequences:** A retry that adds nothing costs one `03b` pass per class,
  not one per entry, and the ledger names the entry that ran. A deficit that
  cannot gain a candidate no longer pays for a pass. The re-entry is still the
  whole `03b` pipeline stage; making it incremental is `O11` in the
  [`extraction-rerun-optimization` plan](../../../../../plans/nov/28/extraction-rerun-optimization.md#4-work-items).

## TG-19 — Release selection shares the release-check bound evaluator

- **Status:** accepted (2026-11-30).
- **Context:** `03d` selects the release set from the candidate pool and must
  enforce the release bounds. Today `03a::dimensionBounds` and `05::boundsFor`
  are separate arithmetic, and the rule that recognizes an impossible bound
  exists only in `05`. A strict "never exceed a release cap" rule would make a
  capped release unexportable whenever the supported value set is too thin for
  the cap — the case `05` already records as `infeasible` and does not block —
  and it would duplicate the bound arithmetic a third time.
- **Decision:** `03d` enforces the release bounds through the same evaluator,
  outcome set, and `infeasible` test as `03a` and `05`; it does not reimplement
  the bounds. The outcome set is owned by
  `05-validate-and-export-release/release-checks.md`. A bound the coverage floor
  makes impossible is `infeasible`: recorded, not blocking, and not a
  `known_miss`, because there is nothing to accept. A
  satisfiable bound the pool could not fill is a miss: the fill loop may
  re-enter with a bounded top-up, or the owner accepts it as a `known_miss`.
  Only the evaluator emits `infeasible`; the row's `detail` names the missing
  cells; selection never drops a supported value or a task to make a bound
  hold; and selection proposes a `known_miss` but never accepts one. The
  candidate level may exceed a release cap under `candidate_maximum`; selection
  enforces the release level under `release_maximum`.
- **Consequences:** A strict "never exceed" rule is rejected, because coverage
  is already an enforced check: the cap row must not add a second, unactionable
  blocker for the same defect, and a release with too thin a supported set stays
  exportable only through the recorded `infeasible` plus the owner's
  `known_misses`. `03d` and `05` cannot disagree about what `infeasible` means,
  and the release-check parity test is the acceptance test. The outcome is
  named `infeasible`, not `superseded`: `superseded` stays reserved for a
  decision or document replaced by a newer one, so an impossible bound is not
  mistaken for a versioned replacement.

## TG-20 — Task generation is demand-led over measured supply

- **Status:** accepted (2026-11-30).
- **Supersedes:** `TG-6`.
- **Context:** `TG-6` made generation supply-driven by default because `01b`
  selects the pool before `02` builds graphs, so a cell-level demand query would
  reverse stage order or force a larger execution pass. In practice the
  constructor took the facts a graph happened to have, and the release collapsed
  into the lexical and family-allocation defects recorded in
  `plans/nov/30/task-balancing-diagnosis.md`.
- **Decision:** `03b` fills a measured target ledger. The scheduler chooses a
  target cell, uses the measured capability profile to choose a program, and
  constructs the requested shape. The census remains the upper-bound filter;
  the measured capability profile is the lower bound and yield. `01b` stays
  metadata-based: the scheduler selects only from the current pool and expands
  it through the existing slow loop when the measured capacity is short. A
  cell-level request is the normal path, not a last resort. The `forced` flag
  and naturalness check apply only to an exploration request above the measured
  maximum; an ordinary demand-led request is not forced.
- **Consequences:** `capability_deficit` remains a deficit class, read from the
  measured capability profile rather than the census alone. `03c` handles a true
  capability or capacity miss. The fill loop, target ledger, and measured
  capability profile are the demand-side contract. The reversal is Q16 in
  `plans/nov/30/task-balancing-work-list.md`.

## TG-21 — Release selection is the final 03 sub-step

- **Status:** accepted (2026-11-30).
- **Supersedes:** `TG-5`'s "no separate post-construction selection stage"
  consequence.
- **Context:** `TG-5` planned quotas first and constructed into that plan. The
  10,000-task release is a sample of a larger candidate pool, and `05` must
  validate a release the selection has already chosen. The quota-first rule
  still holds; the "no selection stage" consequence does not.
- **Decision:** `03d-select-release-tasks` is the final `03` sub-step, before
  `04`. It selects the release set from the accepted candidate definitions
  through the shared release-check evaluator (`TG-19`). It is not part of the
  fill scheduler. `05` validates and exports; it does not select.
- **Consequences:** The `03d` doc and its mirrors are required. Selection runs
  before `04`; the `04` renderability contract means no backfill path is needed
  (Q13). `TG-5`'s "no separate stage" sentence is retired.

## TG-22 — The target ledger replaces the deficit ledger

- **Status:** accepted (2026-11-30).
- **Context:** The deficit ledger carries accepted and remaining counts per
  family and quota target. The target ledger carries the same counts per
  `(split, task reasoning step count, dimension, value)`, and a deficit is
  `target - accepted`. Two documents would duplicate the counts and disagree
  after a replan.
- **Decision:** `03b` writes the target ledger; `03c` reads and writes it. A
  deficit is derived, not stored as a second document. A `DeficitDecision`
  attaches to the target row or to a decision log keyed by that row. The
  family-level allocation disappears with the per-program schedule.
- **Consequences:** `03c`'s input and output and `03b`'s ledger contract change.
  The terms "deficit ledger" and "deficit entry" become the target row's
  remaining count. The ledger stays a JSON control document.

## TG-23 — The construction budget is per request

- **Status:** accepted (2026-11-30).
- **Supersedes:** the per-family budget half of `TG-10` and the
  `construction_budget` detail name in `TG-18`; the one-pass-per-program rule
  and the count-based search bounds stand.
- **Context:** `TG-10` budgeted attempts per
  `(family, task reasoning step count)` because one accepted definition fills
  several quota targets. The demand-led scheduler now issues per-request work
  with a desired count, an attempt budget, and a search budget. A family-level
  budget would be spent by requests that do not share a candidate set, and it
  would hide which request exhausted its budget.
- **Decision:** Each request carries `attempt_budget` and `search_budget`. The
  run carries `fill.max_total_attempts` and `fill.max_total_expansions`. The
  plan carries no family-and-step attempt budget. The dev unit stays per
  program, because the construction search cannot be split into tasks without
  re-running it (`TG-10`). Per-request units are a `TG-10`/`TG-16` change.
  `max_cover_expansions` remains a `scope-constants` and `constructor_version`
  input.
- **Consequences:** `construction_attempt_multiplier`,
  `high_rejection_attempt_multiplier`, and `construction_attempt_budgets` leave
  the plan. The stop detail names the exhausted budget, so `03c` can distinguish
  an attempt gate from a search cap and a candidate-exhaustion case. A budget
  change is still a new `constructor_version`, so it cannot silently change an
  accepted definition.

## TG-24 — A reassignment names a capacity change and a request-attempt hint

- **Status:** accepted (2026-11-30).
- **Context:** `TG-23` removed the family-and-step attempt budget from the
  plan, but `03c` still had to distinguish an `attempt_gate` stop from a
  capacity stop. The `03c` contract said "raise the attempt budget", the `03a`
  replan contract said budgets belong to `03b`, and the typed control record
  named neither change exactly.
- **Decision:** `ProgramReassignmentRequest` carries one closed
  `ReassignmentChange`:
  - `add_family_capacity` — add an unassigned family or program to the split;
    `03a` applies it;
  - `relax_target` — relax one target within its plan bounds; `03a` applies it;
  - `raise_request_attempts` — raise one request's construction attempt budget;
    `03b` reads it from the ledger decision and applies it;
  - `no_change` — record that the request cannot be applied.

  The plan stores no family task quota, family task reasoning step quota, or
  family attempt budget. A `raise_request_attempts` change takes a new plan
  version only because the controller re-enters `03b` through the plan revision;
  the plan content is otherwise unchanged. `search_budget` is still a
  `scope-constants` and `constructor_version` change, not a reassignment.
- **Consequences:** `03a` applies capacity and target changes only; `03b` reads
  the attempt hint when it builds the target's requests. The control record, the
  typed models, and the `03a`/`03b`/`03c` mirrors name the same four changes.

## TG-25 — The fill scheduler ranks by normalized deficit, not scarcity

- **Status:** accepted (2026-11-30).
- **Supersedes:** `TG-2`'s scarcity-first tie-break and the `entity_counts`
  scarcity sentence in `algorithm/program-capability-census.md`.
- **Context:** `TG-2` ordered a tier by the number of active programs that
  support a target. That count ignores how much of the target remains and how
  much the current batch has already assigned to a program. It also duplicates
  the eligibility test and leaves the per-program share penalty unused, so a
  common cell can be taken by the first programs scored.
- **Decision:** within a priority tier, rank by
  `normalized_deficit = remaining / max(1, candidate_target_count)`, divided by
  `1 + share_penalty`, where `share_penalty` uses accepted plus in-batch
  reserved counts per program. Then order by `probe_success_rate` descending,
  `expected_attempts` ascending, and the plan-seed stable hash. Reserving a
  request updates the program's share penalty before the next pick.
  `entity_counts` is not a ranking input; it remains a candidate-count input for
  per-step coverage.
- **Consequences:** A rare cell appears early because its normalized deficit
  stays large while common cells are filled, not because a separate scarcity
  count sorts it first. `TG-2`'s priority order and overfill rejection stand.
  The ranking is one rule in `03b/d-fill-scheduler.md` and its mirrors.

## TG-26 — Construction and release selection share one deficit-fill core

- **Status:** accepted (2026-11-30).
- **Context:** `03b` ranks construction requests against the candidate target
  ledger, but `03d`'s contract used a hash-order admission pass over the
  release targets. The redesign is demand-led: the release must be chosen
  against the release demand, not sampled by hash. A clue row could then only
  be a hard veto, which drops a coverage or volume task, or an ignored output,
  which leaves the imbalance to the final check.
- **Decision:** `03b` and `03d` share one deficit-fill rank and driver
  (`algorithm/deficit-fill.md`): tier, then
  `normalized_deficit / (1 + share_penalty) - soft_penalty`, then the
  consumer's tie-breaks, then the stable hash. `03b` supplies candidate
  targets, named-row credit, no soft rows before construction, and the probe
  and expected-attempt tie-breaks. `03d` supplies release targets, exact credit
  for every row, named rows as hard admission rules, clue rows as soft scores,
  and a bounded one-for-one swap repair. Selection is a release-level fill;
  the hash is only the tie-break.
- **Consequences:** The `03d` "within a tier, stable hash" selection rule is
  retired. The repair is bounded by `release.repair_swaps`; a residual soft
  violation is a selection outcome, not a silent drop. The two consumers share
  the rank but not the actions, credit, or constraints; they do not converge to
  the same set. The candidate fill decides what exists; the release selection
  decides what ships.

## TG-27 — A target search harvests a shorter first cover only for unfilled rows

- **Status:** accepted (2026-12-01).
- **Context:** The previous supply-first loop enumerated what the graphs could
  make, accepted the easy cells, and left the deeper targets as deficits. The
  replacement is demand-first: a program is visited because it can fill a
  specific target row. A target-length cover search also passes through
  branches that cover the answer group earlier than the target. Those branches
  are dead ends for the target, because extending them would add redundant
  clues, but they already did the work that proves the shorter chain.
- **Decision:** The cover search is a target-first depth-first search from
  `possible_answers` and the witness's answer group. It checks coverage at
  every depth. A branch that first covers before the target is pruned for the
  target and may be emitted at its own step count only when the category,
  answer meaning, and answer format rows at that step still have remaining
  capacity, capped by the program's remaining task capacity; otherwise it is
  discarded without a validity pass. A harvested shorter task fills only its
  own row, never the target row, and spends no budget beyond the work the
  target branch already did. The target request keeps its reserved effort. A
  failed target search is `no_cover` or `unknown(budget)`, not a reason to
  ladder down or to treat a shorter harvest as filling the target.
- **Consequences:** One graph traversal can fill a deep target and salvage
  shorter rows from its dead ends, but it stays demand-first: the search order,
  the effort ceiling, and the acceptance rule are set by the target. A
  full shorter row produces no extra searches. The search remains DFS; it is
  not A*, BFS, or a longest-path solver, because the witness is fixed and the
  chain is an explanation, not a path to an arbitrary result. A target that is
  possible but cap-limited records `unknown(budget)` for a later pass; a target
  above the census bound is a supply miss, not a search failure.

## TG-28 — The 03a supply check is a per-row task-count bound

- **Context:** The plan acceptance rule said every quota target's count is at
  most the cell's supply, but a target row is one dimension and a task
  contributes one value per dimension. The formula did not say which programs
  are eligible, what a program's candidate supply is per dimension, how a
  revision's accepted tasks enter the check, or what "not sent to `03b`" means.
  A clue target is an occurrence count, not a task count, so the task-count
  formula cannot apply to it unchanged.
- **Decision:** The check applies to the target-category, answer-meaning, and
  answer-format rows. A program is eligible when its family is in the cell's
  split and its census supports the cell's value at the cell's step count: a
  `max_task_reasoning_step_count` entry for a category or meaning, a supported
  meaning with the native format for an answer format, or `multiple_choice` when
  a category has at least the five-entry choice-pool minimum. Its candidate
  supply is `entity_counts` for a category, the sum over the categories with a
  bound for a meaning, and the sum over the categories with a native or choice
  format for a format. Its remaining task capacity is
  `max(0, program_task_cap - accepted_by_program)`. The cell supply is the sum
  over eligible programs of `min(candidate supply, remaining capacity)`. New
  demand is the candidate target on the initial plan, or
  `max(0, candidate_target_count - accepted_in_cell)` on a revision. No eligible
  program records `quota_target_unassigned` with `remaining = 0`; a supply below
  new demand records `quota_target_infeasible` with `remaining = supply`; both
  keep the plan target. Clue-type and clue-reduction-form rows are not checked
  by this formula: their occurrence target is the clue list of the tasks that
  fill the parent cell. `quota_target_infeasible` classifies as
  `capacity_deficit`.
- **Consequences:** The check is per row and necessary, not a joint proof: a
  task fills one value per dimension and the per-program cap is shared, so rows
  that pass individually can still be jointly short. The census is an upper
  bound. A revision keeps the accepted tasks and bounds only new demand. The
  allocator reads the accepted definitions per program, the ledger is the work
  list, and the plan target stays for `05` reporting.

## TG-29 — The per-program attempt ceiling is allocated by rank water-fill

- **Context:** `fill.program_attempt_ceiling` was a per-program ceiling, but
  the per-request floor was the only enforced bound. The ceiling was not split
  across the program's requests, so the "one cell cannot spend the whole
  program's effort" rule had no formula and a low-step request could consume
  the ceiling before a high-step request was tried. The spend also has to
  survive a `03b` re-entry.
- **Decision:** One attempt ceiling `C = fill.program_attempt_ceiling` per
  program per plan revision; zero is unlimited. `03b` persists actual attempts
  in `TargetLedger.program_attempts`, keyed by `program_sha256`. The scheduler
  builds a batch in two phases. Phase one selects requests with their floors:
  `F_i = fill.attempt_budget`, or the higher `count` of a
  `raise_request_attempts` decision. Phase two orders each program's batch
  requests by the rank key and, with `R = C - spent(program)` and
  `S = sum(F_i)`: for `C = 0`, `budget_i = F_i`; for `C > 0`, a request's cell
  ceiling is `K_i = max(F_i, ceil(C * fill.cell_attempt_share))`; for
  `S <= R`, every request gets `F_i` and the extra `E = R - S` is offered in
  rank order, one request at a time, up to `K_i - F_i` per request; for
  `S > R`, requests take `min(F_i, remaining_R)` in rank order and the rest get
  zero and record `attempt_gate` without an attempt. The pass stops at the
  lower of the request budget and the program's remaining ceiling. A memo hit
  spends no attempt. Actual attempts update the capability profile and the
  ledger.
- **Consequences:** Every request has a floor before any request receives
  extra, so a low-step request cannot consume a high-step request's floor. The
  rank decides the extra and, when the floors exceed the ceiling, the last
  floors. The ceiling is per plan revision, not per pass. The ledger is the
  home of the per-program spend; there is no second count document.

## TG-30 — Capability measurement is one bounded probe above the maximum

- **Context:** The failure ladder was removed, so a failed request records its
  stop and does not search every shorter length. The capability profile still
  needs a measured maximum for a cell that was asked only for a shorter step;
  the census bound alone is an upper bound, not a measurement. Searching every
  shorter length in the normal failure path is the ladder the work removed.
- **Decision:** The scheduler may ask for at most `fill.exploration_budget`
  probe steps that advance the measured maximum per program per plan revision,
  counted in the ledger's `program_probes`. Each probe is one cover search at
  `measured_max + 1` with the cell's stable first witness and the request's
  `search_budget`; a `measured` probe advances the measured maximum by one, so
  a later probe tests the next step. It writes no definition, spends one
  attempt, and records
  `probe_status`: `measured` when a first cover exists, `none` when the search
  exhausts the candidate space, and `unknown_budget` when the expansion cap
  stops it. Only `measured` moves
  `measured_max_task_reasoning_step_count`; `none` blocks that step for the
  plan revision, and `unknown_budget` may retry with a larger cap. The probe is
  not a ladder: it never tries every shorter length and never accepts a task.
- **Consequences:** The capability profile carries a measured maximum and a
  probe status, and the scheduler can route a high-step target or record a
  capability miss instead of falling back to the census bound. A cap-stopped
  probe is not a measured maximum, so it cannot promote a target the
  constructor has not demonstrated.

## TG-31 — A settled deficit is keyed by supply identity, not by its remaining count alone

- **Status:** accepted (2026-12-02); code does not implement it.
- **Context:** `run0003` grew the plan census from 82 to 130 programs over three
  expansion rounds, but the 48 promoted programs never appear in a `03b`
  definition or capability profile. The ledger's earlier `no_request` and
  `accepted_miss` rulings survived because the remaining count did not grow;
  `03b` skipped every settled row, found zero requests, and set
  `fill_complete`.
- **Decision:** the target ledger records a **supply identity** with every
  settled ruling: the program SHA set, graph identities, capability profile
  hash, constructor version, and support-table hash. A row is not scored only
  while its remaining count is at or below the recorded count **and** the supply
  identity matches. The capability part of the identity is the measured
  capability evidence (measured maximum, probe status, completion status), not
  the accepted or attempt counts: construction yield is not supply, or every
  pass would reopen every settled ruling. When the supply identity changes,
  every settled `no_request` and `accepted_miss` ruling for a construction or
  capacity row is dropped; demand-side `plan_conflict` and structural rulings
  stay. A
  construction underfill with no retryable stop detail is `unknown`, not a
  settled `no_request`, and the next round scores it again. `03c`'s early
  return compares the supply identity before it treats the ledger as settled.
- **Consequences:** a promoted program is scheduled on the next pass; a resume
  with unchanged supply still does not retry a settled deficit; a demand-side
  impossibility is not retried by merely adding programs.

## TG-32 — Support is a joint cell, and the plan intersects it with the pool census

- **Status:** accepted (2026-12-02); code does not implement it.
- **Context:** `03a` planned independent marginals. A task needs one value from
  every dimension, so operation and material change could each be “supported”
  while the pair was not. The support table is fixture-based and marginal, so it
  cannot answer whether a joint cell exists.
- **Decision:** the support table gains one split-independent joint row per
  `(task_reasoning_step_count, target_category, answer_meaning)` whose witness
  uses an implemented clue type and reduction form. The plan keeps a planned
  cell `(split, step, category, meaning)` only when the witness is valid and at
  least one program in the split has a census bound at that step. A supported
  cell with no eligible program is a plan-time `capability_deficit`, not a `03b`
  request. A category or answer meaning in no admitted cell gets a zero target
  with `quota_target_unassigned`; the marginal allocation sizes only admitted
  values, so it cannot demand a pair the joint set did not admit. This is not
  the five-way cross-product: answer format is derived and clue type stays
  observed.
- **Consequences:** the plan cannot ask for an unconstructible joint cell; a
  hard cell stays first when it has a program; the scheduler no longer discovers
  joint impossibility at runtime.

## TG-33 — The plan uses one implemented vocabulary, not a P0/P1 release boundary

- **Status:** accepted and implemented (2026-12-02). The former release-filter
  defect is fixed by this decision.
- **Context:** `SupportVocabulary` returned the same value set for P0, P1, and
  P2; `03d::releaseScopeValues` hardcoded P0; the P0 support table was witnessed
  by P1 clues. Making the vocabulary scope-specific would duplicate it and
  codify the split.
- **Decision:** one implemented vocabulary is shared by every release.
  `implementation_scope` is metadata for the batch that landed a value, not a
  filter. `03d` selects every implemented value. The P0/P1 release rows become
  reporting labels or disappear. A P0 safety-net release may be smaller, but it
  is not a filtered vocabulary.
- **Consequences:** P1 values land once; there is no second support table; the
  operation/provenance contradiction disappears because the support table and
  the selection read the same implemented vocabulary.

## TG-34 — The split task reasoning step quota is a fill dimension

- **Status:** accepted and implemented (2026-12-02).
- **Context:** `03b` read the step quotas only as a split total. Train step 3
  ended at 63 of 123 while steps 4 and 5 were close to plan; the candidate pool
  had the wrong shape before selection.
- **Decision:** the scheduler tracks the candidate step remaining per split. A
  cell request is skipped when its split's step target is met, even when the
  split total is not. The step target is
  `candidate_step_quotas[split][step]`; the split total is their sum. The
  selection keeps its synthetic step rows, so the fill and the selection use the
  same limit.
- **Consequences:** an easy high step cannot crowd out an underfilled lower
  step; a dev sample with oversampling 1 still has a planned step shape.

## TG-35 — Answer format is derived and clue type is observed

- **Status:** accepted and implemented (2026-12-02).
- **Context:** every answer meaning has one native answer format, so the format
  rows are a projection of the meaning rows. Allocating both independently
  created plans that no task set can satisfy. Clue type is a consequence of the
  clue chain and cannot be steered by a quota.
- **Decision:** `answer_format` is removed as an independent planning
  dimension; its target and check are projected from the meaning plan. Clue
  type and clue reduction form are observed outputs; the selection may keep them
  as soft scores and the bounded repair, but the fill does not treat them as
  demand. The plan still publishes the rows for reporting and the `05` checks.
- **Consequences:** the plan and the release check cannot disagree about a
  format; the clue rows stop producing `plan_conflict` deficits.

## TG-36 — A measured maximum is a hard ceiling only after a complete search

- **Status:** accepted (2026-12-02); code does not implement it.
- **Context:** `capabilityProfileUpperBound` caps a cell at the measured
  maximum, but a request cut by `search_budget` or `attempt_gate` can leave
  `measured_max = 0` and remove the cell from later rounds. “No cover” and “ran
  out of budget” are different measurements.
- **Decision:** the capability profile records a completion status and last stop
  per cell: `measured`, `no_cover`, `search_budget`, `attempt_gate`,
  `rejected_<check>`, or `not_attempted`. Only a complete `no_cover` at the
  requested step may set a hard measured maximum. A budget cut is `unknown` and
  leaves the cell eligible for a retry with a larger per-request budget. A probe
  may ask the demanded step when the recorded maximum came from a budget cut.
- **Consequences:** a failed search no longer ratchets a cell off after one
  budget cut; retries distinguish “not allowed to try” from “proved no chain.”

## TG-37 — A runtime capability fallback is a three-valued proof

- **Status:** accepted (2026-12-02) as a fallback only; code does not implement
  it.
- **Context:** `03c::anyProgramHasCapability` treats any capability profile row
  as capability, even with 0 accepted, so operation is classified capacity and
  expansion rounds are wasted. A cell-level classifier could still stop a
  constructible cell if it treated a budget cut as a negative.
- **Decision:** the fallback is used only for a cell that passed plan-time joint
  support and pool census. It returns `Positive` (a capability profile with
  `accepted_count > 0`, or a measured step at the requested step), `Negative`
  (every eligible program attempted at the requested step and ended in terminal
  `no_cover`), or `Unknown` (no attempt, budget cut, attempt gate, validity
  rejection, or stale profile). Only `Negative` is `capability_deficit`;
  `Unknown` stays a construction retry or probe. The row's own
  `AllocationDetail` wins. The family roll-up is not a capability proof.
- **Consequences:** a new program or a budget-cut cell is never declared
  impossible; operation is fixed at plan time, not by the fallback.

## TG-38 — A construction part's tail overlaps the next part

- **Status:** accepted (2026-12-03).
- **Context:** `TG-16` made `03b` decode one part at a time and construct up to
  `--jobs` programs of that part. On a small pool a part holds about six
  programs, and a fill round can touch only one program per part, so a pass
  constructs serially while the permits sit idle; a measured pass used about two
  cores with `--jobs 4`. The decode-once rule is not the problem; the residency
  rule left the permits idle between parts.
- **Decision:** `03b` still decodes each part once per sweep, but decoded parts
  stay live and construct concurrently within a memory budget. The budget is
  half of available memory, or 4 GiB when the host's available memory cannot be
  read. One live part is charged at eight times its Parquet bytes, with a 64 MiB
  floor and a 2 GiB charge when its bytes cannot be read; the factor is the
  measured decode-and-view inflation (`TG-16` measured a 2.0 GiB peak for a
  226 MB part). The `--jobs` semaphore is global across the live parts, so
  constructor concurrency is unchanged; only the between-part idle time is
  removed. The budget is a scheduling input, not a unit identity or an
  execution-environment field.
- **Consequences:** a program's rows are handed to its constructor and removed
  from the part partition when it takes a permit, so a drained part stops
  pinning its finished programs' rows even while the part is still charged. At
  `--jobs 1` the pass still constructs one program at a time and decodes parts
  only as the budget allows. A 30 MB part costs a 240 MB
  charge, so a small pool keeps most of its parts live; a 226 MB part costs
  1.8 GB, so a 16 GB host keeps about three live. The worst-case live set is the
  budget rather than a fixed part count. Each part is decoded once per sweep and
  the writer sorts each part by task id, so the construction schedule does not
  change the bytes: a `--jobs 1` pass and a `--jobs 4` pass write identical
  parts.

## TG-39 — Meaning allocation follows the meaning deficit, not the enum order

- **Status:** accepted and implemented (2026-12-03).
- **Context:** A cell's count is often smaller than the number of answer
  meanings the program can construct. The coverage pass took those meanings in
  `AnswerMeaning` enum order, so a meaning late in the enum could receive no
  unit even when its ledger row carried the largest remaining deficit. The P1
  mixed run exposed it on the step-1 solid-state cell: extent had the largest
  remaining row, membership and volume followed, but the four train slots went
  to earlier enum values and extent built zero tasks. Geometry did not make
  extent rare; the allocator's order did.
- **Decision:** the coverage pass orders supported meanings by unreserved
  remaining count descending, with `AnswerMeaning` enum order as the tie-break.
  The remainder pass keeps the largest-remainder deficit weights. A meaning
  with a positive remaining row cannot be starved by a meaning whose row is
  already filled while the cell still has units to allocate.
- **Consequences:** the first unit of a cell goes to the meaning with the
  largest remaining demand, and coverage is per meaning rather than per enum
  position. The plan's own over-demand is still a plan defect: this change makes
  the fill honor the meaning rows it is given, not make an infeasible marginal
  set jointly feasible.

## TG-40 — The Task reasoning step quota is allocated over the cells, and the marginals are their sums

- **Status:** accepted (2026-12-04).
- **Context:** `TG-32` made the task target-and-answer combination the
  coverage unit, but `03a` still sized `target_category` and `answer_meaning`
  with two independent `largest_remainder` calls. The joint table was only an
  admission filter, so the marginals did not have to form a realizable cell
  matrix. On the 2026-12-03 P1 dev sample the step-1 train plan asked for six
  `extent` tasks while only four `solid_state` tasks existed at that step;
  `extent` is supported only on `solid_state` at step 1 (`DS-ADR-24`).
  `03b` could only underfill the row or take the other meanings' slots in the
  same category. The residual came from the split-wide meaning cap: after the
  higher steps spent the capped meanings' budgets, the step's remaining units
  were dumped onto the only uncapped meanings.
- **Decision:** the step is allocated in two stages. The admitted categories
  are sized by the existing category allocation; each category's count is then
  split over the meanings that category can answer, with one task per meaning
  when the count allows it and the remainder by the meanings' conditional
  shares. `answer_meaning` is the sum of the cells, `answer_format` is its
  native projection, and `target_category` is the category count, which is the
  sum of its cells by construction. The split-wide meaning cap is repaired only
  when the supported meanings' caps can cover the Split task target; when they
  cannot, the plan records `cap_conflict` and keeps the joint counts rather
  than dumping the residue onto the meaning with room. The identity clue floor
  is a move inside the same category. A support table with no joint rows keeps
  the pre-joint independent allocation as a fallback.
- **Consequences:** a meaning can no longer be planned beyond the cells that
  host it, and the category and meaning rows are jointly realizable. A cap that
  the support structure cannot satisfy still records `cap_conflict` and keeps
  the step total. The P1 meaning cap is one such case: eight supported meanings
  at 10% carry at most 80% of the split, below the 95% that steps 2–9 hold, so
  the plan reports the conflict rather than inventing support

## Pending

Requirements-level decisions live in
[`../../../requirements/decisions.md`](../../../requirements/decisions.md);
implementation decisions that span pipeline stages live in
[`../../../implementation/decisions.md`](../../../implementation/decisions.md).
