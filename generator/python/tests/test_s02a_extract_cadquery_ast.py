"""02a extract CadQuery AST tests.

The contract is
``docs/dataset/implementation/pipeline/testing/02a-extract-cadquery-ast.md``.
The happy path reads the one `ast_program` row and its `ast_json` document. The
expression projection is not here: it is the next `02a` depth item.
"""

from __future__ import annotations

import hashlib
import json
from pathlib import Path
from typing import Any

import pyarrow as pa
import pyarrow.parquet as pq
import pytest

from cadqa_dataset_generator.canonicalization import (
    canonical_json,
    sha256_canonical,
)
from cadqa_dataset_generator.contracts import S02aExtractCadqueryAstRequest
from cadqa_dataset_generator.s02a_extract_cadquery_ast import (
    AstRejection,
    Extractor,
    run,
)
from cadqa_dataset_generator.schemas import AST_TABLES, NORMALIZED_PROGRAM

GOLDEN = (
    Path(__file__).parents[3]
    / "docs/dataset/implementation/pipeline/testing/golden/box-with-hole.json"
)
IDENTITY = "a" * 64


def golden_program() -> dict[str, str]:
    return json.loads(GOLDEN.read_text())["program"]


def normalized_row(text: str, *, index: int = 0) -> dict[str, object]:
    """Return one `01d` row for a program text, with a stable identity."""

    canonical = text if text.endswith("\n") else text + "\n"
    digest = hashlib.sha256(canonical.encode()).hexdigest()
    return {
        "program_id": f"cadqaprog:{digest}",
        "program_sha256": digest,
        "raw_program_sha256": digest,
        "normalization_version": "01d-v1",
        "canonical_text": canonical,
        "cadevolve_program_family_id": f"family:{index}",
    }


def run_pipeline_stage(
    tmp_path: Path, texts: list[str]
) -> dict[str, list[dict[str, Any]]]:
    """Run the real `02a` pipeline stage and read every persisted table back."""

    normalized = tmp_path / "normalized.parquet"
    pq.write_table(
        pa.Table.from_pylist(
            [normalized_row(text, index=index) for index, text in enumerate(texts)],
            schema=NORMALIZED_PROGRAM,
        ),
        normalized,
    )
    result = run(
        S02aExtractCadqueryAstRequest(
            artifact_identity_sha256=IDENTITY,
            generator_version="test",
            normalized_part_paths=[str(normalized)],
            output_directory=str(tmp_path / "out"),
            shard_index=0,
        )
    )
    assert result.success_count + result.failure_count == len(texts)
    tables: dict[str, list[dict[str, Any]]] = {}
    for name in AST_TABLES:
        path = Path(result.ast_part_directory) / name
        tables[name] = pq.read_table(path).to_pylist() if path.exists() else []
    return tables


def extract(text: str) -> Extractor:
    """Extract one program and return the extractor with its bindings."""

    extractor = Extractor("cadqaprog:test", "0" * 64, "01d-v1")
    extractor.extract(text)
    return extractor


def program(*lines: str) -> str:
    return "import cadquery as cq\n\n" + "\n".join(lines) + "\n"


def test_02a_extract_happy_path_adversarial(tmp_path: Path) -> None:
    golden = golden_program()
    tables = run_pipeline_stage(tmp_path, [golden["text"]])
    program_row = tables["ast_program.parquet"][0]
    document = json.loads(program_row["ast_json"])
    operations = document["operations"]

    assert program_row["program_id"] == golden["program_id"]
    assert program_row["program_sha256"] == golden["program_sha256"]
    assert program_row["normalization_version"] == "01d-v1"
    assert program_row["import_alias"] == "cq"
    assert program_row["ast_status"] == "success"
    assert program_row["ast_schema_version"] == "cadqa-ast-v2"
    assert program_row["ast_extraction_result_sha256"]

    assert [row["order"] for row in operations] == [0, 1, 2, 3, 4, 5]
    assert [row["operation_id"] for row in operations] == [
        f"op:{order:06d}" for order in range(6)
    ]
    assert [row["source_line"] for row in operations] == [3, 4, 5, 6, 7, 8]
    assert [row["result_var"] for row in operations] == [
        "wp",
        "box",
        "top",
        "plane",
        "hole",
        "result",
    ]
    assert operations[0]["receiver_var"] is None
    assert [row["receiver_var"] for row in operations[1:]] == [
        "wp",
        "box",
        "top",
        "plane",
        "hole",
    ]
    assert [row["operation_kind"] for row in operations] == [
        "workplane",
        "solid",
        "cadquery_selector",
        "workplane",
        "sketch",
        "modifier",
    ]
    assert [row["is_state_producing"] for row in operations] == [
        False,
        True,
        False,
        False,
        False,
        True,
    ]
    assert (operations[1]["feature_kind"], operations[1]["solid_kind"]) == (
        "add_material",
        "primitive",
    )
    assert (operations[5]["feature_kind"], operations[5]["solid_kind"]) == (
        "remove_material",
        "modifier",
    )
    assert operations[1]["input_vars"] == ["wp"]
    assert operations[5]["input_vars"] == ["hole"]

    cadquery_selector = document["selectors"][0]
    assert cadquery_selector["selected_entity_category"] == "face"
    assert cadquery_selector["selector_kind"] == "string"
    assert cadquery_selector["selector_expression"] == ">Z"
    assert cadquery_selector["receiver_var"] == "box"

    cadquery_workplane = document["workplanes"][0]
    assert cadquery_workplane["named_plane"] == "xy"
    assert cadquery_workplane["frame_status"] == "explicit"

    measured = {"volume", "area", "length", "state_id", "entity_id"}
    for row in operations:
        assert measured.isdisjoint(row)


def test_02a_ast_document(tmp_path: Path) -> None:
    golden = golden_program()
    tables = run_pipeline_stage(tmp_path, [golden["text"]])
    assert set(tables) == {"ast_program.parquet"}
    part = tmp_path / "out" / "parts" / f"shard-00-{IDENTITY}" / "ast_program.parquet"
    assert sorted(path.name for path in part.parent.iterdir()) == [
        "ast_program.parquet",
        "failures.parquet",
    ]
    table = pq.read_table(part)
    assert isinstance(table.schema.field("ast_json").type, pa.JsonType)
    program_row = tables["ast_program.parquet"][0]
    assert isinstance(program_row["ast_json"], str)
    document = json.loads(program_row["ast_json"])
    assert program_row["ast_json"] == canonical_json(document)
    envelope = {
        key: value
        for key, value in program_row.items()
        if key not in ("ast_json", "ast_extraction_result_sha256")
    }
    assert program_row["ast_extraction_result_sha256"] == sha256_canonical(
        {"program": envelope, "document": document}
    )
    assert set(document) == {
        "operations",
        "aliases",
        "workplanes",
        "profiles",
        "paths",
        "selectors",
    }
    for member in ("operations", "aliases", "workplanes", "profiles", "paths"):
        assert all("program_id" not in row for row in document[member])
        assert all("program_sha256" not in row for row in document[member])
    fields = {
        "operations": {
            "operation_id",
            "order",
            "source_line",
            "source_span",
            "result_var",
            "method",
            "operation_kind",
            "receiver",
            "receiver_var",
            "args",
            "kwargs",
            "input_vars",
            "is_state_producing",
            "feature_kind",
            "solid_kind",
        },
        "workplanes": {
            "workplane_id",
            "operation_id",
            "workplane_kind",
            "named_plane",
            "origin",
            "x_direction",
            "normal",
            "frame_status",
            "derived_from_workplane_id",
            "source_selector_id",
            "offset",
            "tag",
            "args",
            "source_span",
        },
        "profiles": {
            "profile_id",
            "operation_id",
            "profile_kind",
            "dimensions",
            "points",
            "is_closed",
            "workplane_id",
            "source_span",
        },
        "selectors": {
            "selector_id",
            "operation_id",
            "selector_kind",
            "selected_entity_category",
            "selector_expression",
            "receiver_var",
            "filter_predicate",
            "source_span",
        },
    }
    for member, expected in fields.items():
        for row in document[member]:
            assert set(row) == expected

    rerun_root = tmp_path / "rerun"
    rerun_root.mkdir()
    run_pipeline_stage(rerun_root, [golden["text"]])
    rerun_part = (
        rerun_root / "out" / "parts" / f"shard-00-{IDENTITY}" / "ast_program.parquet"
    )
    assert rerun_part.read_bytes() == part.read_bytes()


def test_02a_expression_tree_is_not_evaluated() -> None:
    extractor = extract(
        program(
            'wp = cq.Workplane("XY")',
            "box = wp.box(10, 20, 5)",
            "moved = box.translate(cq.Vector(1, 2, 3))",
            "result = moved",
        )
    )
    argument = extractor.ast.operations[2]["args"][0]
    assert argument["expression_kind"] == "call"
    assert argument["callee"]["expression_kind"] == "attribute"
    assert argument["callee"]["attribute"] == "Vector"
    with pytest.raises(AstRejection) as rejected:
        extract(
            program(
                'wp = cq.Workplane("XY")',
                "box = wp.box(1, 2, 3)",
                "moved = box.translate(helper(1))",
                "result = moved",
            )
        )
    assert rejected.value.reason == "unsupported_expression"


def test_02a_expression_projection() -> None:
    extractor = extract(
        program(
            'wp = cq.Workplane("XY", origin=(1, 2, 3))',
            "box = wp.box(10, 20, 5)",
            "result = box",
        )
    )
    constructor, box = extractor.ast.operations
    assert constructor["receiver"]["name"] == "cq"
    assert constructor["args"][0]["literal_value"] == "XY"
    assert constructor["kwargs"]["origin"]["expression_kind"] == "tuple"
    assert box["receiver"]["expression_kind"] == "name"
    assert box["receiver"]["name"] == "wp"
    assert [argument["literal_value"] for argument in box["args"]] == [10, 20, 5]


def test_02a_cadquery_profile_dimensions_and_points() -> None:
    extractor = extract(
        program(
            'wp = cq.Workplane("XY")',
            "hole = wp.circle(2)",
            'flat = cq.Workplane("XY")',
            "shape = flat.polygon(6, 4)",
            "result = shape",
        )
    )
    circle, polygon = extractor.ast.profiles
    assert circle["dimensions"]["radius"]["literal_value"] == 2
    assert polygon["dimensions"]["nSides"]["literal_value"] == 6
    assert polygon["dimensions"]["diameter"]["literal_value"] == 4
    assert polygon["points"] == []


def test_02a_cadquery_profile_is_one_sketch_run() -> None:
    run = extract(
        program(
            'wp = cq.Workplane("XY")',
            "a = wp.circle(2)",
            "b = a.circle(1)",
            "result = b.extrude(1)",
        )
    )
    assert [row["profile_id"] for row in run.ast.profiles] == ["op:000002:0"]
    assert run.ast.profiles[0]["profile_kind"] == "circle"
    assert run.ast.profiles[0]["dimensions"]["radius"]["literal_value"] == 1

    mixed = extract(
        program(
            'wp = cq.Workplane("XY")',
            "a = wp.rect(5, 5)",
            "b = a.center(5, 0)",
            "c = b.circle(1)",
            "result = c.extrude(1)",
        )
    )
    assert [row["profile_id"] for row in mixed.ast.profiles] == ["op:000003:0"]
    assert mixed.ast.profiles[0]["profile_kind"] == "other"

    unused = extract(
        program(
            'wp = cq.Workplane("XY")',
            "a = wp.circle(1)",
            "result = a",
        )
    )
    assert [row["profile_id"] for row in unused.ast.profiles] == ["op:000001:0"]

    construction_offset = extract(
        program(
            'wp = cq.Workplane("XY")',
            "a = wp.rect(5, 5)",
            "b = a.offset2D(1, forConstruction=True)",
            "c = b.circle(1)",
            "result = c.extrude(1)",
        )
    )
    assert [row["profile_id"] for row in construction_offset.ast.profiles] == [
        "op:000003:0"
    ]
    assert construction_offset.ast.profiles[0]["profile_kind"] == "circle"

    point_set = extract(
        program(
            'wp = cq.Workplane("XY")',
            "a = wp.pushPoints([(0, 0)])",
            "b = a.circle(1)",
            "result = b",
        )
    )
    assert [row["profile_id"] for row in point_set.ast.profiles] == ["op:000002:0"]

    path = extract(
        program(
            'wp = cq.Workplane("XY")',
            "a = wp.polyline([(0, 0), (1, 0), (1, 1)])",
            "b = a.close()",
            "result = b.extrude(1)",
        )
    )
    assert [row["profile_id"] for row in path.ast.profiles] == ["op:000002:0"]
    assert path.ast.profiles[0]["profile_kind"] == "other"
    assert path.ast.profiles[0]["is_closed"] is True


def test_02a_alias_target_expression() -> None:
    extractor = extract(
        program(
            'wp = cq.Workplane("XY")',
            "box = wp.box(10, 20, 5)",
            'top = box.faces(">Z")',
            "one = top[0]",
            "result = one",
        )
    )
    aliases = extractor.ast.aliases
    subscript_alias = aliases[-2]
    assert subscript_alias["target_expression"]["expression_kind"] == "subscript"
    assert subscript_alias["target_expression"]["subscript"]["literal_value"] == 0


def test_02a_filter_predicate() -> None:
    extractor = extract(
        program(
            'wp = cq.Workplane("XY")',
            "box = wp.box(10, 20, 5)",
            'edges = box.edges(">Z")',
            "short = edges.filter(lambda e: e.Length() <= 12.5)",
            "result = short",
        )
    )
    cadquery_selector = extractor.ast.selectors[-1]
    assert cadquery_selector["selector_kind"] == "filter"
    assert cadquery_selector["selected_entity_category"] == "edge"
    assert cadquery_selector["filter_predicate"] == {
        "attribute": "Length",
        "comparator": "le",
        "threshold": 12.5,
    }


def test_02a_filter_needs_a_prior_selection() -> None:
    with pytest.raises(AstRejection) as rejected:
        extract(
            program(
                'wp = cq.Workplane("XY")',
                "short = wp.filter(lambda e: e.Length() < 5)",
                "result = short",
            )
        )
    assert rejected.value.reason == "unsupported_call"


def test_02a_filter_rejects_other_predicates() -> None:
    for predicate in (
        "lambda x: x.Length() < 5",
        "lambda e: e.Length() > 5",
        "lambda e: e.Length() < wp",
    ):
        with pytest.raises(AstRejection) as rejected:
            extract(
                program(
                    'wp = cq.Workplane("XY")',
                    "box = wp.box(1, 2, 3)",
                    'edges = box.edges(">Z")',
                    f"short = edges.filter({predicate})",
                    "result = short",
                )
            )
        assert rejected.value.reason == "unsupported_call"


def test_02a_transformed_workplane() -> None:
    extractor = extract(
        program(
            'wp = cq.Workplane("XY")',
            "rotated = wp.transformed(rotate=(0, 0, 45))",
            "result = rotated",
        )
    )
    operation = extractor.ast.operations[1]
    assert operation["method"] == "transformed"
    assert operation["args"] == []
    cadquery_workplane = extractor.ast.workplanes[1]
    assert cadquery_workplane["workplane_kind"] == "custom"
    assert cadquery_workplane["frame_status"] == "unknown"
    assert cadquery_workplane["derived_from_workplane_id"] == "op:000000:0"
    assert cadquery_workplane["args"][0]["expression_kind"] == "tuple"


def test_02a_cadquery_selector_forms() -> None:
    cases = [
        ('y = x.faces(">Z")', "string"),
        ("y = x.faces()", "implicit"),
        ("y = x.faces(cq.NearestToPointSelector((0, 0, 1)))", "call"),
    ]
    for call, cadquery_selector_kind in cases:
        extractor = extract(
            program(
                'wp = cq.Workplane("XY")', "x = wp.box(1, 2, 3)", call, "result = y"
            )
        )
        assert len(extractor.ast.selectors) == 1
        cadquery_selector = extractor.ast.selectors[0]
        assert cadquery_selector["selector_kind"] == cadquery_selector_kind
        assert cadquery_selector["selected_entity_category"] == "face"


def test_02a_construction_sketch_is_not_a_cadquery_profile() -> None:
    for call in ("circle(2, forConstruction=True)", "circle(2, True)"):
        extractor = extract(
            program(
                'wp = cq.Workplane("XY")',
                f"guide = wp.{call}",
                "live = wp.circle(3)",
                "result = live",
            )
        )
        assert [row["profile_id"] for row in extractor.ast.profiles] == ["op:000002:0"]


def test_02a_alias_is_not_an_operation() -> None:
    extractor = extract(
        program(
            'wp = cq.Workplane("XY")',
            "box = wp.box(1, 2, 3)",
            'top = box.faces(">Z")',
            "alias = top",
            "result = alias",
        )
    )
    assert [row["operation_id"] for row in extractor.ast.operations] == [
        "op:000000",
        "op:000001",
        "op:000002",
    ]
    aliases = extractor.ast.aliases
    assert [(row["alias_id"], row["order"], row["target_var"]) for row in aliases] == [
        ("alias:000003", 3, "top"),
        ("alias:000004", 4, "alias"),
    ]
    assert extractor.bindings["result"].selected_category == "face"
    # Aliases copy the current CadQuery workplane; only the constructor and the
    # CadQuery workplane method own a row ID, and the CadQuery selector copy is a
    # category, not an ID.
    assert extractor.bindings["result"].cadquery_workplane_id == "op:000000:0"


def test_02a_cadquery_workplane_frames() -> None:
    derived = extract(
        program(
            'wp = cq.Workplane("XY")',
            "up = wp.workplane(offset=2)",
            "result = up",
        )
    )
    rows = derived.ast.workplanes
    assert len(rows) == 2
    assert rows[1]["frame_status"] == "derived"
    assert rows[1]["named_plane"] == "xy"
    assert rows[1]["derived_from_workplane_id"] == "op:000000:0"
    assert rows[1]["origin"] == {"x": 0.0, "y": 0.0, "z": 2.0}

    face = extract(
        program(
            'wp = cq.Workplane("XY")',
            "box = wp.box(10, 20, 5)",
            'top = box.faces(">Z")',
            "plane = top.workplane()",
            "result = plane",
        )
    )
    face_rows = face.ast.workplanes
    assert face_rows[1]["workplane_kind"] == "face"
    assert face_rows[1]["frame_status"] == "unknown"
    assert face_rows[1]["source_selector_id"] == "sel:op:000002:0"


def test_02a_chained_call() -> None:
    with pytest.raises(AstRejection) as rejected:
        extract(program('result = cq.Workplane("XY").box(1, 2, 3)'))
    assert rejected.value.reason == "chained_call"


def test_02a_rejection_is_whole_program(tmp_path: Path) -> None:
    text = program(
        'wp = cq.Workplane("XY")',
        "for _ in range(3):",
        "    pass",
        "result = wp",
    )
    with pytest.raises(AstRejection) as rejected:
        extract(text)
    assert rejected.value.reason == "module_shape"

    tables = run_pipeline_stage(tmp_path, [text])
    assert set(tables) == {"ast_program.parquet"}
    assert len(tables["ast_program.parquet"]) == 1
    program_row = tables["ast_program.parquet"][0]
    assert program_row["ast_status"] == "failure"
    assert program_row["ast_json"] is None
    assert program_row["failure_kind"] == "module_shape"


def test_02a_no_execution(tmp_path: Path) -> None:
    canary = tmp_path / "canary.txt"
    canary.write_text("untouched")
    with pytest.raises(AstRejection) as rejected:
        extract(program('wp = cq.Workplane("XY")', 'result = open("canary.txt")'))
    assert rejected.value.reason == "unsupported_call"
    assert canary.read_text() == "untouched"


def test_02a_failure_precedence() -> None:
    cases = [
        (
            "syntax error before an unknown method",
            program('wp = cq.Workplane("XY")', "result = wp.magic("),
            "syntax",
        ),
        (
            "whole-module missing result before a statement failure",
            program('wp = cq.Workplane("XY")', "bad = wp.magic()", "tail = 1"),
            "missing_result",
        ),
        (
            "unknown method on an earlier line",
            program(
                'wp = cq.Workplane("XY")',
                "bad = wp.magic()",
                'bad = cq.Workplane("XY")',
                "result = bad",
            ),
            "unknown_method",
        ),
        (
            "duplicate target on an earlier line",
            program(
                'wp = cq.Workplane("XY")',
                "box = wp.box(1, 2, 3)",
                "box = wp.box(4, 5, 6)",
                "bad = wp.magic()",
                "result = bad",
            ),
            "duplicate_target",
        ),
        (
            "duplicate target before an unknown method in one statement",
            program(
                'wp = cq.Workplane("XY")',
                "box = wp.box(1, 2, 3)",
                "box = wp.magic()",
                "result = box",
            ),
            "duplicate_target",
        ),
    ]
    for label, text, reason in cases:
        with pytest.raises(AstRejection) as rejected:
            extract(text)
        assert rejected.value.reason == reason, label


def test_02a_failure_record(tmp_path: Path) -> None:
    text = program('wp = cq.Workplane("XY")', "result = wp.magic()")
    first = tables_failure(tmp_path / "first", text)
    second = tables_failure(tmp_path / "second", text)
    assert first["reason_code"] == "unknown_method"
    assert first["disposition"] == "corpus_defect"
    assert first["failure_id"] == second["failure_id"]
    assert first["occurrence_count"] >= 1


def test_02a_unknown_method_is_not_a_partial_extraction(tmp_path: Path) -> None:
    text = program(
        'wp = cq.Workplane("XY")',
        "box = wp.box(1, 2, 3)",
        "bad = box.magic()",
        "result = bad",
    )
    tables = run_pipeline_stage(tmp_path, [text])
    program_row = tables["ast_program.parquet"][0]
    assert program_row["ast_status"] == "failure"
    assert program_row["ast_json"] is None
    assert program_row["failure_kind"] == "unknown_method"


@pytest.mark.parametrize(
    ("call", "reason"),
    [
        ("wp.box(1, 2)", "assignment_shape"),
        ("wp.box(1, 2, 3, True, True, True, 1)", "assignment_shape"),
        ("wp.box(1, 2, 3, frobnicate=1)", "assignment_shape"),
        ("wp.cutBlind()", "assignment_shape"),
        ('wp.faces(">Z", "tag", 1)', "assignment_shape"),
        ("wp.Edges()", "unsupported_call"),
        ("wp.slot(1, 2)", "unknown_method"),
        ("wp.wires()", "unsupported_call"),
        ("wp.filter(lambda e: e.Length() < 5)", "unsupported_call"),
    ],
)
def test_02a_signature_conformance(call: str, reason: str) -> None:
    with pytest.raises(AstRejection) as rejected:
        extract(program('wp = cq.Workplane("XY")', f"x = {call}", "result = x"))
    assert rejected.value.reason == reason


def tables_failure(directory: Path, text: str) -> dict[str, Any]:
    directory.mkdir(parents=True)
    run_pipeline_stage(directory, [text])
    failure_part = (
        directory / "out" / "parts" / f"shard-00-{IDENTITY}" / "failures.parquet"
    )
    return pq.read_table(failure_part).to_pylist()[0]


def test_02a_failure_part_lives_in_the_shard_part(tmp_path: Path) -> None:
    text = program('wp = cq.Workplane("XY")', "result = wp.magic()")
    run_pipeline_stage(tmp_path, [text])
    part = tmp_path / "out" / "parts" / f"shard-00-{IDENTITY}"
    assert (part / "ast_program.parquet").exists()
    assert (part / "failures.parquet").exists()
    assert not (tmp_path / "out" / "failures").exists()
    failures = pq.read_table(part / "failures.parquet").to_pylist()
    assert len(failures) == 1
    assert failures[0]["pipeline_stage"] == "02a_extract_cadquery_ast"
