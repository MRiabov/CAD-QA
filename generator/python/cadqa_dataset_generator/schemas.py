"""Explicit Parquet schemas for the Python worker artifacts.

The field sets mirror
``docs/dataset/implementation/pipeline/extraction/ast-schema.md`` and
``runtime-schema.md``. The walking skeleton writes the columns the Go stages
read; the full expression-tree projection belongs to the 02a depth work
(P0-W3).
"""

from __future__ import annotations

import pyarrow as pa

PROGRAM_TEXT_SPAN = pa.struct(
    [
        ("start_line", pa.int64()),
        ("start_column", pa.int64()),
        ("end_line", pa.int64()),
        ("end_column", pa.int64()),
    ]
)

POINT2D = pa.struct([("x", pa.float64()), ("y", pa.float64())])
POINT3D = pa.struct([("x", pa.float64()), ("y", pa.float64()), ("z", pa.float64())])
VECTOR3D = pa.struct([("x", pa.float64()), ("y", pa.float64()), ("z", pa.float64())])
BOUNDING_BOX = pa.struct([("min", POINT3D), ("max", POINT3D)])
BOUNDING_BOX_CHANGE = pa.struct([("before", BOUNDING_BOX), ("after", BOUNDING_BOX)])
TOPOLOGY_DELTA = pa.struct(
    [
        ("face_delta", pa.int64()),
        ("edge_delta", pa.int64()),
        ("vertex_delta", pa.int64()),
    ]
)

NORMALIZED_PROGRAM = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("raw_program_sha256", pa.string()),
        ("normalization_version", pa.string()),
        ("canonical_text", pa.string()),
        ("cadevolve_program_family_id", pa.string()),
    ]
)

FAILURE_RECORD = pa.schema(
    [
        ("failure_id", pa.uuid()),
        ("pipeline_stage", pa.string()),
        ("program_id", pa.string()),
        ("task_id", pa.string()),
        ("input_sha256", pa.string()),
        ("reason_code", pa.string()),
        ("disposition", pa.string()),
        ("detail", pa.string()),
        ("program_line", pa.int64()),
        ("program_span", PROGRAM_TEXT_SPAN),
        ("occurrence_count", pa.int64()),
    ]
)

AST_PROGRAM = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("normalization_version", pa.string()),
        ("extractor_version", pa.string()),
        ("ast_schema_version", pa.string()),
        ("canonicalization_version", pa.string()),
        ("ast_status", pa.string()),
        ("import_alias", pa.string()),
        ("ast_extraction_result_sha256", pa.string()),
        ("failure_kind", pa.string()),
        ("failure_message", pa.string()),
        ("failure_line", pa.int64()),
    ]
)

AST_OPERATIONS = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("operation_id", pa.string()),
        ("order", pa.int64()),
        ("source_line", pa.int64()),
        ("source_span", PROGRAM_TEXT_SPAN),
        ("result_var", pa.string()),
        ("method", pa.string()),
        ("operation_kind", pa.string()),
        ("receiver_var", pa.string()),
        ("input_vars", pa.list_(pa.string())),
        ("is_state_producing", pa.bool_()),
        ("feature_kind", pa.string()),
        ("solid_kind", pa.string()),
    ]
)

AST_ALIASES = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("alias_id", pa.string()),
        ("alias_kind", pa.string()),
        ("order", pa.int64()),
        ("source_line", pa.int64()),
        ("result_var", pa.string()),
        ("target_var", pa.string()),
        ("source_span", PROGRAM_TEXT_SPAN),
    ]
)

AST_WORKPLANES = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("workplane_id", pa.string()),
        ("operation_id", pa.string()),
        ("workplane_kind", pa.string()),
        ("named_plane", pa.string()),
        ("origin", POINT3D),
        ("x_direction", VECTOR3D),
        ("normal", VECTOR3D),
        ("frame_status", pa.string()),
        ("derived_from_workplane_id", pa.string()),
        ("source_selector_id", pa.string()),
        ("offset", pa.float64()),
        ("tag", pa.string()),
        ("source_span", PROGRAM_TEXT_SPAN),
    ]
)

AST_PROFILES = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("profile_id", pa.string()),
        ("operation_id", pa.string()),
        ("profile_kind", pa.string()),
        ("points", pa.list_(POINT2D)),
        ("is_closed", pa.bool_()),
        ("workplane_id", pa.string()),
        ("source_span", PROGRAM_TEXT_SPAN),
    ]
)

AST_PATHS = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("path_id", pa.string()),
        ("operation_id", pa.string()),
        ("path_kind", pa.string()),
        ("is_closed", pa.bool_()),
        ("workplane_id", pa.string()),
        ("source_span", PROGRAM_TEXT_SPAN),
    ]
)

AST_SELECTORS = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("selector_id", pa.string()),
        ("operation_id", pa.string()),
        ("selector_kind", pa.string()),
        ("selected_entity_category", pa.string()),
        ("selector_expression", pa.string()),
        ("receiver_var", pa.string()),
        ("source_span", PROGRAM_TEXT_SPAN),
    ]
)

AST_FAILURES = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("failure_kind", pa.string()),
        ("message", pa.string()),
        ("source_line", pa.int64()),
    ]
)

RUNTIME_PROGRAM = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("normalization_version", pa.string()),
        ("extractor_version", pa.string()),
        ("runtime_schema_version", pa.string()),
        ("canonicalization_version", pa.string()),
        ("ast_extraction_result_sha256", pa.string()),
        ("runtime_status", pa.string()),
        ("runtime_extraction_result_sha256", pa.string()),
        ("python_version", pa.string()),
        ("cadquery_version", pa.string()),
        ("ocp_version", pa.string()),
        ("timeout_seconds", pa.int64()),
        ("memory_bytes", pa.int64()),
        ("environment_id", pa.string()),
        ("cache_key", pa.string()),
    ]
)

RUNTIME_RECORDINGS = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("operation_id", pa.string()),
        ("result_var", pa.string()),
        ("result_kind", pa.string()),
        ("state_id", pa.string()),
        ("selector_result_id", pa.string()),
        ("source_span", PROGRAM_TEXT_SPAN),
    ]
)

CAD_TOPOLOGY_IDENTITY = pa.struct(
    [
        ("point", POINT3D),
        ("start", POINT3D),
        ("end", POINT3D),
        ("length", pa.float64()),
        ("centroid", POINT3D),
        ("area", pa.float64()),
        ("normal", VECTOR3D),
        ("bbox", BOUNDING_BOX),
    ]
)

RUNTIME_ENTITIES = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("state_id", pa.string()),
        ("entity_id", pa.string()),
        ("entity_category", pa.string()),
        ("fingerprint", CAD_TOPOLOGY_IDENTITY),
        ("fingerprint_sha256", pa.string()),
        ("face_surface_kind", pa.string()),
        ("edge_curve_kind", pa.string()),
        ("is_closed", pa.bool_()),
    ]
)

RUNTIME_STATES = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("state_id", pa.string()),
        ("operation_id", pa.string()),
        ("shape_hash", pa.string()),
        ("is_solid", pa.bool_()),
        ("is_valid", pa.bool_()),
        ("volume", pa.float64()),
        ("bbox_min", POINT3D),
        ("bbox_max", POINT3D),
        ("centroid", POINT3D),
        ("face_count", pa.int64()),
        ("edge_count", pa.int64()),
        ("vertex_count", pa.int64()),
        ("entity_table_ref", pa.string()),
        ("source_span", PROGRAM_TEXT_SPAN),
    ]
)

RUNTIME_TOPOLOGY = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("topology_id", pa.string()),
        ("state_id", pa.string()),
        ("relation_kind", pa.string()),
        ("from_entity_id", pa.string()),
        ("to_entity_id", pa.string()),
    ]
)

RUNTIME_WORKPLANES = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("workplane_id", pa.string()),
        ("operation_id", pa.string()),
        ("origin", POINT3D),
        ("x_direction", VECTOR3D),
        ("normal", VECTOR3D),
        ("workplane_kind", pa.string()),
        ("named_plane", pa.string()),
        ("source_span", PROGRAM_TEXT_SPAN),
    ]
)

RUNTIME_SELECTORS = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("selector_result_id", pa.string()),
        ("selector_id", pa.string()),
        ("selected_entity_category", pa.string()),
        ("state_id", pa.string()),
        ("selected_entity_ids", pa.list_(pa.string())),
        ("count", pa.int64()),
        ("source_span", PROGRAM_TEXT_SPAN),
    ]
)

RUNTIME_POINT_PROBES = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("probe_id", pa.string()),
        ("state_id", pa.string()),
        ("probe_index", pa.int64()),
        ("point", POINT3D),
        ("is_inside", pa.bool_()),
        ("distance_to_face_surface", pa.float64()),
        ("classifier", pa.string()),
        ("margin", pa.float64()),
        ("source_span", PROGRAM_TEXT_SPAN),
    ]
)

RUNTIME_PAIR_DISTANCES = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("pair_id", pa.string()),
        ("state_id", pa.string()),
        ("subject_entity_id", pa.string()),
        ("object_entity_id", pa.string()),
        ("subject_category", pa.string()),
        ("object_category", pa.string()),
        ("distance", pa.float64()),
        ("kernel_call", pa.string()),
    ]
)

RUNTIME_EFFECTS = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("effect_id", pa.string()),
        ("operation_id", pa.string()),
        ("before_state_id", pa.string()),
        ("after_state_id", pa.string()),
        ("volume_change", pa.float64()),
        ("bbox_change", BOUNDING_BOX_CHANGE),
        ("topology_change", TOPOLOGY_DELTA),
    ]
)

RUNTIME_FAILURES = pa.schema(
    [
        ("program_id", pa.string()),
        ("program_sha256", pa.string()),
        ("error_kind", pa.string()),
        ("operation_id", pa.string()),
        ("message", pa.string()),
        ("source_line", pa.int64()),
        ("source_span", PROGRAM_TEXT_SPAN),
        ("cache_key", pa.string()),
    ]
)

RUNTIME_TABLES = {
    "runtime_program.parquet": RUNTIME_PROGRAM,
    "runtime_recordings.parquet": RUNTIME_RECORDINGS,
    "runtime_states.parquet": RUNTIME_STATES,
    "runtime_entities.parquet": RUNTIME_ENTITIES,
    "runtime_topology.parquet": RUNTIME_TOPOLOGY,
    "runtime_workplanes.parquet": RUNTIME_WORKPLANES,
    "runtime_selectors.parquet": RUNTIME_SELECTORS,
    "runtime_point_probes.parquet": RUNTIME_POINT_PROBES,
    "runtime_pair_distances.parquet": RUNTIME_PAIR_DISTANCES,
    "runtime_effects.parquet": RUNTIME_EFFECTS,
    "runtime_failures.parquet": RUNTIME_FAILURES,
}

AST_TABLES = {
    "ast_program.parquet": AST_PROGRAM,
    "ast_operations.parquet": AST_OPERATIONS,
    "ast_aliases.parquet": AST_ALIASES,
    "ast_workplanes.parquet": AST_WORKPLANES,
    "ast_profiles.parquet": AST_PROFILES,
    "ast_paths.parquet": AST_PATHS,
    "ast_selectors.parquet": AST_SELECTORS,
    "ast_failures.parquet": AST_FAILURES,
}
