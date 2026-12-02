# CAD-QA dataset terminology

**Status:** approved 2026-10-22. Extraction terms are mirrored in
`docs/glossary.md`.

**Scope:** a **domain term** may appear in the PRD. An **internal term**
describes how the generator computes coverage or balance and must not appear in
the PRD. If a product document needs an internal concept, use the domain term or
describe the user-visible outcome.

## 1. Core terms

| Term | Scope | Meaning |
|---|---|---|
| **Task** | Domain | One dataset instance: a CadQuery program, a task target, a set of task clues, and one answer. Use "dataset task" when it could be confused with an internal task. |
| **Task definition** | Internal | The persisted, answer-bearing construction record for one task: target binding, ordered task clues, task answer step, answer, validity record, and identity. It is not prompt text. |
| **Question** | Domain | The interrogative sentence in the prompt. It is not the whole task. |
| **Clue type** | Domain | The category of condition a task clue states: property, relation, comparison, aggregation, or provenance. A multi-step reference is a P1 task with one target and named reference sets, not a clue type. |
| **Clue reduction form** | Domain | How a task clue's reference set is reduced from the entities of the graph: `filtered`, `selected_in_earlier_clue`, `named_reference_set`, `aggregated`, or `cross_state`. A task clue with no reference has none. |
| **Answer meaning** | Domain | What the answer is about, independent of how it is returned: identity, volume, area, length, distance, angle, count, rank, membership, position, extent, CadQuery workplane state, material change, topology change, or validity. |
| **CADEvolve program family** | Domain | A stable program family used as the split unit: a CADEvolve generator family or a CADEvolve-predicted ABC/ShapeNet mesh family. P and C versions of one family share a family ID. |
| **Task reasoning step support table** | Domain | The derived table that records which dimension values can occur at each task reasoning step count, and why an unsupported value cannot occur there. `03a` writes it as a run artifact; `05` checks the release against it. |
| **Task reasoning step count coverage** | Internal | Every value supported at a task reasoning step count appears at that count. |
| **Conditional release share** | Internal | A value's share among the values supported at a task reasoning step count, used as the comparison base for task reasoning step count balance. |
| **Task reasoning step count balance** | Internal | For clue type, clue reduction form (P1), answer meaning, and answer format, a supported value's share at a task reasoning step count is between half and twice its conditional release share. |
| **Task target** | Domain | The entity or value the task asks about. |
| **Task target category** | Domain | The category of the task target. It is a coverage dimension, not a percentage-balance dimension at each task reasoning step count. |
| **Task clue** | Domain | One numbered list item in the prompt that states a condition the answer must satisfy. |
| **Task clue step** | Domain | The hidden graph operation that applies one task clue and reduces the set of possible answers. |
| **Reference condition step** | Domain | The hidden operation that establishes one condition a task clue's reference states. An inline reference states one; a named reference set's declaration condition and each of its set clues are one each; a reference to an earlier clue's set states none. |
| **Task answer step** | Domain | The hidden operation that produces the answer once the task target is identified. |
| **Task reasoning step** | Domain | A task clue step, a reference condition step, or a task answer step. |
| **Task reasoning step count** | Domain | The number of task reasoning steps a task requires. |
| **Task solution sequence** | Domain | The ordered task clue steps, reference condition steps, and task answer step that solve the task. |
| **Clue reduction form profile** | Internal | The ordered clue type and clue reduction form of every clue in one task. `In code:` `clue_reduction_form_profile`. |
| **Answer format** | Domain | The form of the answer: multiple choice, number, integer, yes or no, 3D coordinate, bounding box, or structured object. |
| **Multiple-choice choices** | Domain | The short list of options shown for a multiple-choice answer. |
| **Answer instruction** | Harness | The instruction a harness adds to state the answer format and submission syntax. It is not dataset content. |
| **Program text** | Domain | The CadQuery program shown in the prompt. |
| **Prompt** | Domain | The dataset user message for one task: program text, question, task clues, and optional choices. A harness adds its own system prompt, answer instruction, and submission tool. |
| **Gold answer** | Domain | The correct answer for one task. It is kept out of the prompt. |
| **Answer data** | Domain | The answer columns in the release dataset: gold answer, scoring fields, and answer evidence. |
| **CAD graph** | Domain | The typed graph of CAD graph entities, CAD graph relations, and CAD graph measurements for one CadQuery program and the shape it builds. |
| **CAD graph element** | Internal | One CAD graph entity, CAD graph relation, or CAD graph measurement. |
| **CAD graph entity** | Internal | One entity in the CAD graph, such as a face, edge, operation, or region. |
| **CAD graph relation** | Domain | A named link between two CAD graph entities. |
| **CAD graph measurement** | Domain | A numeric or geometric value about a CAD graph entity or a pair of CAD graph entities. |
| **Derived predicate** | Internal | A graph predicate evaluated from stored primitives at read time by an exact, versioned rule, instead of being persisted as a measurement row. The P0 angle forms are derived predicates; the graph stores their primitives. `Distinct from:` a derived measurement, which is computed once at graph build time and stored. |
| **Reference class** | Internal | The set of graph entities one clue reference names directly: all faces of one face surface kind, all faces lying in one bounding-box extreme plane, or all faces one operation created. It is derived from the face attributes, not chosen, and a clue reads it existentially. |
| **Pair emission rule** | Internal | A sparse pair kind is emitted for every true pair. A dense pair kind is emitted for every member of a reference class with at most `max_anchor_class_size` members, times the candidate endpoints of the declared endpoint entity kind. A class is emitted whole or not at all. |
| **Emitted pairs** | Internal | The pairs one solid state emits under the pair emission rule: every true pair for a sparse kind, and each in-bound reference class times the candidate endpoints of the declared endpoint entity kind for a dense kind. |
| **Endpoint entity kind** | Internal | The entity kind a relation or measurement declares at one of its endpoints. It is a per-relation declaration, not the global entity category. |
| **CAD graph evidence** | Internal | The record of how a CAD graph element (CAD graph relation or CAD graph measurement) was obtained: measured by running CadQuery, or derived by an exact rule, with the rule and references. |
| **Answer evidence** | Domain | The record of how a task's gold answer was obtained: the referenced CAD graph evidence and the rule that produces the answer. |
| **Answer-equivalent set** | Internal | The entities still possible after the last task clue step, which must all produce the same answer. `In code:` `answer_equivalent_set`. |
| **Same answer** | Internal | The comparison used for answer uniqueness: canonical equality at the answer's stated precision. `In code:` `same_answer`. |
| **Answer uniqueness** | Internal | Every entity in the answer-equivalent set produces the same answer. |
| **Entity uniqueness** | Internal | The answer-equivalent set holds exactly one entity. |
| **Validity record** | Internal | The check results that establish a task definition's uniqueness, target binding, clue narrowing, and geometry requirement. It is not answer evidence. |
| **Program capability census** | Internal | The per-program summary of available target categories, clue constructors, clue reduction forms, measurements, answer meanings, and maximum task reasoning step count. It is a by-product of graph construction. |
| **Supply-driven construction** | Internal | Building tasks from whatever facts one graph happens to expose. Superseded as the default by demand-led construction (`TG-20`); the fact vocabulary is still enumerated from the graph. |
| **Demand-led construction** | Internal | Specifying a task cell first and scheduling it against the measured capability profile. This is the normal path (`TG-20`); the older name was demand-driven construction. |
| **Forced task** | Internal | A task produced by an exploration request above a program's measured maximum task reasoning step count, flagged for review. An ordinary demand-led request is not forced (`TG-20`). |
| **Failure tombstone** | Internal | A recorded failed program or operation, with the error and cache key, used for debugging and cache hits. It is not a graph entity and never supports an answer. |
| **Failure record** | Internal | One row per distinct rejection of a program or task, with its pipeline stage, subject, reason, disposition, and occurrence count. `05` merges the per-pipeline-stage partitions into `failures.parquet`. `In code:` `FailureRecord`. |
| **CadQuery program AST extraction result** | Internal | The result of extracting a CadQuery program without running it: operations, aliases, CadQuery workplanes, CadQuery profiles, CadQuery paths, CadQuery selectors, and their relationships in the CadQuery program. |
| **CadQuery program runtime extraction result** | Internal | The result of executing a CadQuery program and extracting Shape snapshots, CAD feature solid state effect deltas, CadQuery selector results, and evidence. |
| **solid state producing operation** | Internal | A CadQuery program operation that can produce a solid state. |
| **CAD feature solid state effect delta** | Domain | The measured before/after volume, bounding box, and topology change caused by a CAD feature. Distinct from the Measurement scope `feature_application_effect`. |
| **CadQuery selector result** | Internal | The CAD topology entities selected by one CadQuery selector, with the CadQuery selector and the solid state it ran on. |
| **CadQuery accessor** | Internal | A CadQuery call that reads or converts existing values without creating geometry. |
| **CAD topology entity** | Domain | A face, edge, or vertex of a solid state. |
| **CAD topology entity ID** | Internal | The stable identity of a CAD topology entity within one solid state; `In code:` `entity_id`. |
| **AST rejection** | Internal | A rejected `02a` extract CadQuery AST CadQuery program with no CadQuery program AST extraction result, distinct from a `02b` execute CadQuery failure tombstone. |
| **Solid state** | Domain | The shape before or after an operation, or the final shape. |
| **Solid state scope** | Internal | Which solid state a task refers to. `In code:` `state_scope`; P0 tasks use the final solid state. |
| **Point probe** | Internal | A point near a solid state, classified as inside or outside where the shape is available. It supplies the point for a membership answer. |
| **`is_inside`** | Internal | The predicate that answers a membership question for a point literal and a solid state. It returns inside or outside; boundary points are excluded by tolerance. |
| **Warmup subset** | Domain | The labeled set of 1-step tasks inside the dataset. It is useful for training, not a separate dataset. |
| **Curriculum** | Domain | The order in which tasks are presented, from lower to higher task reasoning step counts. |
| **Dataset release** | Domain | An immutable, validated, versioned set of tasks and correct answers. |
| **Release dataset** | Domain | The one release table for one implementation scope, with prompt and answer columns. Use it when distinguishing the release from external datasets and LLM reasoning-output datasets. |
| **Implementation priority** | Domain | P0/P1/P2 order for requirements and generation inputs. It is not a task property and never appears as a row label. |
| **Quota** | Internal | An allowed or required count at a stated scope. |
| **Task quota** | Internal | A quota counted in tasks. |
| **Task reasoning step quota** | Internal | The task quota for one task reasoning step count. |
| **Clue quota** | Internal | A quota counted in task clue occurrences. |
| **Quota dimension** | Internal | One independent way tasks are counted for coverage and balance: task target category, clue type, clue reduction form, answer meaning, or answer format. |
| **Quota target** | Internal | A count target for one quota dimension value at one task reasoning step count: minimum, target count, and maximum. It is not a task. |
| **Task quota plan** | Internal | The plan for task quotas, family assignment, split assignment, and construction attempt budgets for one dataset release. |
| **Target ledger** | Internal | The live record of accepted, rejected, and remaining counts per `(split, task reasoning step count, quota dimension, value)`, with the deficit class, allocation detail, and controller decision. A deficit is `target - accepted`. It replaces the **Deficit ledger** (`TG-22`). |
| **Deficit ledger** | Internal | Retired 2026-11-30. The **Target ledger** replaces it (`TG-22`). |
| **Family task capacity** | Internal | The estimated maximum number of tasks a CADEvolve program family can supply. |
| **Split task target** | Internal | The planned number of tasks for one split. |
| **Construction attempt budget** | Internal | The number of task-definition construction attempts allocated to a quota target before accepted tasks are counted. |
| **Probe success rate** | Internal | The share of bounded-probe construction attempts that produced accepted task definitions. |

### Internal and domain pairs

| Internal term | Domain term |
|---|---|
| Task reasoning step count coverage | Coverage at every task reasoning step count |
| Task reasoning step count balance | Balance at every task reasoning step count |

`Conditional release share` is a calculation detail for the technical
specification and has no domain equivalent.

## 2. How terms compose

Terms are built from words the reader already knows. A term should be
understandable from its parts, not from a definition that introduces a new
magic word.

| Composed term | Parts | Meaning |
|---|---|---|
| Task target | task + target | The target of a task. |
| Task target category | task target + category | The category of the task target. |
| Task clue | task + clue | A clue in a task prompt. |
| Task clue step | task + clue + step | The hidden step that applies one task clue. |
| Reference condition step | reference condition + step | The hidden step that establishes one condition a task clue's reference states. |
| Task answer step | task + answer + step | The hidden step that produces the task answer. |
| Task reasoning step | task + reasoning + step | A task clue step, a reference condition step, or a task answer step. |
| Task solution sequence | task + solution + sequence | The ordered task clue steps, reference condition steps, and task answer step that solve the task. |
| Task reasoning step count | task reasoning + step count | The number of task reasoning steps a task requires. |
| Clue type | clue + `type` | The category of condition a task clue states. |
| Answer meaning | answer + meaning | What the answer is about. |
| Answer format | answer + format | The form of the answer. |
| Answer instruction | answer + instruction | The harness-owned instruction that states the answer format; not dataset content. |
| Solid state | solid + state | The shape before or after an operation, or the final shape. |
| CAD graph | CAD + graph | The graph of CAD entities, relations, and measurements for a CadQuery program and its shape. |
| Warmup subset | warmup + subset | A labeled subset of easier tasks. |
| Dataset release | dataset + release | An immutable, validated dataset. |

Terms that were replaced because they were not composed from the domain:

| Avoided term | Why | Composed term |
|---|---|---|
| computation step | "computation" could mean anything in software. | task answer step |
| solution path | "path" is already a CAD concept. | task solution sequence |
| answer shape | "shape" is a CAD concept. | answer format |
| disambiguator | only means something after a definition. | task clue |
| narrowing step | "narrowing" is a metaphor. | task clue step |

## 3. Replacements

| Old term | New term |
|---|---|
| `source` | CadQuery program |
| `execution record` | CadQuery program runtime extraction result |
| `CadQuery program operation trace` | CadQuery program runtime extraction result |
| `operation trace` | CadQuery program runtime extraction result |
| `execution result` | CadQuery program runtime extraction result |
| `static CadQuery model` | CadQuery program AST extraction result |
| `static model` | CadQuery program AST extraction result |
| `static schema` | AST extraction schema |
| `static rejection` | AST rejection |
| `static failure` | AST rejection |
| `state-producing operation` | solid state producing operation |
| `operation effect` | CAD feature solid state effect delta |
| `CAD feature effect delta` | CAD feature solid state effect delta |
| `entity fingerprint` | CAD topology entity ID |
| `CAD ontology graph` | CAD graph |
| `CAD ontology node` | CAD graph entity |
| `ontology graph` | CAD graph |
| `ontology node` | CAD graph entity |
| `CAD graph edge` | CAD graph relation |
| `graph node` | CAD graph entity |
| `graph edge` | CAD graph relation |
| `node` | CAD graph entity |
| `clause` | task clue |
| `candidate trace` | task solution sequence |
| `question` (the whole instance) | task |
| `question family` | removed; use clue type and answer meaning |
| `target` | task target |
| `clue` | task clue |
| `hop count` | task reasoning step count |
| `dataset row` | task, or dataset entry |
| `candidate` | multiple-choice choice, or possible answer (hidden) |
| `release` | dataset release |
| `quarantine` | non-release-ready |
| `selector` | CadQuery selector |
| `workplane` | CadQuery workplane |
| `profile` | CadQuery profile |
| `stage` | pipeline stage, or training stage |
| `gate` | quality requirement |
| `tracked` | recorded or documented |

## 4. Naming decisions

- **CadQuery program AST extraction result** is the `02a` extract CadQuery AST
  output; **CadQuery program runtime extraction result** is the `02b` execute
  CadQuery success output.
- A pipeline stage is named by number and title, for example `02c` build CAD
  graph, never by the bare number. Use the document heading as the title.
- A code label spells out the whole term and never drops a word. The clue
  reduction form profile is `clue_reduction_form_profile`, not
  `clue_form_profile`.
- Use **field** or **column** for typed data. **Payload** is reserved for an
  opaque blob, such as a vendor response or a control document that cannot be
  typed. Typed rows have fields, not payloads.
- A **Shape snapshot** is the runtime capture; a **solid state** is the CAD
  graph entity. Do not write bare `state`.
- Use **CAD graph entity** in prose; `node_id` and `nodes.parquet` are code and
  schema names.
- **CAD feature solid state effect delta** is the delta record;
  `feature_application_effect` is a Measurement scope.
- The prompt condition is a **task clue**.
- Task text and choice descriptions use geometry or construction role, never
  variable names. The program text is the only place variable names appear.
- The step that applies a task clue is a **task clue step**.
- The step that establishes one condition a task clue's reference states is a
  **reference condition step**.
- The step that produces the answer is a **task answer step**.
- The ordered steps that solve the task are the **task solution sequence**.
- The form of the answer is the **answer format**.
- Target category and clue reduction form are **coverage** dimensions in P0;
  clue reduction form gains a balance target in P1. Clue type, answer meaning,
  and answer format are **coverage and balance** dimensions. Task reasoning step
  count uses the target mix.

There are no task types, task families, or task patterns. The old generator used
hard-coded task families; the replacement chooses a task target and a task
solution sequence from the CAD graph.

Coverage and balance are checked at each task reasoning step count. Target
category has coverage at each task reasoning step count and a release-level cap.
Clue type, answer meaning, and answer format are balanced at each task reasoning
step count and over the release, using the conditional release share. A value
may not be concentrated at one task reasoning step count.

### TERM-1 — Domain terms may appear in the PRD; internal terms may not

- **Status:** accepted (2026-10-21).
- **Context:** The PRD must be product-facing, but coverage and balance logic
  needs internal vocabulary. Mixing the two leaks generator mechanics into the
  product contract.
- **Decision:** The terminology document marks each term as **domain** or
  **internal**. Domain terms may appear in the PRD. Internal terms must not;
  product text uses the domain term or describes the user-visible outcome.
  `task reasoning step`, `task reasoning step count`, `task clue step`, and
  `task answer step` are domain terms. `task reasoning step count coverage`,
  `task reasoning step count balance`, and `conditional release share` are
  internal terms.
- **Consequences:** The PRD uses task reasoning step count. Technical documents
  may use the internal terms. The terminology is still a proposal; it has not
  been merged into `docs/glossary.md`.

### TERM-2 — Code and schema names mirror approved terms

- **Status:** accepted (2026-10-22).
- **Context:** The dataset generator is greenfield and docs-only. An
  implementation that invents a synonym for a glossary term creates a second
  vocabulary, and persisted names are expensive to change later. Extraction had
  inherited `Static*` and `Execution*` names from an earlier implementation
  choice.
- **Decision:** Every pipeline stage uses the approved glossary term, or its
  documented `In code:` identifier, for class, function, artifact, table, field,
  and hash names. Do not retain a synonym from an earlier implementation.
  Preserve the term's qualifiers and do not introduce a new short form. If an
  approved term changes, rename the affected names in the same change and bump
  the affected schema version when the artifact schema changes.
- **Consequences:** Extraction is the first application: `Static*`, `static_*`,
  and `Execution*` are retired, and extraction uses
  `CadQueryAstExtractionResult`, `Ast*`, `CadQueryRuntimeExtractionResult`,
  `CadQueryRuntimeExtractionSuccess`, `FailureTombstone`,
  `CadFeatureSolidStateEffectDelta`, `CadQuerySelectorResult`, the `ast_program`
  table and its `ast_json` document, the `runtime_*` tables, and the matching
  hash fields. Every later pipeline stage follows the same rule.

## 5. Terms to avoid

These words caused ambiguity in the previous documentation:

- **`source`** for a CadQuery program;
- **`trace`** for anything other than a program execution record;
- **`node`** for a graph entity;
- **`clause`** for a task clue or a task clue step;
- **`candidate`** for both a hidden possible answer and a multiple-choice
  choice;
- **`hop`** for a task reasoning step;
- **`family`** for a group of tasks; use clue type and answer meaning;
- **`release`** without saying dataset release;
- **`stage`** without saying pipeline stage or training stage;
- **`gate`** without naming the requirement;
- **`question`** for the whole task rather than the interrogative sentence;
- **`type`** or **`pattern`** as a way to group tasks; use clue type and answer
  meaning;
- **`reasoning depth`** for task reasoning step count; **depth** is also a CAD
  measurement;
- **`evidence`** without a qualifier; use **CAD graph evidence** for a graph
  element and **answer evidence** for a task answer.

In product text, do not use internal terms:

- **`task reasoning step count coverage`** or **`task reasoning step count
  balance`**; say coverage or balance at every task reasoning step count;
- **`reasoning depth`**; say task reasoning step count;
- **`answer key`** for the correct answers; the dataset has tasks and their
  correct answers, with no separate answer-key object;
- **`variable name`** in task text or choices; describe the entity by its
  geometry or construction role.
- **`conditional release share`**; it is a technical calculation detail;
- **`CAD graph element`** or **`graph entity`**; say CAD graph when the product
  needs the concept.

## 6. 3D model terms and software terms

A 3D model term and a software or code term are different terms even when they
share a word. Qualify the term with its domain; do not use a 3D word as a
metaphor for a software concept.

| Shared word | 3D model term | Software, code, or reasoning term |
|---|---|---|
| `depth` | cut depth, hole depth | task reasoning step count |
| `edge` | CAD edge | CAD graph relation |
| `feature` | CAD feature | software feature |
| `path` | CadQuery path | file path |
| `profile` | CadQuery profile | performance profile |
| `vertex` | CAD vertex | graph vertex |

The reasoning measure is **task reasoning step count**, never "reasoning depth,"
because **depth** is already a CAD measurement.
