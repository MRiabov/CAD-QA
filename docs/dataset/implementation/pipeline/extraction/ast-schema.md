# AST extraction result schema

**Parent:** [`README.md`](README.md).

**Status:** active, 2026-11-27. The artifact representation is `EX-27`.

This document fixes the AST extraction artifact produced by `02a` (`EX-27`).
Physical partitioning is in [`artifacts.md`](artifacts.md); the document members
and their field meanings are in the `ast/` documents and declared by
[`CadQueryAstDocument`](../streamlined/models/02-execute-cadquery-and-build-graph.md).

`ast_schema_version = "cadqa-ast-v2"`.

## `ast_program`

| Column | Parquet value category | Null | Meaning |
|---|---|---|---|
| `program_id` | `STRING` | not null | `cadqaprog:<program_sha256>`. |
| `program_sha256` | `STRING` | not null | Normalized program hash. |
| `normalization_version` | `STRING` | not null | `01d` normalization version. |
| `extractor_version` | `STRING` | not null | `02a` implementation version. |
| `ast_schema_version` | `STRING` | not null | `cadqa-ast-v2`. |
| `canonicalization_version` | `STRING` | not null | Canonical JSON version. |
| `ast_status` | `STRING` enum `success`, `failure` | not null | Terminal result. |
| `import_alias` | `STRING` | null | Always `cq` on success. |
| `ast_extraction_result_sha256` | `STRING` | null | Canonical hash of the program envelope and document. |
| `failure_kind` | `STRING` | null | AST rejection category. |
| `failure_message` | `STRING` | null | Failure message. |
| `failure_line` | `INT64` | null | One-based CadQuery program line. |
| `ast_json` | `JSON` | null | Canonical AST document on success. |

Exactly one row exists per `program_id`.

The `ast_json` column is a `BYTE_ARRAY` with the Parquet JSON logical type.
Python writes it with `pa.json_()`; Go reads and writes it with
`parquet:"ast_json,optional,json"`. The logical type marks the bytes as a JSON
document; it does not canonicalise or validate them, so the writer applies the
form below. A tool that drops the logical type must not rewrite this table,
following the same rule as the UUID logical type in `DS-ADR-05`.

## Document

`ast_json` is the canonical JSON of `CadQueryAstDocument`:

- `operations`: `AstOperation` records, ascending `order`;
- `aliases`: `AstAlias` records, ascending `order`;
- `workplanes`: `AstWorkplane` records in creating-operation order, then
  ordinal;
- `profiles`: `AstProfile` records in the same order;
- `paths`: `AstPath` records in the same order;
- `selectors`: `AstSelector` records in the same order.

No member repeats `program_id`, `program_sha256`, a version, `ast_status`, the
result hash, or the failure detail; the row owns those. Every declared field is
present, an absent scalar is null, and an absent list or map is empty. Map keys
are sorted. A list preserves the order above; the writer never sorts a list
independently of its IDs. `AstExpression` and `DictEntry` are recursive document
members, not Parquet structs. The document is written to the
`CadQueryAstDocument` shape; typed model validation and the expression members
land with the `02a` expression projection. Parquet checks only the envelope
columns.

`ast_json` is canonical JSON, so every double in it is a canonical decimal
string, not a JSON number ([`canonicalization.md`](canonicalization.md)).
`CadQueryAstDocument` and its members are the decoded form, and a reader parses
those strings into the typed model's `double` fields before validating. Integers
stay JSON numbers. This keeps one canonical-JSON definition and makes the
document byte-identical on replay.

`literal_value` uses a tagged string encoding: `int64:<value>`,
`double:<canonical decimal>`, `string:<value>`, `bool:true`, `bool:false`, or
`null`.

## AST extraction result hash

`ast_extraction_result_sha256` is the SHA-256, using
[`canonicalization.md`](canonicalization.md), of the canonical JSON of:

```text
{"program": <the ast_program row without ast_extraction_result_sha256 and ast_json>,
 "document": <the decoded ast_json document>}
```

The hash covers the program envelope and every document member. A rejection has
`ast_extraction_result_sha256 = null`, `ast_json = null`, and the failure
columns set. `02b` copies the hash into the runtime result; `02c` compares it.

## Reader rejection

`02b` rejects the row when:

- `ast_schema_version` is not `cadqa-ast-v2`;
- `ast_status = success` has no `ast_json`, or `ast_status = failure` has one;
- `ast_json` is not JSON;
- `ast_extraction_result_sha256` is missing on success, or does not match the
  hash recomputed from the row and the decoded document.

`02c` rejects the row when the schema version is not `cadqa-ast-v2`, the success
row has no `ast_json`, or its `ast_extraction_result_sha256` differs from the
hash `02b` copied into `runtime_program`. The document members are built by
`02a` from its typed extractor state, so member order, IDs, and references are a
writer contract; a reader that consumes validated upstream parts checks the
version, presence, and hash chain above.

## Schema change rules

A change to a column, document member, enum, hash input, or ordering rule bumps
`ast_schema_version`; a change to the parser, classifier, allowlist, or hash
input also bumps `extractor_version`. The shared extraction rules are in
[`README.md`](README.md#versions) and
[`artifacts.md`](artifacts.md#schema-change-rules).
