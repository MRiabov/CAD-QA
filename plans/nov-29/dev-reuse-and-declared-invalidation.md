# Dev reuse and declared invalidation, 2026-11-29

**Status:** working plan, 2026-11-29. `DR1`, `DR2a`, `DR2b`, and `DR3b` are
implemented; `DR3`, `DR3a`, and `DR4` are open. It records the mechanism that
lets a dev run recompute only the units a change actually affects, the stages it
is enabled for, and the pass conditions. It is the operational answer to the
extraction rerun cost plan
([`../nov-28/extraction-rerun-optimization.md`](../nov-28/extraction-rerun-optimization.md)),
not a replacement for its `O3a`, `O3b`, and `O8` identity work.

**Why now.** A full-pool `02b` pass is about 36 minutes and a cold `02c` pass is
about 17.5 minutes before `O7`. A dev loop runs the extraction many times; the
owner runs dev about twenty times for three exact runs. The current cache is
exact: a changed extractor, scope file, or graph version rewrites every key, so
every dev run pays the whole pass even where no row can change. The declared
invalidation mechanism turns "the version changed" into "these units changed and
demand a rerun"; the rest are held at their previous result.

**Working terms.**

- A **dev run** reuses a unit when no declared rule selects it.
- An **exact run** (`--exact`) recomputes a unit when its exact identity
  differs.
- The **dev key** is the small content identity a dev run looks up: program, AST
  result, runtime schema, and canonicalization. It ignores the extractor
  versions, scope-constants values, limits, execution environment, and
  implementation scope.
- A **declared invalidation** is a YAML rule that names a changed atom, the old
  and new value, and the selection criteria.
- A **selection record** is the per-unit fact set a rule is evaluated against:
  AST methods and families, captured state summary, constants read, runtime
  status.
- A **held unit** is a unit whose dev entry is reused while its exact identity
  is older than the current manifest.

These are working labels. A label that enters a contract gets a glossary entry
first.

## 1. Which stages get the mechanism

The mechanism is one implementation in the shared cache layer. A pipeline stage
opts in; it is not built per pipeline stage. The enablement rule is measured
cold recompute on the reference host plus a plausible selective change:

> A pipeline stage enables dev reuse only when a cold pass exceeds 30 seconds
> and a change can plausibly select a proper subset of its units.

A pipeline stage below the threshold recomputes. Its exact cache still applies
when the identity matches; it gets no dev namespace, no provenance, and no
rules.

| Pipeline stage | Measured cold cost | Dev reuse | Reason |
|---|---:|---|---|
| `02b` execute CadQuery | about 36 min | **enabled first** | The dominant term; state capture is the long pole. |
| `02c` build CAD graph | 17.5 min before `O7`; 4.5 min at the mechanics commit | **measure, then decide** | `O3a` already keys each graph by program content. A `graph_builder` bump still invalidates all; enable only if that remains a regular pain above 30 s. |
| `03b` construct definitions | 384.8 s on the dev-cache pass | **`DR3b` implemented 2026-11-29** | Above the threshold; the dev unit is one program's construction pass (`DR3a`). |
| `01d` normalize, `02a` extract AST | about 2.5 min for a release seed, less for O8 scoped changes | **off** | `O8` already narrows the identity; a code change that invalidates all `02a` is rare and the pass is short. Revisit if measured above 30 s and regular. |
| `03a` allocate quotas | 34 s after `O9` | **off** | Just over 30 s and a global plan; the lookup machinery is not worth it. |
| `01a`, `01b`, `01c`, `01e`, `04`, `05` | seconds | **off** | Recompute. |

`02b` was the first implementation. `03b` is enabled from its measured 384.8 s
pass (`DR3a`, `DR3b`). `02c` stays on the exact path until `O7` is measured
again; a pipeline stage is never enabled by analogy.

## 2. The dev key and the cache namespace

An exact run keeps the current identity and the current cache layout. A dev run
uses a second key and a second namespace:

```text
cache/<pipeline-stage>/<exact-key>/...          exact entries
cache/<pipeline-stage>/dev/<dev-key>/entry/...  dev entries
cache/<pipeline-stage>/dev/<dev-key>/provenance.json
```

The dev key is the canonical JSON hash of:

- `program_sha256`;
- `ast_extraction_result_sha256`;
- `runtime_schema` and `canonicalization` versions, because a changed table
  shape or row order is structural, not stale;
- its own structural schema version.

It does not name the extractor versions, the scope-constants values, the
execution limits, the execution environment, or `implementation_scope`. Those
are the atoms a declared rule narrows.

`provenance.json` records the atoms the entry was actually produced under: run
id, component versions, the scope-constants values the pass read, the
capture plan, and the runtime status. It is a small control document beside the
entry, not a pipeline table and not part of the runtime hash. `ValidatePart`
ignores non-Parquet files, so the entry itself stays a pure part directory.

A dev hit reads `provenance.json` and evaluates the declared rules. If a rule
matches, the unit is recomputed; if none matches, the entry is reused. A dev
entry is never visible to an exact lookup, and an exact entry is never
overwritten by a dev run.

### Bootstrapping from existing entries

A new namespace starts empty, so the first dev run would miss every entry that
already exists under an exact key. That is the cache-adoption problem, and it is
solved on read, not by an offline migration command.

A dev lookup tries, in order:

1. the dev key;
2. the exact key composed from the current manifest;
3. a bounded legacy exact key. For the `O3b` transition this is the pre-`O3b`
   composition: the whole-file scope-constants hash and `implementation_scope`.

A hit at step 2 or 3 links the entry into the dev namespace and writes its
provenance. The exact entry is not rewritten and stays authoritative for exact
runs. A legacy entry that cannot be composed from the current manifest is a
miss, not an error; it is ignored.

The legacy list is a small versioned bridge in code, not a per-run flag. It
exists so the `O3b` cache is reused without a cold pass, and it is removed once
no live cache entry predates the dev namespace. This is the part of cache
adoption worth keeping: one extra key lookup and a link, with no semantic
checks, no refusals, and no separate command.

## 3. Declared invalidation

A change ships its declaration in the same commit:

```text
generator/config/invalidations/<change-id>.yaml
```

One file per change keeps merge conflicts out and lets an agent write the rule
next to the code it describes.

```yaml
schema_version: 1
id: 2026-11-29-probe-curved-faces
pipeline_stage: 02b-execute-cadquery
change:
  atom: runtime_extractor
  from: "5"
  to: "6"
when:
  any_state:
    face_count_gte: 8
    edge_count_gte: 16
reason: point-probe sampling now offsets from curved faces
```

A rule matches a unit when the unit's provenance has the old atom value, the
run names the new one, and the selection record satisfies `when`. A unit is
recomputed when at least one rule matches; otherwise it is held.

The criteria are a closed, typed vocabulary. A rule may only name a field the
selection record records:

- **Program** — `programs_any` for an explicit set; `feature_tags_any` from the
  selected pool.
- **AST** — `ast_methods_any`, `operation_kinds_any`, `feature_kinds_any`,
  `capture_families_any` (`state`, `workplane`, `selector`, `profile`, `value`),
  `state_count_gte`.
- **Runtime** — `any_state` with `face_count_gte`, `edge_count_gte`,
  `vertex_count_gte`, `volume_gte`, `is_valid`, `failure_kind_any`; and
  `runtime_status`.
- **Policy** — `constants_any`, naming the constants the unit read.

The selection record is computed from the AST document and the runtime summary
the entry already holds. A criterion that is not recorded is added to the
selection record before the rule that needs it, not inferred at match time.

The rule file is a work list, not content: it changes which units a run
recomputes, never a unit's rows. It is not part of the unit identity and does
not change a part hash. The finish line records the matched rule and atom for
each recomputed unit.

## 4. Run behaviour

For each unit:

1. Look up the exact key in exact mode, or the dev key in dev mode.
2. On a dev hit, evaluate the declared rules against the provenance and profile.
3. A matching rule recomputes the unit and overwrites its dev entry and
   provenance.
4. No matching rule reuses the dev entry.
5. No entry executes the unit and writes the dev entry.

Undeclared change:

- **Dev** reuses the held entry and reports the undeclared atoms (`runtime
  extractor 5 -> 6, no rule`) in the finish line and the dry-run report. This is
  the fast path.
- **Exact** recomputes the unit, because the exact identity differs.

A structural change (`runtime_schema`, `canonicalization`, or a pipeline stage
schema version) always yields a new exact and dev key, so it recomputes. That is
the one unavoidable full pass.

A rule never recomputes a state inside a program: the `02b` unit is one program
execution, and a state cannot be re-derived without running the program. A rule
that selects three programs recomputes three programs.

## 5. Agent interface

All commands are non-interactive and machine-readable on request:

- `generator run` — dev, rules applied automatically.
- `generator run --exact` — certification; no dev entries are read.
- `generator run --dry-run --json` — one record per unit: `reuse`, `recompute`,
  or `undeclared`, the matched rule id, and the changed atom.
- `generator run --force <program|feature|rule>` — recompute units the rules
  missed; an override, not the mechanism.
- `generator cache explain <program> --json` — provenance, selection record,
  matching rules, and the reason a unit was held or recomputed.

No prompts, stable exit codes, JSON output. A coding agent can inspect the
dry-run, write the rule, and run.

## 6. What this does not do

- It does not make a geometry or probe change selective. The measured families
  are 100% solid state and 100% CadQuery workplane, so a change that affects all
  states selects the pool. The iteration sample size is the lever for that case
  (`O2`, open question `Q1` of the rerun plan).
- It does not add a per-unit version ledger or dynamic execution tracing. Those
  are the expensive generalization; they become worth it only if the declared
  rules routinely select small sets and per-unit provenance is needed.
- It does not block release. A run records held units as provenance; `05` does
  not refuse it. If the owner releases, the owner releases.
- It does not enforce a 100-program iteration pass. The full pool is allowed;
  the slice is a smoke test an agent may choose.
- It does not add an offline cache migration command. Section 2 defines the
  read-through bootstrap: a dev miss tries the exact and bounded legacy keys and
  promotes a hit.

## 7. Work items

| Item | Change | Pass condition |
|---|---|---|
| `DR1` | **Implemented 2026-11-29.** Add the dev key, the dev namespace, `provenance.json`, and the read-through bootstrap (dev key, current exact key, bounded legacy exact key); enable `02b`. | A changed scope-constants value, extractor version, limit, or implementation scope leaves every `02b` dev key unchanged; three changed records recompute exactly three units and hit 997; an existing exact entry and a legacy `O3b` entry are both promoted into the dev namespace without recomputation; a missing legacy entry is a miss, not an error. |
| `DR2a` | **Implemented 2026-11-29.** Load, validate, and match the declared rules; add the selection record and the recompute log. | A rule loads and validates; a malformed rule is an input error; a matching atom, AST, capture-family, state-count, status, or any-state criterion selects the unit; a match recomputes and logs the rule and atom. The measured 200-of-1000 run is pending. |
| `DR2b` | **Implemented 2026-11-29.** `--dry-run` writes the reuse/recompute plan into the `02b` run directory and stops after `02b`. | An agent can inspect the full reuse/recompute set before spending CPU. The plan names each unit's decision, the origin of a reuse, the matched rule and atom of a recompute, and the changed atoms of an undeclared reuse. |
| `DR3` | **Measured 2026-11-29**: `02c` 227.2 s and `03b` 384.8 s on the dev-cache pass, recorded in [`../nov-28/extraction-rerun-optimization.md`](../nov-28/extraction-rerun-optimization.md#the-dev-cache-pass-2026-11-29). Enable a pipeline stage only if its cold pass exceeds 30 s and its rules select a proper subset. | Both stages are above the threshold; `02c` is enabled next, and a pipeline stage below it keeps no dev namespace. |
| `DR3a` | **Implemented 2026-11-29.** The `03b` dev key, the per-program read-through, and the declared-invalidation atoms and criteria for this pipeline stage. | The dev key omits `constructor_version`, the construction seed, and the search limits, so a constructor code change leaves every key unchanged; a unit whose dev entry exists and no rule selects is reused and counted in `units_reused`; a unit a rule selects recomputes, replaces its entry, and is counted in `units_recomputed`; an undeclared atom transition reuses the entry and is logged. |
| `DR3b` | **Implemented 2026-11-29.** Enable the dev namespace for `03b`; the step doc names the measured cost, the key, the entry layout, and the criteria. | A measured rerun after a constructor fix recomputes the units the rule selects and reuses the rest. The measured pass is pending. |
| `DR4` | Contract edits: `02b` caching, `run-contract` cache and CLI, and the enablement table. | The docs and the code agree; the enablement table names the measured cost. |

## 8. Verification

```bash
# DR1 and DR2: dev key, rules, and the 3-of-1000 case
(cd generator && go test -count=1 ./internal/run/ ./internal/shared/ ./internal/stages/02-execute-cadquery-and-build-graph/...)

# the agent-facing report is the run's finish line and the dry-run plan
go run ./generator run --dry-run ... && jq . <run_dir>/02b-execute-cadquery/dev-reuse-plan.json
```

The plan is one document at a stable path rather than a second output mode of
the run: the log stream is JSON lines, and an agent that wants the reuse set
reads one file with no filter and no `--json` switch to remember. A per-program
`cache explain` was dropped for the same reason: the plan already answers it for
every program, and a second command would have to rebuild the run's manifest,
scope constants, and rules to say the same thing.

The pass condition for the first slice is a measured run: three changed records,
three recomputed `02b` units, 997 dev hits, and the same rows a cold pass
produces for the three.

## 9. Risks

- **Under-declared rules reuse stale results.** That is the declared trade: the
  owner asked for speed over exactness in dev. The dry-run names every held unit
  and every undeclared atom, so the decision is visible.
- **Rules rot.** A rule's `from` value makes it inert once no unit is at that
  value. A test pins that an inert rule selects nothing.
- **Dev entries are reused by design.** They never enter the exact namespace; an
  exact run ignores them.
- **A cheap pipeline stage gets the machinery anyway.** The 30-second threshold
  is the answer; a pipeline stage below it is not enabled.
- **The legacy key bridge is wrong.** It is one composition, pinned by a test
  against the pre-`O3b` identity; an entry it cannot compose is ignored, which
  costs a recompute, not a wrong reuse.

## 10. Open questions

- **Q1.** Is the rule directory `generator/config/invalidations/` the right
  home, or should the step docs own the rule files?
- **Q2.** Does `02c` still exceed 30 s cold after `O7`, and is a `graph_builder`
  bump a regular enough pain to enable it?
- **Q3.** What is the measured `03b` construction pass on the pool? Enable only
  if it exceeds 30 s and its rules select a proper subset.
- **Q4.** Should the 30-second threshold be a config value or a Go constant with
  the measured cost in the step doc? The plan assumes the step doc owns the
  measurement and the code holds the enabled set.
