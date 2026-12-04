# Extraction decisions

**Parent:** [`README.md`](README.md).

**Status:** accepted for P0/P1, 2026-10-22.

This document records why the extraction contract has its current shape. The
contract remains normative; a decision explains the choice and its consequence.
An accepted decision is not silently rewritten. A change adds a new decision and
marks the old one superseded.

## EX-1 — Extraction is a module, not a standalone service

**Decision:** Extraction is a deterministic module inside pipeline stage `02`.
It has no network API, service database, independent trigger, or deployment
unit.

**Why:** The standalone feature-extraction service precedent applied to a
separate product with multiple consumers and its own lifecycle. Here the only
consumer is `02c`, inside the same pipeline stage. A service boundary would add
deployment, API, persistence, retry, and compatibility surfaces without a second
consumer.

**Consequence:** The contract owns input, algorithms, artifacts, versions, and
failures, but not service orchestration. Pipeline stage `02` owns execution and
artifact placement.

## EX-2 — Keep extraction IDs as strings; use UUIDv5 only in graph storage

**Decision:** `operation_id`, `state_id`, `entity_id`, `selector_id`,
`selector_result_id`, `workplane_id`, `profile_id`, and `alias_id`
remain program-scoped strings. `02c` derives graph UUIDs.

**Why:** The strings are readable in failures, review, and evidence, and they
carry enough identity when every row also carries `program_id`. UUIDs at the
extraction layer would add a second hash layer before the graph hash.

**Consequence:** Every persisted extraction reference carries `program_id`.
Extraction IDs are never global join keys. Random UUIDv4 is rejected because it
would break deterministic replay.

## EX-3 — P0/P1 use flat assignments and one CadQuery call per assignment

**Decision:** The accepted CadQuery program has module-level assignments only.
A call assignment has one top-level CadQuery call. Chained CadQuery calls are
rejected.

**Why:** The CADEvolve-C corpus is flat. A single call per assignment gives one
unambiguous `operation_id`, one program span, and one runtime result. Chained
calls would require assigning identity to intermediate receivers that never
appear in the CadQuery program.

**Consequence:** P2 may add chained calls only with a new identity and capture
contract. It must not weaken P0/P1.

## EX-4 — Fail closed

**Decision:** An unsupported module shape, method, expression, nested call, or
validation failure rejects the whole CadQuery program. There is no best-effort
or partial extraction.

**Why:** A partial CadQuery program AST extraction result or partial CadQuery
program runtime extraction result is worse than a failure record because
downstream stages cannot tell which fields are missing by design and which are
missing by accident.

**Consequence:** A failure emits no operations, aliases, CadQuery workplanes,
CadQuery profiles, CadQuery selectors, states, or entities that a
consumer could mistake for a CadQuery program AST extraction result.

## EX-5 — Reject `combineSolids`

**Decision:** `combineSolids` is not in the P0/P1 allowlist and is not rewritten
as `combine`.

**Why:** It is observed in CADEvolve-C programs but is not a CadQuery 2.7
method. Silently rewriting it would change the CadQuery program.

**Consequence:** Programs that call `combineSolids` fail AST extraction. The
local cache contains 701 CADEvolve-C-core, 41 ABC-C, and 3 ShapeNet-C affected
programs.

## EX-6 — Reject wire and solid CadQuery selectors

**Decision:** P0/P1 accept `faces`, `edges`, and `vertices` CadQuery selectors
only. `wires` and `solids` are rejected. `wire`, `Edges`, and `Solids` are
accessor/sketch forms governed by the method-signature contract, not
selectors.

**Why:** `02c` has no wire or solid entity category. Recording a selected count
without stable membership would be a partial CadQuery selector result and would
break the graph invariant that selected membership maps to entity nodes.

**Consequence:** The unique affected set is 1,208 of 60,896 CADEvolve-C-core,
5,248 of 763,062 ABC-C, and 423 of 105,200 ShapeNet-C programs: 6,879 of the
929,158 C programs (0.74%). The P pool is unaffected because P0/P1 uses
CADEvolve-C only. Supporting wire/solid selection later requires new graph
entity categories, fingerprints, topology records, and task bindings.

## EX-7 — AST workplane frames are intent; runtime frames are measurements

**Decision:** AST extraction records a CadQuery workplane frame only when it
can derive it from the CadQuery program. Otherwise `frame_status = unknown`.
`02b` always measures the executed frame.

**Why:** `workplaneFromTagged`, `transformed`, and face-derived workplanes need
runtime state. Guessing their frame in AST extraction would contaminate
intent with an unverified measurement.

**Consequence:** `origin`, `x_direction`, and `normal` are nullable in the AST
extraction result record. `02c` uses the measured workplane frame for graph
measurements.

## EX-8 — Capture the result, not the arguments

**Decision:** Instrumentation passes the operation ID, result variable, receiver
variable, CadQuery selector category, capture class, and an `evaluate` callable.
It does not pass evaluated receiver or argument values.

**Why:** The graph needs the produced state, CadQuery selector membership, and
before/after effect. Argument values are not required, and evaluating them
separately would risk double evaluation or require rewriting every argument
expression.

**Consequence:** The `evaluate` callable is evaluated exactly once. The recorder
uses the AST extraction result's `receiver_var` to look up the current runtime
state. A `RecordedAssignment` has no `receiver_value` or `argument_values`
field.

## EX-9 — Do not persist kernel handles or raw BRep

**Decision:** Persist stable entity IDs, canonical fingerprints, shape hashes,
measurements, and topology. Do not persist OCP/OCCT handles, raw BRep, or raw
shape files.

**Why:** Kernel handles are process-local and unstable. Raw BRep would add a
large mutable payload that the graph does not need. Canonical fingerprints give
deterministic identity and inspection evidence.

**Consequence:** A state is identified by its entity table and `shape_hash`.
Debugging exports are separate, non-pipeline artifacts.

## EX-10 — Aliases copy bindings; rebinding is rejected

**Decision:** `name = other_name` and `name = other_name[expr]` are aliases, not
CadQuery operations. Rebinding any target name is rejected.

**Why:** Aliasing must preserve the runtime state, CadQuery workplane, and
selected category without creating a fake operation. Rebinding makes receiver
history and closure timing ambiguous.

**Consequence:** An alias consumes an assignment index but no operation ID. It
creates no state, CadQuery selector result, effect, or graph operation.

## EX-11 — Only face, edge, and vertex membership is graph-addressable

**Decision:** Runtime selector results map to state entity rows only for faces,
edges, and vertices.

**Why:** Those are the entity categories in the CAD graph. A selected wire or
solid has no CAD graph entity to receive a `selected_by` relation.

**Consequence:** The runtime rejects a CadQuery selector category outside this
set during AST extraction, before execution. A selected value that has no
matching entity row is an `unmapped_entity` failure.

## EX-12 — Canonicalization is explicit and versioned

**Decision:** Floats round to 9 decimal places with round-half-to-even, `-0.0`
normalizes to `0.0`, JSON has sorted keys and no spaces, hashes are SHA-256 with
fixed prefixes, and every list has a documented order.

**Why:** Kernel enumeration order, Python float `repr`, and dictionary order are
not stable enough for byte-identical replay or cache identity.

**Consequence:** A change to precision, rounding, JSON encoding, fingerprint
fields, hash prefixes, or ordering changes `canonicalization_version` and
invalidates extraction caches and graph artifacts.

## EX-13 — Failure is data; no partial artifacts

**Decision:** AST rejection produces an AST rejection record. Runtime failure
produces a failure tombstone. Neither produces a partial CadQuery program AST
extraction result, partial CadQuery program runtime extraction result, or
partial graph.

**Why:** Downstream stages must distinguish rejected CadQuery programs from
successful ones without guessing. Failure reuse also needs an explicit cache
key.

**Consequence:** `02c` never receives a failed execution as a measurable state.
The release-level failures table copies these records; it does not reconstruct
them.

## EX-14 — Child process is for isolation and limits, not security

**Decision:** `02b` runs one CadQuery program per child process with a timeout
and address-space limit. It is not a security sandbox.

**Why:** CADEvolve programs are trusted build input. The child process protects
the dataset pipeline from crashes, runaway memory, and CadQuery global state; it
does not pretend to contain hostile code.

**Consequence:** No network or filesystem sandbox is part of the extraction
contract. Changing the timeout, memory limit, or environment changes the cache
key.

## EX-15 — P2 is outside this contract

**Decision:** Arbitrary Python control flow, chained CadQuery calls, near-miss
choices, and P-tier expansion are not P0/P1 extraction features.

**Why:** Each changes AST identity, runtime capture, or task construction in a
way that would weaken the P0/P1 invariants if added implicitly.

**Consequence:** P2 must add its own decisions and algorithms. The P0/P1
contract does not reserve partial P2 fields or accept P2 programs as best
effort.

## EX-16 — Method names are not enough

**Decision:** Every allowlisted call has a receiver, argument, result, and state
contract in
[`ast/algorithm/method-signatures.md`](ast/algorithm/method-signatures.md).
`fuse` is a qualified shape method, `Edges` and `Solids` are shape accessors,
`wire` returns a CadQuery workplane, and `newObject`/`add` are not solid state
producing.

**Why:** CadQuery exposes the same method name on different receivers, and the
CADEvolve-C programs use shape-level accessors after `val()`. Method-name-only
classification would accept calls that cannot exist or would assign the wrong
result binding.

**Consequence:** Receiver mismatch, unknown keyword arguments, and wrong arity
reject the program before execution. `newObject` and `add` do not create a solid
state; `combine` does.

## EX-17 — Kernel classification is explicit

**Decision:** Face surface and edge curve categories, face bounding boxes,
centroids, lengths, counts, validity, and solid detection use the exact calls
and closed mappings in
[`cadquery/algorithm/geometry-classification.md`](cadquery/algorithm/geometry-classification.md).

**Why:** CadQuery and OCP expose several plausible calls. A guessed mapping
would make extraction artifacts depend on an implementation choice rather than a
contract.

**Consequence:** A failed required kernel call is a `geometry_capture` failure.
Do not substitute zero, null, or a guessed category.

## EX-18 — Evidence is captured, not reconstructed

**Decision:** Effects, topology, and CadQuery selector results carry typed
evidence references at capture time, defined in
[`cadquery/features/evidence.md`](cadquery/features/evidence.md).

**Why:** A measurement without a reproducible state, entity, operation, span,
kernel call, or selector reference is not sufficient for answer evidence.

**Consequence:** An unresolved evidence reference rejects `02c`; it is not
dropped or repaired.

## EX-19 — Extraction-to-graph mapping is a separate algorithm

**Decision:** `02c` uses the CAD graph entity, relation, and measurement mapping
in
[`graph-construction.md`](graph-construction.md).

**Why:** The extraction contract owns extraction IDs and records. The graph
contract owns UUIDs, CAD graph entity types, relation categories, and
measurements. Keeping the mapping separate prevents either contract from
silently redefining the other.

**Consequence:** Every extraction record has a defined graph destination, and a
missing endpoint or measurement rejects the graph.

## EX-20 — AST extraction artifacts are typed

**Decision:** The CadQuery program AST extraction result uses the table columns
and nested models in [`ast-schema.md`](ast-schema.md), not JSON strings on the
bulk data path.

**Why:** Go and Python exchange Parquet tables. A typed schema makes joins,
validation, and hash inputs unambiguous.

**Consequence:** Expression trees are nested structs, and a schema change bumps
`ast_schema_version`.

**Superseded by:**
[`EX-27`](#ex-27--the-ast-extraction-result-is-one-program-row-with-a-canonical-json-document)
(2026-11-27). The expression tree is part of the AST document, not a nested
Parquet struct.

## EX-21 — Runtime artifacts are typed

**Decision:** The runtime model uses the table columns and nested models in
[`runtime-schema.md`](runtime-schema.md).

**Why:** `02c` consumes runtime tables across the Python/Go boundary. A typed
schema makes state, entity, evidence, and hash inputs unambiguous.

**Consequence:** Runtime rows are Parquet tables, not JSON payloads. A schema
change bumps `runtime_schema_version`.

## EX-22 — CadQuery execution amortizes the library import

- **Status:** accepted (2026-11-21).
- **Context:** `runtime.md` required a fresh child Python process per program,
  and the worker protocol started a Python process per request. Measured on the
  reference host, `import cadquery` costs 2.1–2.8 s and 451 MiB of resident
  memory. At 1,500 active programs that is 50–70 minutes of CPU spent before any
  geometry is evaluated, 7–9% of every 30-second execution budget, and a
  resident set that caps `--jobs` on a memory-limited host. Process isolation is
  the requirement; a fresh interpreter is not.
- **Decision:** `02b` execute CadQuery runs in a long-lived worker that imports
  CadQuery and OCP once, and forks a fresh child process per program. The child
  is a fresh address space, so no CadQuery or OCP state crosses programs. The
  30-second limit starts at the child's ready signal, not at process creation.
  The Go orchestrator runs a bounded worker pool per pipeline stage, not one
  process per request. `execution_environment` records only the environment
  class (`os_arch`, limits, preload setting, worker request limit), never host
  identity.
- **Consequences:** `02b` pays the import once per worker instead of once per
  program. A worker is replaced after a crash or after its request limit, so a
  leak is bounded. A cross-machine resume is a cache hit when the environment
  class matches. The import cost and the preloaded resident set are measured
  once per implementation scope and recorded with the run, not recomputed per
  program.

## EX-23 — 02b emits the extraction hashes; 02c copies them

- **Status:** accepted (2026-11-21).
- **Context:** `graph-persistence.md` let `02c` recompute `fingerprint_sha256`
  from the canonical entity table and `runtime_extraction_result_sha256` over
  the whole runtime result. `02b` had already derived both: `entity_id` is a
  hash of the fingerprint, and the success result carries
  `runtime_extraction_result_sha256`. Recomputing put a second implementation of
  the same canonical hash in Go, and the contract made a mismatch a graph
  rejection.
- **Decision:** `02b` emits `fingerprint_sha256` with `entity_id` and carries
  `runtime_extraction_result_sha256`; `02c` copies both. `02c` recomputes them
  only under `--force`, where a mismatch rejects the graph.
- **Consequences:** The normal path has one implementation of each hash, in the
  process that has the kernel values. A determinism bug is caught by the force
  check rather than by two implementations that can drift.

## EX-24 — Capability coverage is a release check over the contract set

- **Status:** accepted (2026-11-25).
- **Context:** A capability the extraction contract declares and no accepted
  graph realizes was invisible. The completeness report is per program, so it
  passes when each program has the rows that program implies; the census is a
  function of the accepted graphs, so it records the capability as absent; the
  support table is derived over fixtures, so that dimension value is
  unsupported with `no_valid_construction`. Every reader agreed and the dataset
  shrank silently.
- **Decision:** the extraction contract declares `MustExtractCapability`, the
  closed set of P0 capability cells, in
  [`validation.md`](validation.md#the-must-extract-capability-set). A cell is
  covered when at least one accepted program's `GraphCompletenessReport` carries
  it with `actual_count > 0`. `05` runs `extraction_capability_coverage` as an
  enforced `set_equal` check over the declared set and the realized declared
  cells, and blocks the export on a miss.
- **Consequences:** the declared side comes from the P0 marks of the vocabulary,
  not from a graph, so a capability cannot be removed by the corpus. Both sides
  of the comparison come from the declared set, so a realized P1 cell is not an
  unexpected value. The census and `capability_deficit` stay quota planning.
  Adding a P0 capability now adds a cell, a completeness row, and an
  extraction-graph oracle; removing one is a contract change, not a release
  decision.

## EX-25 — Pair distances use the specialized extrema classes

- **Status:** accepted (2026-11-27). Covers the measured residue over faces and
  edges; the vertex/straight-edge subset is a derived predicate (`DS-REQ-41`).
- **Context:**
  [`graph-content.md` §4.1](../../../requirements/graph-content.md#41-emission-rules)
  declares `distance` over face and edge endpoint kinds, and the distance is a
  kernel measurement. The generic OCC dispatcher, `BRepExtrema_DistShapeShape`,
  rebuilds a triangle set and shape maps on every call: measured on the
  reference host, 395 µs for two planar box faces, 42,454 µs for a cylinder's
  two end caps, and 1,095 µs for a curved pair. The specialized extrema classes
  — `BRepExtrema_ExtFF`, `_ExtCF`, `_ExtCC` — take the same face and edge
  sub-shapes directly and are exact: 18 µs, 13 µs, and 553 µs on those pairs,
  agreeing with the generic path at zero relative error on all 15 box face
  pairs. Reusing one dispatcher object (`LoadS1`/`LoadS2`/`Perform`) changes
  nothing, 420 µs against 430 µs, so the cost is the computation and not the
  setup.
- **Decision:** `02b` captures the dense residue of `distance` (a pair with a
  face or a curved edge) with the specialized extrema classes, one call per
  emitted pair, in the state that is already built. It does not use the generic
  dispatcher, and it needs neither a meshed shape nor a structure reused across
  calls.
- **Consequences:** on 40 programs sampled from the program pool, the full
  emitted set costs 38.5 ms at the median, 185 ms at p90, and 811 ms at the
  worst program, which is 0.13 % to 2.7 % of the 30-second child limit and about
  135 s of added CPU across 1,500 programs, spread over shards. `DS-ADR-15`'s
  bound does not move, because the work sits inside the child that already owns
  it. A residue distance row is measured, not derived, so `02c` copies it and
  the kernel name rather than recomputing the distance. A vertex or
  straight-edge distance is derived in `03b` and is not captured here. A call
  that returns no extremum means the two entities touch and is `0.0`; a call
  that does not complete is a `cadquery_exception` failure, never a sentinel or
  a guess.

## EX-26 — Point probes are captured for bindable states only

- **Status:** accepted (2026-11-27).
- **Context:**
  [`graph-content.md` §2.2](../../../requirements/graph-content.md#22-point-probes)
  says one or two probes per solid state, and `DS-REQ-10` scopes pair rows to
  the states the release implementation scope can bind. The two rules disagreed
  on probes: `02b` would have probed every state, while a task binds exactly one
  state in P0 and two in P1/P2 (`DS-REQ-08`), so a probe of an unbindable state
  is read by no task. `DS-REQ-10` keeps per-entity measurements, containment
  relations, and effect measurements total over every state because
  topology-change answers read them; a probe is none of those. It exists to
  carry the point literal and classifier for a membership answer about one bound
  state.
- **Decision:** `02b` samples point probes only for the solid states the
  implementation scope can bind: the final state in P0, the final state and the
  one named intermediate state in P1, both states of a declared pair in P2. A
  bindable state has at most two probe rows; an unbindable state has none.
- **Consequences:** the rule is one sentence — a row that only a bound state can
  read is emitted only for bindable states, and the rows a topology-change
  answer reads stay total. `02c` copies the probes it receives, so
  `point_probe`, `has_point_probe`, `probe_point`, and
  `distance_to_face_surface` rows follow the same scope, and the completeness
  report expects them per bindable state. Every bindable state still gets its
  Shape snapshot and entity table, so per-entity measurements are unaffected. A
  bindable state with no surviving probe supports no membership task and stays a
  capability deficit; an unbindable state with no probe is not a deficit. A
  scope change adds the newly bindable state's probes; `implementation_scope`
  already enters the graph identity, so no schema change is needed. The saving
  is small next to the pair rows, but it keeps the two state-scoped row families
  under one rule.

## EX-27 — The AST extraction result is one program row with a canonical JSON document

- **Status:** accepted (2026-11-27).
- **Context:** [`ast-schema.md`](ast-schema.md) declared eight AST tables and a
  recursive `AstExpression` nested struct. A Parquet schema is a tree, so a
  struct cannot contain itself: the declared expression tree has no finite
  physical form, and `DS-ADR-03` forbids the JSON-string escape that would
  otherwise resolve it. The eight-table layout also wrote the same expression
  tree on an operation and on its derived workplane and profile rows. No
  consumer queries AST fields across programs: `02b` and `02c` read the complete
  result for one program. The AST is a per-program document, not a many-row
  relational artifact.
- **Decision:** `ast_program.parquet` is the only AST table. It has one row per
  program: the identity, version, status, import alias, result-hash, and failure
  columns, plus `ast_json`, a column with the Parquet JSON logical annotation
  holding the canonical document. The document carries `operations`, `aliases`,
  `workplanes`, `profiles`, and `selectors`, with expression trees
  inline. `ast_schema_version` is `cadqa-ast-v2`. A rejection is a row with
  `ast_status = failure`, no `ast_json`, and the failure columns; the shared
  `FailureRecord` partition remains the reconciliation input. There is no
  `ast_failures` table and no AST child table.
- **Why this is an exception, not a rule:** `DS-ADR-03` prefers typed nested
  Parquet and limits JSON to payloads with no typed schema. The AST shape is
  ours to define, so this change does not generalise that rule. It is a named
  exception for this artifact, justified by three facts: the document is written
  once and read whole, the expression tree is not representable as a finite
  Parquet schema, and no pipeline stage queries AST fields across programs. Any
  other recursive or document-shaped artifact needs its own decision.
- **Consequences:** `ast_json` is canonical JSON with the encoding and ordering
  in [`ast-schema.md`](ast-schema.md); the column carries the Parquet JSON
  logical annotation. `ast_extraction_result_sha256` hashes the program envelope
  without the hash field plus the document, so `extractor_version` bumps with
  the hash-input change. `02b` and `02c` read `ast_program.parquet` and decode
  the document; the CAD graph remains typed Parquet. `EX-20` is superseded. The
  one document is the single physical copy of the AST result; the declared
  `AstWorkplane.args` and `AstProfile.dimensions` members stay in it rather than
  becoming separate tables. `MC-77` and `MC-79` close, and `import_alias` is the
  only import field, so `MC-78` closes.

## EX-28 — Construction sketches are operations, not CadQuery profiles

- **Status:** accepted (2026-11-28).
- **Context:** `02c` creates a `cadquery_profile` entity per AST profile record
  and requires its area measurement, while the graph contract says a
  construction CadQuery profile (`forConstruction`) is not a `cadquery_profile`
  entity and has no area row. The AST profile record carried no construction
  flag, so the two rules could not both hold. CadQuery implements
  `forConstruction` by keeping the drawn wire out of the CadQuery workplane's
  pending wire set.
- **Decision:** `02a` records no `AstProfile` member for a sketch call whose
  `forConstruction` argument is the literal `True`; the call stays an operation.
  `02b` measures a closed CadQuery profile from the sketch's pending wire set
  (`EX-33`), and treats a closed CadQuery profile whose wires do not form a face
  as `geometry_capture`. A point set (`pushPoints`) adds no wire and is not a
  CadQuery profile (`EX-33`).
- **Why:** The graph contract and the runtime contract agree without a new AST
  field or schema version: a construction sketch never reaches the CadQuery
  profile set, and a point set is not a CadQuery profile at all (`EX-33`). A
  non-literal `forConstruction` value stays a CadQuery profile, so `02b` rejects
  it visibly instead of dropping it silently.
- **Consequences:** `02a` CadQuery profile count can differ from its
  sketch-operation count, which is the rule, not a gap. `02c` requires an area
  row for every closed CadQuery profile; a point set has none because it is not
  a CadQuery profile. The kernel calls are recorded as the area evidence
  (`BRepGProp.SurfaceProperties`) and the region evidence
  (`runtime_region_measurement`).

## EX-29 — A region with no solid is a capture failure

- **Status:** superseded by `EX-31` (2026-11-28).
- **Context:** A region is the material one operation changes. The runtime
  schema requires a non-null volume, bounding box, and centroid, so an empty
  difference has no representable row. The step doc already made a failed
  boolean a `geometry_capture` failure.
- **Decision:** A region boolean difference that completes with no solid is the
  same `geometry_capture` failure as one that does not complete.
- **Why:** A zero-volume row with no bounding box would either lie or require a
  nullable region contract that no consumer asked for. Rejecting the program
  names the defect where it happens and leaves the failure ledger a complete
  account.
- **Consequences:** A program whose add or remove operation changes no material
  is rejected as a corpus defect. The region contract has no empty row.

## EX-30 — A forked child reports through a status document and the parent commits

- **Status:** accepted (2026-11-28).
- **Context:** The runtime contract requires one fresh child per program, a
  ready signal, a 30-second clock from that signal, a 2 GiB address-space budget
  above the preloaded baseline, and a parent that validates and commits the
  part. The child must not use stdout as a result channel, so a handled
  rejection and a crash need different reports.
- **Decision:** `02b` forks. The child raises `RLIMIT_AS` to its current address
  space plus the request's budget, writes one byte on a pipe as ready, executes,
  writes its tables to a temporary part, and writes a small JSON status document
  that names the temporary part or the failure. The parent enforces the
  10-second ready bound and the 30-second wall clock with `wait4`, records CPU
  and peak resident set from the child's usage, maps a memory signal to
  `memory`, validates the temporary part, and performs the rename and directory
  fsync. A timeout, a signal, or a status-less child becomes a tombstone written
  by the parent.
- **Why:** A status document separates a failed program from a failed process
  without parsing stderr. `wait4` returns the child's accounting in the same
  call that reaps it, so no `/proc` read races the reap.
- **Consequences:** A child never commits a part; a partially written temporary
  directory is never visible. The timing values are per program and are written
  to `timings.parquet`, not the runtime result.

## EX-31 — A volume-neutral operation has no region

- **Status:** accepted (2026-11-28). Supersedes `EX-29`.
- **Context:** `EX-29` rejected a program whose add or remove operation changed
  no material, because the region schema has no empty row. On the `P0-W3a`
  100-program slice, 24 of 99 programs (24%) were rejected for a volume-neutral
  operation: generated programs repeat cuts and unions whose tool misses the
  solid or lies inside it. The programs are valid CadQuery; the rejection was
  the contract's, not the corpus's.
- **Decision:** A volume-neutral operation writes no `runtime_regions` row and
  is volume-neutral for region purposes: it creates no region entity or
  material-change relation in `02c`, and keeps its AST feature classification.
  A boolean difference that is empty while the before and after volumes differ
  is still a `geometry_capture` failure. A region row is authoritative.
  **Amended by `EX-36` (2026-12-04):** the sign is the measured change's sign,
  and a change whose canonical volume rounds to zero is volume-neutral and has
  no row. The sliver exception is withdrawn; a non-zero change always has a
  region.
- **Why:** The graph describes the material an operation changes; zero material
  has no region to describe, and a zero-volume row would lie about a bounding
  box and a centroid. The operation stays in the graph as an operation and a
  feature, so the program's text is still represented.
- **Consequences:** `02c` uses the runtime region row to decide whether a region
  exists; a missing row is excused only by a zero volume change. A no-op
  operation is not a corpus defect.

## EX-32 — An invalid final solid is a corpus defect

- **Status:** accepted (owner, 2026-11-28).
- **Context:** `02b` records the kernel's `isValid()` result as `is_valid` and
  keeps an invalid state. The `P0-W3c` pool run measured 82 of 1,273 accepted
  graphs with an invalid final state; one of them has nondeterministic face
  splitting under a fresh execution of the same canonical text. An invalid
  solid cannot support an answer, so a graph built from it is not a valid input
  to the task layer.
- **Decision:** A program whose final solid state has `is_valid = false` is
  rejected at `02c` with reason `invalid_final_state` and disposition
  `corpus_defect`. `02b` still records the state with the flag it measured; the
  rejection is an accepted-graph boundary rule, not a capture failure. An
  invalid non-final state is not this reason: P0 binds the final state only
  (`DS-REQ-08`).
- **Why:** The program's own geometry is degenerate, so the rejection is a
  property of the corpus, not an extractor gap. Classifying it as a corpus
  defect keeps it out of the accepted-graph and residual pools while the
  absence ledger accounts for it, and it does not block the export the way an
  `extractor_gap` row does.
- **Consequences:** The accepted-graph set and the residual sample pool contain
  only final states with `is_valid = true`, so the differential does not need a
  validity comparison. The graph rule set moves to `cadqa-graph-rules-w9` and
  `graph_builder` to `6`, so the next `02c` pass rebuilds every graph. On the
  W3c pool this rejects 82 of 1,276 programs entering `02c` (6.4%), above the 5%
  failure budget; the owner waived that budget for this reason in the `P0-W3c`
  checkpoint because degenerate input is not a generator defect.

## EX-33 — A CadQuery profile is the sketch's pending wire set

- **Status:** accepted (owner, 2026-11-29).
- **Context:** `02a` emitted one CadQuery profile per sketch call, `02b`
  measured only the wires that call added, and `02c` created one entity per
  CadQuery profile. A sketch drawn by more than one call therefore had several
  CadQuery profiles and several areas. The accepted program
  `a = wp.circle(2); b = a.circle(1); result = b.extrude(1)` records 12.57 and
  3.14, while the kernel extrudes one ring of 9.42; `rect(5,5)` then a disjoint
  `circle(1)` records 25 and 3.14 against a 28.14 face; two overlapping `rect`
  calls record 25 and 25 against a 46 face. The per-call reading is not the
  sketch's area, and the CadQuery profile a reader sees is the wire set.
- **Decision:** A CadQuery profile is the pending wire set of one sketch run: a
  maximal sequence of calls that add wires to one CadQuery workplane context,
  closed by the solid operation that consumes the set or by the end of the
  program. Every run is one CadQuery profile, consumed or not, identified by its
  last call that adds a wire. `02b` measures the enclosed area of the whole set
  with the kernel's face construction, so an overlapping wire counts once and a
  contained wire is a hole; the area does not come from the extrude or cut that
  consumes it. A `forConstruction` call, a point set (`pushPoints`), and a
  reference-point call (`center`) add no wire and are not CadQuery profiles.
- **Why:** The graph identifies a CadQuery profile by the sketch operation that
  creates it, and the sketch is the wire set, not the calls that happen to build
  it. The kernel already classifies containment when it builds a face from all
  wires, so the measurement uses the same kernel call as before. Measuring from
  the wires also avoids the consumer: `extrude` of two overlapping rectangles
  adds 46, while `cutBlind` removes 50, so neither solid operation can supply
  the area.
- **Consequences:** `02a` emits one `AstProfile` per run, keyed by the
  closing call, with the run's shared CadQuery profile kind or `other`; `02b`
  measures the pending wire set instead of the call's `objects`; `02c` keeps one
  entity and one area row per CadQuery profile, so the graph ID derivation is
  unchanged. A single-call sketch keeps its answer (`circle(2)` is still
  12.57), and a CadQuery profile that no feature uses is still an entity.
  `runtime_profile_areas` keeps its key. The `02a` and `02b` extractor versions
  move, so an existing run recomputes both results.

## EX-34 — A degenerate final solid is a corpus defect

- **Status:** accepted (owner, 2026-11-29).
- **Context:** `02b` records a solid state's volume, bounding box, and kernel
  validity without judging whether the body has a three-dimensional interior.
  The `w5-plan-full-pool` release contained a program whose
  `revolve(360, [0,0,0], [0,0,2])` on the `XZ` CadQuery workplane spun the
  CadQuery profile in its own plane, producing a valid flat disc: volume `0.0`,
  bounding box `x ∈ [-100,100]`, `y ∈ [0,0]`, `z ∈ [-100,100]`,
  `is_solid = true`, `is_valid = true`. The release shipped a volume `0`, a
  region volume `0`, a bounding box `y ∈ [0,0]`, and a membership answer for a
  point `0.1 mm` off the disc, so four rows named a body that cannot support any
  of those measurements.
- **Decision:** A final solid state is degenerate when its volume is at or below
  `1e-9` cubic millimetres, or a bounding-box extent is at or below
  `1e-9` millimetres. `02c` rejects a program whose final state is degenerate
  with reason `degenerate_final_state` and disposition `corpus_defect`, after
  the `invalid_final_state` check and before the state-size bound. `02b` keeps
  recording the state faithfully, with `is_solid` still meaning "contains at
  least one solid". An intermediate degenerate state is not this reason because
  P0 binds the final state only (`DS-REQ-08`).
- **Why:** The program's own geometry is degenerate, so the rejection is a
  property of the corpus, not an extractor gap. Rejecting the program at the
  accepted-graph boundary removes every target derived from the body, including
  the zero-volume region, which a per-entity `is_solid` flag would leave
  bindable. The boundary is the same one `EX-32` chose for an invalid final
  solid, so the two geometry-quality rejections share one place and one failure
  kind.
- **Consequences:** The accepted-graph set and the residual sample pool contain
  only final states with a three-dimensional interior. The graph rule set moves
  to `cadqa-graph-rules-w10` and `graph_builder` to `7`, so the next `02c` pass
  rebuilds every graph. The runtime extractor moves to `7` because the CadQuery
  profile validity gate changes which programs succeed at `02b`; the checked-in
  invalidation rule recomputes an existing run's `02b` units. The observed
  release loses two programs: `cadqaprog:25e24caf…` at the CadQuery profile gate
  and `cadqaprog:b1fe9cc7…` at the final-state gate.

## EX-35 — P1 emits CadQuery selector result entities from the runtime selector table

- **Status:** accepted (2026-12-02).
- **Context:** `DS-REQ-40` keeps the CadQuery selector result and its
  `selected_count` measurement out of a P0 graph, and `02c` read
  `runtime_selectors.parquet` not at all, so no P1 graph could carry a CadQuery
  selector result even though `02b` already wrote the selected membership.
- **Decision:** At `implementation_scope` P1 or later, `02c` emits one
  `cadquery_selector_result` CAD graph entity per runtime CadQuery selector row,
  copies the AST CadQuery selector expression, CadQuery selector kind, and
  program line when the CadQuery selector ID matches, links `selected_from` to
  the receiver solid state and `selected_by` from each selected entity, and
  writes `selected_count`. A P0 graph still emits none, and the completeness
  expectation is derived from the same scope.
- **Consequences:** `GraphRuleSetVersion` moves to `cadqa-graph-rules-w11` and
  `graph_builder` to `8`, so the next `02c` pass rebuilds every graph.
  `selected_by` becomes a relation clue constructor, and the P1
  `cadquery-selector-result-chained-count` record is a constructor oracle.

## EX-36 — A region sign is the measured change, not the AST feature kind

- **Status:** accepted (owner, 2026-12-04).
- **Context:** The 2026-12-04 canary task `13366dc7` asked for the volume of a
  `cutBlind` region (`8,736`). The same program also has a final `fillet(1)`
  whose removal is `127.948417` cubic millimetres. `02a` classifies the fillet
  as `feature_kind = modify`; `02b::region_sign` returned no sign for `modify`,
  so `02b` measured the fillet's `volume_change` in `runtime_effects` but wrote
  no `runtime_regions` row. The prompt defines removed material as the state
  difference for **a CadQuery operation**, so the fillet removal is removed
  material by the rendered text, and its volume and centroid satisfy the
  rendered clue chain alongside the gold. The constructor enumerates only
  region entities, so its `answer_equivalence` check could not see the second
  candidate; the task is non-unique. The same hole exists on the added side for
  a fillet on a concave edge, and for `shell`, `split`, and `intersect`, which
  are also `modify` operations that can change material.
- **Decision:** A region is the material one solid state producing operation
  changes. Its sign is the direction of the material difference; the measured
  change chooses the preferred direction:
  - a first state with no before state is `added` and its region is the after
    state;
  - a positive measured change is `added` and its region is the after state
    minus the before state;
  - a negative measured change is `removed` and its region is the before state
    minus the after state;
  - a change whose magnitude is below `1e-9` cubic millimetres is kernel
    noise and is zero, and has no region.
  `02b` applies this rule to every solid state producing operation, including a
  `modify` such as `fillet`, `chamfer`, `shell`, `split`, or `intersect`.
  The AST feature kind stays on the feature entity; it does not decide whether
  a region exists and does not choose the sign. The measured change picks the
  preferred direction; when that direction has no solid and the opposite does,
  the opposite is the
  region, because a compound receiver can be invalid and its volume change is
  not a reliable direction. `02c` reads the runtime region row; the effect's
  `volume_change` decides only whether a region is expected, and the row's sign
  is authoritative. `02c` creates the region entity and the `adds_material` or
  `removes_material` relation from that sign. A non-zero change without a row,
  and a zero change with a row, reject the graph. `EX-31` continues to hold: a
  volume-neutral operation has no region.
- **Why:** The prompt's material words are a state difference over any CadQuery
  operation, so the graph must expose every material-changing operation as a
  region or the constructor's uniqueness check is blind to material the prompt
  admits. The measured `volume_change` already exists on every effect; the graph
  had the number but no entity. Deriving the sign from the measured change is
  also the only rule that covers both directions of a concave or convex fillet
  or chamfer without adding a feature kind per method.
- **Consequences:** `runtime_schema_version` moves to `cadqa-runtime-v4`, the
  runtime extractor to `8`, `GraphSchemaVersion` to `cadqa-graph-v5`,
  `GraphRuleSetVersion` to `cadqa-graph-rules-w12`, and the graph builder to
  `9`, so an existing run recomputes `02b` and `02c`. `02b` drops
  `REGION_SIGN_BY_FEATURE_KIND` and `region_sign(feature_kind)`; `02c` drops
  `regionSign(featureKind)` and the `volumeNeutralOperations` fallback. Region
  candidate and reference sets grow by every material-changing `modify` on the
  final chain. A task whose clue chain admits such a region now fails
  `answer_equivalence` or needs a clue that excludes it; `13366dc7` is expected
  to fail construction rather than ship non-unique. The `02b` test
  `test_02b_modify_region_signs`, the `02c` tests
  `TestModifyOperationRegions` and `TestMaterialRegionCompleteness`, and the
  `03b` region tests carry the rule.

## Superseded decisions

- `EX-29` — A region with no solid is a capture failure. Superseded by `EX-31`
  (2026-11-28): an empty difference over two states of equal volume is a
  volume-neutral operation with no region, not a corpus defect.
- `EX-20` — AST extraction artifacts are typed. Superseded by `EX-27`
  (2026-11-27): the AST extraction result is one program row with a canonical
  JSON document; its child tables are gone.
