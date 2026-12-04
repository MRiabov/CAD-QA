# Evaluation material and grader

**Status:** `exists` — the prompt-only view and the grader are implemented in
`generator/internal/evaluation/` and exposed as `generator eval`;
`grade_test.go` scores a gold answer and a near miss, and `prompt_only_test.go`
checks that the view omits every answer column. The LLM model-invocation runner
and evaluation prompts are a separate consumer tool
([`eval/runner.md`](../../eval/implementation/runner.md)), not part of the
dataset pipeline
([`DS-ADR-20`](decisions.md#ds-adr-20--the-repository-ships-the-prompt-only-view-and-the-grader-not-the-llm-model-invocation-harness)).
2026-11-27.

**Parent:** the release columns are owned by
[`../requirements/release-dataset-contract.md`](../requirements/release-dataset-contract.md).
The answer-equality relation is `same_answer` (`DS-REQ-15`); the prompt is the
user message and a harness owns the system prompt, answer instruction, and
submission tool (`DS-REQ-24`).

## 1. What the repository ships

The P0 deliverable is the evaluation material:

- the **prompt-only view**, a typed projection of `release.parquet` that omits
  every answer column;
- the **grader**, one deterministic program that parses a submitted answer and
  compares it with the gold answer using `same_answer`;
- the **submission contract**, the envelope and per-format parse rules a
  harness must follow.

The dataset pipeline does not ship LLM model invocation or evaluation prompts.
A runner is external to it: it reads the prompt-only view, runs its
own LLM model loop with its own system prompt, answer instruction, and submit
tool, and writes a responses file. That split is `DS-ADR-20`; it keeps LLM model
selection and compute tools out of the dataset pipeline and leaves one scoring
predicate in the repository. The repository's own runner sits outside the
dataset pipeline at
[`eval/runner.md`](../../eval/implementation/runner.md) (`EV-01`).

## 2. Prompt-only view

`generator eval prompt-only` reads a release table and writes
`prompt-only.parquet`:

```bash
generator eval prompt-only \
  --release runs/run0001/releases/<release_id>/release.parquet \
  --out runs/run0001/evaluation/prompt-only.parquet
```

The view is a column projection, not a second release. It is a serving artifact:
it is not copied into the release directory and it is not part of `release_id`
(`DS-REQ-20`).

| Column | Format | Meaning |
|---|---|---|
| `task_id` | string | Release task key. |
| `split` | enum `train`, `validation`, `test` | Split assignment. |
| `prompt` | string | The dataset user message, answer-free. |
| `prompt_sha256` | string | SHA-256 of the `prompt` bytes; the writer checks it against `prompt`. |
| `answer_format` | enum | Selects the harness's submit tool and the grader's parser. |
| `answer_meaning` | enum | What the answer is about; the harness uses it with `answer_schema_version` to select the `structured` submit schema, and the report groups by it. |
| `answer_schema_version` | string | Version of the structured answer representation. |

The view never carries `gold_answer`, `scoring_rule`, `answer_sha256`,
`answer_evidence`, or `choices`. `answer_format` is not answer data: it names
the representation the harness must ask for, not the answer value.
`answer_meaning` names the answer's subject and, for `structured`, selects the
schema entry together with `answer_schema_version`; it is not the answer value.

The artifact identity is `release_table_sha256`, the prompt-only schema version,
and the grader version. The file is written atomically and is immutable for that
identity.

## 3. Harness interface

A harness writes one JSON object per line:

```json
{"task_id": "cadqatask:...", "response": "reasoning text ...\n{\"answer\": 25.13}"}
```

- `task_id` must name a row in the prompt-only view's release table.
- `response` is the LLM model's complete final response, unparsed.
- One response per task. A duplicate `task_id`, an unknown `task_id`, or a
  missing `task_id` or `response` field is an input error, not a score of zero.
- A task with no response line is graded `missing`.

The responses file is the harness's artifact, so it is JSONL rather than
Parquet: the harness owns its production and one line is an opaque completion.
The grader output is typed Parquet.

The harness supplies one typed `submit_*` tool selected by `answer_format`; the
runner serializes that tool's arguments into the `{"answer": ...}` envelope.
The dataset does not name the tool, and the LLM model does not choose it.

## 4. Submission contract and answer parsing

The LLM model's last JSON object with an `answer` key is the submission:

```json
{"answer": "B"}
```

A fenced JSON block is accepted because the last object is searched through the
whole response. If no `answer` envelope exists, the trimmed response is parsed
as the answer; a label, boolean, number, or integer may be bare text, and every
other format must be JSON.

| `answer_format` | Accepted `answer` value | Comparison |
|---|---|---|
| `multiple_choice` | JSON string label, or bare label | The label must be one of `choices[].label`; the grader resolves it to its candidate and compares labels. |
| `number` | JSON number or numeric string | Exact decimal parsed as a rational, then projected at the release precision; never binary float equality. |
| `integer` | JSON integer or integer string | Exact integer. A fractional value is unparseable. |
| `boolean` | JSON boolean, or `true`, `false`, `yes`, `no` | Exact boolean after normalization. |
| `coordinate` | JSON array of three numbers | Component by component. |
| `bounding_box` | JSON object `{"min": [x,y,z], "max": [x,y,z]}` | Six components: min x,y,z and max x,y,z. |
| `structured` | JSON value | Componentwise: object keys unordered, arrays ordered, numbers projected at the release precision. |

A value that does not parse under its format is graded `unparseable`, not
`incorrect`. The distinction matters: an LLM model that answers in the wrong
shape did not answer the task, and a report that merges the two hides a harness
or prompt defect.

## 5. Projection and scoring

The release states one numeric precision, four significant figures, and the
grader derives the grading tolerance from it. A row stores no tolerance.

| `scoring_rule` | Rule |
|---|---|
| `exact` | Rational equality; no rounding. |
| `numeric_tolerance` | Project the submitted value and the exact gold value to four significant figures and compare the canonical text. Equivalently, `abs(submitted - projected_gold) <= half a unit in the last stated place`, per component. |
| `structured_exact` | Componentwise: object keys unordered, arrays ordered, numbers compared at the release precision; strings and booleans exact. |

- The gold value is exact. Only the projection is rounded, and the tolerance is
  centred on the projected gold, not on the exact value, so the grader accepts
  exactly the submissions that render as the gold answer.
- A number, coordinate component, or bounding-box component is parsed as exact
  decimal text and compared as a rational, so `0.1` and `0.10` compare equal
  while formatting never decides correctness.
- The grading tolerance is derived from the exact gold and the release
  precision; it is not a release column and has no per-task override
  (`DS-REQ-14`).
- The unit is the answer meaning's unit. The submitted value is compared in the
  same unit as the gold answer, with no conversion; the dataset card states the
  unit convention.
- `multiple_choice`, `integer`, and `boolean` answers are exact. The release
  precision does not relax their comparison.
- A row whose gold answer kind does not match `answer_format`, or whose
  multiple-choice gold label is not in `choices`, is a release-definition
  defect. The grader stops instead of scoring it.

The projection is the precision the release states, so the grader and `03b`
construction use one relation, `same_answer` (`DS-REQ-15`). A task cannot pass
construction answer uniqueness and fail scoring.

## 6. Grader output

`generator eval grade` writes `grades.parquet` and prints a summary:

```bash
generator eval grade \
  --release runs/run0001/releases/<release_id>/release.parquet \
  --responses runs/run0001/evaluation/responses.jsonl \
  --out runs/run0001/evaluation/grades.parquet
```

| Column | Format | Meaning |
|---|---|---|
| `task_id` | string | Release task key. |
| `answer_format` | enum | Format the row was graded under. |
| `status` | enum `correct`, `incorrect`, `unparseable`, `missing` | Outcome. |
| `detail` | string | `matches gold`, `differs from gold`, the parse error, or `no response`. |
| `submitted_answer` | string | The parsed answer as compact text; empty when unparseable or missing. |

The summary is one JSON object on standard output:

```json
{"total": 2, "correct": 1, "incorrect": 1, "unparseable": 0, "missing": 0, "accuracy": "0.5000", "path": "runs/run0001/evaluation/grades.parquet"}
```

`accuracy` is `correct / total` with four decimal places. A run with incorrect
answers exits 0: the grader ran successfully and the score is data, matching the
run contract's rule that rejections do not change the exit code. A malformed
invocation, an unreadable release, a duplicate or unknown response, or a release
definition defect exits 1.

## 7. Test contract

The Go tests sit beside the package and are the contract for the deliverable.

| Test | Asserts |
|---|---|
| `grade_test.go` `TestGradeScoresGoldAndNearMiss` | A gold answer is `correct`; a near miss on the same row is `incorrect`. |
| `grade_test.go` `TestGradeFormats` | Every answer format parses and compares; a value outside the projected tolerance is `incorrect`; a wrong shape is `unparseable`. |
| `grade_test.go` `TestGradeRejectsDefinitionDefects` | A gold kind/format mismatch and a gold label absent from `choices` stop the grader. |
| `grade_test.go` `TestGradeRejectsResponseMismatch` | A duplicate and an unknown `task_id` are input errors; a missing response is `missing`. |
| `prompt_only_test.go` `TestPromptOnlyViewOmitsAnswers` | The view has only the prompt columns, every `prompt_sha256` recomputes, and a corrupted prompt hash is rejected. |
| `run/evaluation_test.go` `TestEvalCLI` | The CLI writes the view and the grades through the production Parquet reader. |

Verification:

```bash
(cd generator && go test -count=1 ./internal/evaluation/ ./internal/run/)
```

## 8. Resolved questions

- Accuracy by the PRD's `relation_families` and `measurement_scopes` is not a
  separate reporting dimension. The paper-promise audit records the schema gap
  ([`plans/nov/21/paper-promise-audit.md`](../../../plans/nov/21/paper-promise-audit.md#schema-gap-the-evaluation-contract-will-not-fix));
  the evaluation analysis unit is the predicate/operation slice
  ([`eval/report.md`](../../eval/implementation/report.md#3-cells-and-slices)),
  which subsumes those groupings. **Resolved 2026-12-03.**
