# CAD-QA dataset

**Status:** re-specified from first principles, 2026-10-21. The previous
dataset documentation is archived under
`docs/_archive/dataset-pre-rebuild-2026-10-21/` and is not a specification.

This directory defines what the CAD-QA dataset is for, what a user gets from
training and evaluating on it, and the concepts needed to describe a task. The
product requirements and consumer contract are in `requirements/`. The
implementation docs, including the generation pipeline, are in
`implementation/`.

## Why the product comes first

The previous dataset grew from a mixture of good ideas, inherited names, and
implementation-first decisions. The result was hard to explain to a user and
hard to check against its own claims. This rewrite starts with the user outcome:
what the dataset must let an LLM do, what a reviewer must be able to check, and
what the dataset must contain. The implementation is chosen after that.

The order is (`DS-REQ-01`):

1. Define what the user gets and what the dataset must contain.
2. Agree on the words used to describe it.
3. Write the technical specification.
4. Build the smallest complete sample.
5. Produce the first dataset release.

Steps 1 and 2 are in `requirements/`. Step 3 starts in
`implementation/pipeline/`.

## Documents

### Requirements

The ownership contract inside `requirements/` — which document owns which fact
and how the three content layers project onto each other — is
[`requirements/README.md`](requirements/README.md).

| Document | What it defines |
|---|---|
| [`requirements/PRD.md`](requirements/PRD.md) | What the user gets, what the dataset must contain, quality promises, size, splits, deliverables, and priorities. |
| [`requirements/task-structure.md`](requirements/task-structure.md) | The dimensions of a task, P0/P1/P2 implementation order for generation inputs, coverage and balance at every task reasoning step count, clue types, clue reduction forms, answer meanings, task reasoning step count rules, and uniqueness rules. |
| [`requirements/prompt-content.md`](requirements/prompt-content.md) | What the dataset prompt contains: program text, question, task clues, and choices. The harness adds the system prompt, answer instruction, and submission format. |
| [`requirements/shortcut-resistance.md`](requirements/shortcut-resistance.md) | The P1 R-5 construction gate: the answer dependency chain, verdicts, threshold, cost, and what the check does not prove. |
| [`requirements/views/clue-list.md`](requirements/views/clue-list.md) | Derived view: every string a task clue can show the LLM model, and what each one removes. |
| [`requirements/views/reference-forms.md`](requirements/views/reference-forms.md) | Derived view: every thing a prompt can mention, the phrases that name it, and the case that has no phrase yet. |
| [`requirements/views/prompt-examples.md`](requirements/views/prompt-examples.md) | Derived view: eight complete prompts as `04` renders them, for reading the text end to end. |
| [`requirements/views/capability-coverage.md`](requirements/views/capability-coverage.md) | Derived view: what each P0 capability can be asked about, and which capabilities no task reads yet. |
| [`requirements/views/p0-task-vocabulary.md`](requirements/views/p0-task-vocabulary.md) | Derived view: every P0 value of the five task dimensions and the P0 task vocabulary evidence for each. |
| [`requirements/views/p1-task-vocabulary.md`](requirements/views/p1-task-vocabulary.md) | Derived view: every P1 value of the five task dimensions, its gold task or recorded gap, and the P1 step-count and graph-input evidence. |
| [`requirements/views/shortcut-resistance.md`](requirements/views/shortcut-resistance.md) | Derived view: worked examples of the shortcut-resistance verdicts. |
| [`requirements/graph-content.md`](requirements/graph-content.md) | The graph elements the tasks rely on: graph entities, relations, measurements, states, CAD graph evidence, and P0/P1/P2 implementation order. |
| [`requirements/terminology.md`](requirements/terminology.md) | Proposed terms, replacements for old terms, and naming decisions that still need owner approval. |
| [`requirements/release-dataset-contract.md`](requirements/release-dataset-contract.md) | Consumer contract: release artifacts, row counts, release table columns, and why one table is enough. |

### Implementation

Implementation docs state how the generator satisfies the requirements. They are
not product requirements.

| Document | What it defines |
|---|---|
| [`implementation/README.md`](implementation/README.md) | Scope of implementation docs and where to start. |
| [`implementation/artifacts.md`](implementation/artifacts.md) | Who writes and reads each dataset artifact, and how artifacts are versioned. |
| [`implementation/planning-math.md`](implementation/planning-math.md) | Priority, coverage, balance, split, and release-cap math. |
| [`implementation/task-step-support.md`](implementation/task-step-support.md) | The derived task reasoning step support table used to check coverage, not a generator input or a release file. |
| [`implementation/prompt-templates.md`](implementation/prompt-templates.md) | The `prompts.yaml` artifact and its template schema. |
| [`implementation/python-and-golang.md`](implementation/python-and-golang.md) | The Python and Go language boundary for the dataset generator. |
| [`implementation/file-trees.md`](implementation/file-trees.md) | Where the replacement generator's code, tests, fixtures, and config live. |
| [`implementation/stacks.md`](implementation/stacks.md) | The declared Python and Go stacks: toolchains and libraries. |
| [`implementation/open-questions.md`](implementation/open-questions.md) | Centralized inventory of unresolved questions across pipeline docs. |
| [`implementation/missing-contracts.md`](implementation/missing-contracts.md) | Ephemeral audit backlog of absent contracts by owning doc. |

#### Pipeline

| Document | What it defines |
|---|---|
| [`implementation/pipeline/00-end-to-end.md`](implementation/pipeline/00-end-to-end.md) | Why the dataset pipeline exists, pipeline stage order, and data flow. |
| [`implementation/pipeline/io-contracts.md`](implementation/pipeline/io-contracts.md) | Authoritative typed I/O between pipeline stages. |
| [`implementation/pipeline/01-external-dataset-etl.md`](implementation/pipeline/01-external-dataset-etl.md) | CADEvolve Parquet cache → normalized programs and manifest. |
| [`implementation/pipeline/02-execute-cadquery-and-build-graph.md`](implementation/pipeline/02-execute-cadquery-and-build-graph.md) | AST extraction and CadQuery execution → CAD graph. |
| [`implementation/pipeline/03-task-generation.md`](implementation/pipeline/03-task-generation.md) | Task quota planning, task definitions, deficit resolution, step counts, identity, and gold answers. |
| [`implementation/pipeline/04-render-prompt-and-choices.md`](implementation/pipeline/04-render-prompt-and-choices.md) | Prompt rendering and multiple-choice choices. |
| [`implementation/pipeline/05-validate-and-export-release.md`](implementation/pipeline/05-validate-and-export-release.md) | Validation, coverage and balance checks, export, manifest, and dataset card. |

### Decisions

Decisions live at the narrowest scope that owns them.

| Document | What it defines |
|---|---|
| [`requirements/decisions.md`](requirements/decisions.md) | Requirements-level decisions (`DS-REQ-*`): what the dataset and its task unit are. |
| [`implementation/decisions.md`](implementation/decisions.md) | Implementation decisions that span pipeline stages (`DS-ADR-*`): language, storage, the run model. |
| [`implementation/pipeline/`](implementation/pipeline/00-end-to-end.md) | Step-local decisions in each step doc's `## Local decisions`, and module decisions in a module's `decisions.md`. |

## Relation to the project PRD

[`../PRD.md`](../PRD.md) remains the authority for the research questions,
hypotheses, and evaluation goals. This dataset PRD is subordinate to it: it
defines the dataset those goals need, and it does not change the goals.

## Archived material

The archive is history, not current requirements. It contains the old dataset
documentation, the old answer notes, the old decisions, and the old issue
register. Details that still change a requirement are carried into the new PRD;
everything else stays archived.
