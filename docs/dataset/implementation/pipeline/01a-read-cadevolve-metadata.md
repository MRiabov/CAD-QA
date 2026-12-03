# 01a — Read CADEvolve metadata

**Parent:** [`01-external-dataset-etl.md`](01-external-dataset-etl.md).

**Purpose:** read the metadata columns of the prepared CADEvolve Parquet cache,
without downloading program text or executing anything.

## Input / output

- Input: the `cadevolve_sources.parquet` file from
  [`MRiabov/cadevolve-parquet`](https://huggingface.co/datasets/MRiabov/cadevolve-parquet).
- Output: program metadata records with path, collection, path family, geometry
  tags, generator, and upstream hash, plus the `cache_revision` and
  `cache_schema_version` they were read at.

The run manifest declares the expected external dataset revision. `01a` verifies
the observed `cache_revision` against it; a mismatch stops the run before any
part is written. See
[`../run-contract.md`](../run-contract.md#2-run-identity-and-the-run-manifest).

The cache is already cleaned: all 1,998,810 rows are `.py` records, all import
CadQuery, and all have non-empty program text. There is no non-program-record
filter to apply, and no program-size cutoff: the corpus executed without
significant trouble during the last dataset regeneration.

## Behavior

- Read metadata columns with column projection and streaming/range reads.
- Do not download `normalized_code`; `01c` fetches it only for selected rows.
- Preserve `source_id`, `normalized_archive_member_path`, `source_subtree`,
  `source_collection`, `path_family`, `source_feature_tags`, `generator_id`, and
  `normalized_source_code_hash`.
- The `path_family` column is a CADEvolve path label, not a CAD-QA domain term.
  `01b` derives `cadevolve_program_family_id` from it.
- `source_feature_tags` is cache metadata, not a CADEvolve paper term. Its
  values include `void_cut`, `kernel_face_selector`, `kernel_edge_selector`,
  `profile_polyline`, `path_curve`, and `kernel_vertex_selector`. The cache
  writes the column as a three-level `LIST`, so the Go field carries the `list`
  Parquet tag; without it the column infers as `repeated` and every row reads as
  empty.
- Read every metadata row; do not apply a local "looks like CadQuery" heuristic.
- Do not normalize or execute CadQuery.

## Cache

The single metadata part is a unit of its own, and the shared cache serves it
by its unit identity: the external dataset revision, the cache schema version,
and the `metadata_reader` version. A run that allocates a new run directory for
a changed balance, plan seed, selection policy, or release seed restores the
part instead of reading the external dataset again; a changed reader version is
a different unit and misses. A hit is an exact reuse, not a dev reuse: the part
is immutable and byte-identical to a fresh read
([`../run-contract.md#8-cache`](../run-contract.md#8-cache)).
