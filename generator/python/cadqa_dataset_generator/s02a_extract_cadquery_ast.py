"""02a extract CadQuery AST — program structure without geometry.

The P0/P1 accepted subset is the flat CADEvolve-C program: one ``import
cadquery as cq``, top-level assignments, one CadQuery call per assignment, and
no control flow. A rejection is one failure record, never a partial result.

The walking skeleton writes the columns 02c and 03b read. The full expression
tree projection, method-signature table, and selector filter predicates land
with the 02a depth work (P0-W3); see
``docs/dataset/implementation/pipeline/02a-extract-cadquery-ast.md``.
"""

from __future__ import annotations

import ast
import os
import shutil
import uuid
from collections.abc import Mapping
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

import pyarrow as pa
import pyarrow.parquet as pq

from cadqa_dataset_generator.canonicalization import (
    CANONICALIZATION_VERSION,
    canonical_json,
    sha256_canonical,
    shard_for,
)
from cadqa_dataset_generator.contracts import (
    S02aExtractCadqueryAstRequest,
    S02aExtractCadqueryAstResult,
)
from cadqa_dataset_generator.flush import FlushTracker
from cadqa_dataset_generator.parquet_writer import (
    PartWriter,
    replace_directory,
    table_from_rows,
    write_parquet_atomic,
)
from cadqa_dataset_generator.schemas import (
    AST_TABLES,
    FAILURE_RECORD,
)

PIPELINE_STAGE = "02a_extract_cadquery_ast"
AST_SCHEMA_VERSION = "cadqa-ast-v1"
EXTRACTOR_VERSION = "1"
FAILURE_NAMESPACE = uuid.uuid5(
    uuid.NAMESPACE_URL, "https://github.com/MRiabov/CAD-QA/failure-record"
)
REASON_DISPOSITION = {
    "syntax": "corpus_defect",
    "import": "by_design",
    "module_shape": "by_design",
    "assignment_shape": "by_design",
    "unsupported_expression": "by_design",
    "unsupported_call": "by_design",
    "chained_call": "by_design",
    "unknown_method": "corpus_defect",
    "unresolved_name": "corpus_defect",
    "duplicate_target": "by_design",
    "missing_result": "by_design",
    "invalid_id": "extractor_gap",
    "invalid_reference": "extractor_gap",
    "internal": "extractor_gap",
}

SKETCH_METHODS = {
    "moveTo",
    "moveToX",
    "moveToY",
    "lineTo",
    "line",
    "polyline",
    "close",
    "threePointArc",
    "radiusArc",
    "sagittaArc",
    "tangentArcPoint",
    "spline",
    "circle",
    "rect",
    "ellipse",
    "polygon",
    "slot",
    "offset2D",
    "push",
    "pop",
    "hLine",
    "vLine",
    "hLineTo",
    "vLineTo",
}
SOLID_METHODS = {
    "revolve",
    "extrude",
    "loft",
    "sweep",
    "twist",
    "text",
    "box",
    "cylinder",
    "sphere",
    "wedge",
}
BOOLEAN_METHODS = {"union", "cut", "intersect", "combine"}
TRANSFORM_METHODS = {"translate", "rotate", "mirror", "scale"}
MODIFIER_METHODS = {"fillet", "chamfer", "shell"}
CADQUERY_SELECTOR_METHODS = {"faces", "edges", "vertices"}
ACCESSOR_METHODS = {"vals", "val", "end", "all", "size", "first", "last", "item"}
FORBIDDEN_SELECTOR_METHODS = {"wires", "solids"}

SOLID_KINDS = {
    "revolve": "revolve",
    "extrude": "extrude",
    "loft": "loft",
    "sweep": "sweep",
    "twist": "twist",
    "text": "text",
    "box": "primitive",
    "cylinder": "primitive",
    "sphere": "primitive",
    "wedge": "primitive",
    "union": "boolean",
    "cut": "boolean",
    "intersect": "boolean",
    "combine": "boolean",
    "translate": "transform",
    "rotate": "transform",
    "mirror": "transform",
    "scale": "transform",
    "fillet": "modifier",
    "chamfer": "modifier",
    "shell": "modifier",
}

NAMED_PLANES = {
    "XY": ((0.0, 0.0, 0.0), (1.0, 0.0, 0.0), (0.0, 0.0, 1.0)),
    "XZ": ((0.0, 0.0, 0.0), (1.0, 0.0, 0.0), (0.0, -1.0, 0.0)),
    "YZ": ((0.0, 0.0, 0.0), (0.0, 1.0, 0.0), (1.0, 0.0, 0.0)),
}


class AstRejection(Exception):
    """A terminal 02a rejection."""

    def __init__(self, reason: str, detail: str, line: int | None = None) -> None:
        super().__init__(detail)
        self.reason = reason
        self.detail = detail
        self.line = line


@dataclass
class ProgramAst:
    program_id: str
    program_sha256: str
    normalization_version: str
    program_rows: list[dict[str, Any]] = field(default_factory=list)
    operations: list[dict[str, Any]] = field(default_factory=list)
    aliases: list[dict[str, Any]] = field(default_factory=list)
    workplanes: list[dict[str, Any]] = field(default_factory=list)
    profiles: list[dict[str, Any]] = field(default_factory=list)
    paths: list[dict[str, Any]] = field(default_factory=list)
    selectors: list[dict[str, Any]] = field(default_factory=list)
    failure: dict[str, Any] | None = None

    def hash_material(self) -> dict[str, Any]:
        return {
            "program": self.program_rows,
            "operations": self.operations,
            "aliases": self.aliases,
            "workplanes": self.workplanes,
            "profiles": self.profiles,
            "paths": self.paths,
            "selectors": self.selectors,
        }


def _span(ast_node: ast.AST) -> dict[str, int]:
    return {
        "start_line": ast_node.lineno,
        "start_column": ast_node.col_offset,
        "end_line": getattr(ast_node, "end_lineno", ast_node.lineno) or ast_node.lineno,
        "end_column": getattr(ast_node, "end_col_offset", ast_node.col_offset)
        or ast_node.col_offset,
    }


def _call_name(call: ast.Call) -> str:
    if isinstance(call.func, ast.Name):
        return call.func.id
    if isinstance(call.func, ast.Attribute):
        return call.func.attr
    return ""


def _callee_base(call: ast.Call) -> tuple[str, str | None]:
    """Return (method, receiver) for one top-level call."""

    function = call.func
    if isinstance(function, ast.Attribute):
        if isinstance(function.value, ast.Name):
            return function.attr, function.value.id
        return function.attr, None
    if isinstance(function, ast.Name):
        return function.id, None
    return "", None


def _literal(ast_node: ast.AST) -> Any:
    try:
        return ast.literal_eval(ast_node)
    except (ValueError, SyntaxError):
        return None


def _vector(ast_node: ast.AST) -> dict[str, float] | None:
    value = _literal(ast_node)
    if isinstance(value, (list, tuple)) and len(value) == 3:
        return {"x": float(value[0]), "y": float(value[1]), "z": float(value[2])}
    return None


def _point2(ast_node: ast.AST) -> dict[str, float] | None:
    value = _literal(ast_node)
    if isinstance(value, (list, tuple)) and len(value) == 2:
        return {"x": float(value[0]), "y": float(value[1])}
    return None


def _point_list(ast_node: ast.AST) -> list[dict[str, float]]:
    value = _literal(ast_node)
    if not isinstance(value, (list, tuple)):
        return []
    points: list[dict[str, float]] = []
    for item in value:
        point = _point2(item)
        if point is not None:
            points.append(point)
    return points


def _names_read(ast_node: ast.AST) -> list[str]:
    names: list[str] = []
    for child in ast.walk(ast_node):
        if isinstance(child, ast.Name) and child.id not in names:
            names.append(child.id)
    return names


def _call_cadquery_workplane(
    call: ast.Call,
    operation_id: str,
    order: int,
) -> dict[str, Any] | None:
    """Return an ast_workplanes row for a CadQuery Workplane() call."""

    first = call.args[0] if call.args else None
    if first is None or (
        isinstance(first, ast.Constant) and isinstance(first.value, str)
    ):
        name = first.value.upper() if isinstance(first, ast.Constant) else "XY"
        if name not in NAMED_PLANES:
            return None
        origin, x_direction, normal = NAMED_PLANES[name]
        return {
            "workplane_id": f"{operation_id}:0",
            "operation_id": operation_id,
            "workplane_kind": "named",
            "named_plane": name.lower(),
            "origin": {"x": origin[0], "y": origin[1], "z": origin[2]},
            "x_direction": {
                "x": x_direction[0],
                "y": x_direction[1],
                "z": x_direction[2],
            },
            "normal": {"x": normal[0], "y": normal[1], "z": normal[2]},
            "frame_status": "explicit",
            "derived_from_workplane_id": None,
            "source_selector_id": None,
            "offset": None,
            "tag": None,
            "source_span": _span(call),
        }
    # A custom cq.Plane(...) carries literal geometry.
    if isinstance(first, ast.Call) and _call_name(first) == "Plane":
        origin = _vector(first.args[0]) if first.args else None
        x_direction = None
        normal = None
        for keyword in first.keywords:
            if keyword.arg == "xDir":
                x_direction = _vector(keyword.value)
            elif keyword.arg == "normal":
                normal = _vector(keyword.value)
        if origin is None or normal is None:
            return None
        return {
            "workplane_id": f"{operation_id}:0",
            "operation_id": operation_id,
            "workplane_kind": "custom",
            "named_plane": None,
            "origin": origin,
            "x_direction": x_direction,
            "normal": normal,
            "frame_status": "explicit",
            "derived_from_workplane_id": None,
            "source_selector_id": None,
            "offset": None,
            "tag": None,
            "source_span": _span(call),
        }
    return None


class Extractor:
    def __init__(
        self, program_id: str, program_sha256: str, normalization_version: str
    ):
        self.program_id = program_id
        self.program_sha256 = program_sha256
        self.normalization_version = normalization_version
        self.ast = ProgramAst(program_id, program_sha256, normalization_version)
        self.defined: set[str] = {"cq"}
        self.cadquery_workplane_by_var: dict[str, str] = {}
        self.state_var: dict[str, str] = {}

    def reject(self, reason: str, detail: str, line: int | None = None) -> None:
        raise AstRejection(reason, detail, line)

    def extract(self, text: str) -> ProgramAst:
        try:
            module = ast.parse(text)
        except SyntaxError as exc:
            self.reject("syntax", str(exc)[:500], exc.lineno)
        self._validate_module(module)
        order = 0
        for statement in module.body:
            if isinstance(statement, (ast.Import, ast.ImportFrom)):
                continue
            self._assignment(statement, order)
            order += 1
        self._finalize()
        return self.ast

    def _validate_module(self, module: ast.Module) -> None:
        imports = [
            statement
            for statement in module.body
            if isinstance(statement, (ast.Import, ast.ImportFrom))
        ]
        if len(imports) != 1:
            self.reject("import", "program must import cadquery exactly once")
        imported = imports[0]
        if not isinstance(imported, ast.Import) or len(imported.names) != 1:
            self.reject("import", "the only import must be `import cadquery as cq`")
        alias = imported.names[0]
        if alias.name != "cadquery" or alias.asname != "cq":
            self.reject("import", "the only import must be `import cadquery as cq`")
        if not module.body:
            self.reject("missing_result", "program has no assignments")
        last = module.body[-1]
        if not isinstance(last, ast.Assign) or not (
            len(last.targets) == 1
            and isinstance(last.targets[0], ast.Name)
            and last.targets[0].id == "result"
        ):
            self.reject("missing_result", "the last assignment must be `result = ...`")

    def _assignment(self, statement: ast.stmt, order: int) -> None:
        if not isinstance(statement, ast.Assign):
            self.reject(
                "module_shape",
                f"unexpected statement {type(statement).__name__}",
                statement.lineno,
            )
        if len(statement.targets) != 1 or not isinstance(
            statement.targets[0], ast.Name
        ):
            self.reject(
                "assignment_shape",
                "each assignment must have one name target",
                statement.lineno,
            )
        target = statement.targets[0].id
        if target in self.defined:
            self.reject(
                "duplicate_target", f"variable {target!r} is rebound", statement.lineno
            )
        self.defined.add(target)
        operation_id = f"op:{order:06d}"
        value = statement.value
        if isinstance(value, ast.Name):
            if value.id not in self.defined:
                self.reject(
                    "unresolved_name",
                    f"{value.id!r} is not defined earlier",
                    statement.lineno,
                )
            self.ast.aliases.append(
                {
                    "program_id": self.program_id,
                    "program_sha256": self.program_sha256,
                    "alias_id": f"alias:{order:06d}",
                    "alias_kind": "name",
                    "order": order,
                    "source_line": statement.lineno,
                    "result_var": target,
                    "target_var": value.id,
                    "source_span": _span(statement),
                }
            )
            self._propagate(target, value.id)
            return
        if isinstance(value, ast.Subscript):
            self.ast.aliases.append(
                {
                    "program_id": self.program_id,
                    "program_sha256": self.program_sha256,
                    "alias_id": f"alias:{order:06d}",
                    "alias_kind": "subscript",
                    "order": order,
                    "source_line": statement.lineno,
                    "result_var": target,
                    "target_var": None,
                    "source_span": _span(statement),
                }
            )
            return
        if not isinstance(value, ast.Call):
            self.reject(
                "unsupported_expression",
                f"unsupported assignment expression {type(value).__name__}",
                statement.lineno,
            )
        if isinstance(value.func, ast.Attribute) and isinstance(
            value.func.value, ast.Call
        ):
            self.reject(
                "chained_call",
                "chained CadQuery calls are not accepted at P0",
                statement.lineno,
            )
        method, receiver = _callee_base(value)
        if method in FORBIDDEN_SELECTOR_METHODS:
            self.reject(
                "unsupported_call",
                f"{method}() is outside the P0 selector scope",
                statement.lineno,
            )
        if method == "Workplane":
            self._cadquery_workplane(statement, value, operation_id, order, target)
            return
        if receiver is None:
            self.reject(
                "unsupported_call", f"unsupported call {method!r}", statement.lineno
            )
        if receiver not in self.defined:
            self.reject(
                "unresolved_name",
                f"{receiver!r} is not defined earlier",
                statement.lineno,
            )
        if method in SKETCH_METHODS:
            self._sketch(
                statement, value, operation_id, order, target, receiver, method
            )
            return
        if (
            method in SOLID_METHODS
            or method in BOOLEAN_METHODS
            or method in TRANSFORM_METHODS
            or method in MODIFIER_METHODS
        ):
            self._solid(statement, value, operation_id, order, target, receiver, method)
            return
        if method in CADQUERY_SELECTOR_METHODS:
            self._cadquery_selector(
                statement, value, operation_id, order, target, receiver, method
            )
            return
        if method in ACCESSOR_METHODS:
            self._accessor(
                statement, value, operation_id, order, target, receiver, method
            )
            return
        self.reject(
            "unknown_method",
            f"{method!r} is not a CadQuery method in the allowlist",
            statement.lineno,
        )

    def _propagate(self, target: str, program_text: str) -> None:
        if program_text in self.state_var:
            self.state_var[target] = self.state_var[program_text]
        if program_text in self.cadquery_workplane_by_var:
            self.cadquery_workplane_by_var[target] = self.cadquery_workplane_by_var[
                program_text
            ]

    def _operation(
        self,
        statement: ast.Assign,
        call: ast.Call,
        operation_id: str,
        order: int,
        target: str,
        receiver: str | None,
        method: str,
        operation_kind: str,
        *,
        state_producing: bool,
        feature_kind: str | None = None,
        solid_kind: str | None = None,
    ) -> None:
        self.ast.operations.append(
            {
                "program_id": self.program_id,
                "program_sha256": self.program_sha256,
                "operation_id": operation_id,
                "order": order,
                "source_line": statement.lineno,
                "source_span": _span(call),
                "result_var": target,
                "method": method,
                "operation_kind": operation_kind,
                "receiver_var": receiver,
                "input_vars": _names_read(call),
                "is_state_producing": state_producing,
                "feature_kind": feature_kind,
                "solid_kind": solid_kind,
            }
        )

    def _cadquery_workplane(self, statement, call, operation_id, order, target) -> None:
        cadquery_workplane = _call_cadquery_workplane(call, operation_id, order)
        if cadquery_workplane is None:
            self.reject(
                "unsupported_expression",
                "Workplane() frame is not a literal",
                statement.lineno,
            )
        cadquery_workplane["program_id"] = self.program_id
        cadquery_workplane["program_sha256"] = self.program_sha256
        self.ast.workplanes.append(cadquery_workplane)
        self.cadquery_workplane_by_var[target] = cadquery_workplane["workplane_id"]
        self._operation(
            statement,
            call,
            operation_id,
            order,
            target,
            None,
            "Workplane",
            "cadquery_workplane",
            state_producing=False,
        )

    def _sketch(
        self, statement, call, operation_id, order, target, receiver, method
    ) -> None:
        self._operation(
            statement,
            call,
            operation_id,
            order,
            target,
            receiver,
            method,
            "sketch",
            state_producing=False,
        )
        cadquery_workplane_id = self.cadquery_workplane_by_var.get(receiver)
        if method in {"circle", "rect", "ellipse", "polygon", "slot"}:
            value_kind = {
                "circle": "circle",
                "rect": "rectangle",
                "ellipse": "ellipse",
                "polygon": "polygon",
                "slot": "slot",
            }[method]
            self.ast.profiles.append(
                {
                    "program_id": self.program_id,
                    "program_sha256": self.program_sha256,
                    "profile_id": f"{operation_id}:0",
                    "operation_id": operation_id,
                    "profile_kind": value_kind,
                    "points": [],
                    "is_closed": True,
                    "workplane_id": cadquery_workplane_id,
                    "source_span": _span(call),
                }
            )
        if method in {
            "lineTo",
            "polyline",
            "threePointArc",
            "spline",
            "close",
            "hLine",
            "vLine",
        }:
            path_kind = {
                "lineTo": "line",
                "polyline": "polyline",
                "threePointArc": "arc",
                "spline": "spline",
                "close": "polyline",
                "hLine": "line",
                "vLine": "line",
            }[method]
            self.ast.paths.append(
                {
                    "program_id": self.program_id,
                    "program_sha256": self.program_sha256,
                    "path_id": f"{operation_id}:0",
                    "operation_id": operation_id,
                    "path_kind": path_kind,
                    "is_closed": method == "close",
                    "workplane_id": cadquery_workplane_id,
                    "source_span": _span(call),
                }
            )
        if receiver in self.state_var:
            self.state_var[target] = self.state_var[receiver]

    def _solid(
        self, statement, call, operation_id, order, target, receiver, method
    ) -> None:
        feature_kind = "remove_material" if method == "cut" else "add_material"
        if (
            method in TRANSFORM_METHODS
            or method in MODIFIER_METHODS
            or method == "intersect"
        ):
            feature_kind = "modify"
        if method in MODIFIER_METHODS:
            operation_kind = "modifier"
        elif method in TRANSFORM_METHODS:
            operation_kind = "transform"
        elif method in BOOLEAN_METHODS:
            operation_kind = "boolean"
        else:
            operation_kind = "solid"
        self._operation(
            statement,
            call,
            operation_id,
            order,
            target,
            receiver,
            method,
            operation_kind,
            state_producing=True,
            feature_kind=feature_kind,
            solid_kind=SOLID_KINDS[method],
        )
        self.state_var[target] = operation_id
        if receiver in self.cadquery_workplane_by_var:
            self.cadquery_workplane_by_var[target] = self.cadquery_workplane_by_var[
                receiver
            ]

    def _cadquery_selector(
        self, statement, call, operation_id, order, target, receiver, method
    ) -> None:
        category = {"faces": "face", "edges": "edge", "vertices": "vertex"}[method]
        expression = None
        cadquery_selector_kind = "implicit"
        if call.args:
            argument = call.args[0]
            literal = _literal(argument)
            if isinstance(literal, str):
                expression = literal
                cadquery_selector_kind = "string"
            elif (
                isinstance(argument, ast.Call)
                and _call_name(argument) == "NearestToPointSelector"
            ):
                cadquery_selector_kind = "call"
        self.ast.selectors.append(
            {
                "program_id": self.program_id,
                "program_sha256": self.program_sha256,
                "selector_id": f"sel:{operation_id}:0",
                "operation_id": operation_id,
                "selector_kind": cadquery_selector_kind,
                "selected_entity_category": category,
                "selector_expression": expression,
                "receiver_var": receiver,
                "source_span": _span(call),
            }
        )
        self._operation(
            statement,
            call,
            operation_id,
            order,
            target,
            receiver,
            method,
            "cadquery_selector",
            state_producing=False,
        )
        if receiver in self.state_var:
            self.state_var[target] = self.state_var[receiver]

    def _accessor(
        self, statement, call, operation_id, order, target, receiver, method
    ) -> None:
        self._operation(
            statement,
            call,
            operation_id,
            order,
            target,
            receiver,
            method,
            "accessor",
            state_producing=False,
        )
        if receiver in self.state_var:
            self.state_var[target] = self.state_var[receiver]

    def _finalize(self) -> None:
        if "result" not in self.defined:
            self.reject("missing_result", "the final assignment must be `result`")
        program_row = {
            "program_id": self.program_id,
            "program_sha256": self.program_sha256,
            "normalization_version": self.normalization_version,
            "extractor_version": EXTRACTOR_VERSION,
            "ast_schema_version": AST_SCHEMA_VERSION,
            "canonicalization_version": CANONICALIZATION_VERSION,
            "ast_status": "success",
            "import_alias": "cq",
            "ast_extraction_result_sha256": None,
            "failure_kind": None,
            "failure_message": None,
            "failure_line": None,
        }
        material = self.ast.hash_material()
        material["program"] = [program_row]
        program_row["ast_extraction_result_sha256"] = sha256_canonical(material)
        self.ast.program_rows.append(program_row)


def failure_record(
    program_id: str,
    program_sha256: str,
    reason: str,
    detail: str,
    line: int | None,
) -> dict[str, Any]:
    key = {
        "input_sha256": program_sha256,
        "pipeline_stage": PIPELINE_STAGE,
        "program_id": program_id,
        "reason_code": reason,
        "task_id": None,
    }
    return {
        "failure_id": uuid.uuid5(FAILURE_NAMESPACE, canonical_json(key)),
        "pipeline_stage": PIPELINE_STAGE,
        "program_id": program_id,
        "task_id": None,
        "input_sha256": program_sha256,
        "reason_code": reason,
        "disposition": REASON_DISPOSITION[reason],
        "detail": detail[:500],
        "program_line": line,
        "program_span": None,
        "occurrence_count": 1,
    }


def run(request: S02aExtractCadqueryAstRequest) -> S02aExtractCadqueryAstResult:
    """Extract AST structure for the programs in the supplied normalized parts."""

    rows: list[dict[str, Any]] = []
    for path in request.normalized_part_paths:
        table = pq.read_table(
            path,
            columns=[
                "program_id",
                "program_sha256",
                "normalization_version",
                "canonical_text",
            ],
        )
        rows.extend(table.to_pylist())
    rows.sort(key=lambda row: row["program_sha256"])
    rows = [
        row
        for row in rows
        if shard_for(row["program_sha256"], request.shard_count) == request.shard_index
    ]

    ast_rows: dict[str, list[dict[str, Any]]] = {name: [] for name in AST_TABLES}
    failure_rows: list[dict[str, Any]] = []
    success_count = 0

    output = Path(request.output_directory)
    part_directory = (
        output
        / "parts"
        / f"shard-{request.shard_index:02d}-{request.artifact_identity_sha256}"
    )
    failure_part = (
        output
        / "failures"
        / f"shard-{request.shard_index:02d}-{request.artifact_identity_sha256}.parquet"
    )
    part_directory.parent.mkdir(parents=True, exist_ok=True)
    success_tracker = FlushTracker(request.flush_interval_ms, request.flush_rows)
    failure_tracker = FlushTracker(request.flush_interval_ms, request.flush_rows)

    writer = PartWriter()

    def write_part(complete: bool) -> None:
        if any(ast_rows.values()):
            tables = {
                name: table_from_rows(ast_rows.get(name, []), schema)
                for name, schema in AST_TABLES.items()
            }
            writer.submit(
                lambda: _write_tables(part_directory, tables, request, complete)
            )
        if failure_rows:
            table = table_from_rows(failure_rows, FAILURE_RECORD)
            metadata = {
                "cadqa.pipeline_stage": PIPELINE_STAGE,
                "cadqa.shard": f"{request.shard_index:02d}-of-{request.shard_count:02d}",
                "cadqa.artifact_identity_sha256": request.artifact_identity_sha256,
                "cadqa.schema_version": AST_SCHEMA_VERSION,
                "cadqa.generator_version": request.generator_version,
                "cadqa.complete": "true" if complete else "false",
            }
            writer.submit(lambda: write_parquet_atomic(failure_part, table, metadata))

    def flush_if_due() -> None:
        if success_tracker.due() or failure_tracker.due():
            write_part(False)
            success_tracker.reset()
            failure_tracker.reset()

    try:
        for row in rows:
            extractor = Extractor(
                row["program_id"],
                row["program_sha256"],
                row["normalization_version"],
            )
            try:
                result = extractor.extract(row["canonical_text"])
            except AstRejection as exc:
                rejected = ProgramAst(
                    row["program_id"],
                    row["program_sha256"],
                    row["normalization_version"],
                )
                rejected.program_rows.append(
                    {
                        "program_id": row["program_id"],
                        "program_sha256": row["program_sha256"],
                        "normalization_version": row["normalization_version"],
                        "extractor_version": EXTRACTOR_VERSION,
                        "ast_schema_version": AST_SCHEMA_VERSION,
                        "canonicalization_version": CANONICALIZATION_VERSION,
                        "ast_status": "failure",
                        "import_alias": None,
                        "ast_extraction_result_sha256": None,
                        "failure_kind": exc.reason,
                        "failure_message": exc.detail,
                        "failure_line": exc.line,
                    }
                )
                ast_rows["ast_program.parquet"].extend(rejected.program_rows)
                ast_rows["ast_failures.parquet"].append(
                    {
                        "program_id": row["program_id"],
                        "program_sha256": row["program_sha256"],
                        "failure_kind": exc.reason,
                        "message": exc.detail,
                        "source_line": exc.line,
                    }
                )
                failure_rows.append(
                    failure_record(
                        row["program_id"],
                        row["program_sha256"],
                        exc.reason,
                        exc.detail,
                        exc.line,
                    )
                )
                failure_tracker.add()
                flush_if_due()
                continue
            success_count += 1
            ast_rows["ast_program.parquet"].extend(result.program_rows)
            ast_rows["ast_operations.parquet"].extend(result.operations)
            ast_rows["ast_aliases.parquet"].extend(result.aliases)
            ast_rows["ast_workplanes.parquet"].extend(result.workplanes)
            ast_rows["ast_profiles.parquet"].extend(result.profiles)
            ast_rows["ast_paths.parquet"].extend(result.paths)
            ast_rows["ast_selectors.parquet"].extend(result.selectors)
            success_tracker.add()
            flush_if_due()

        write_part(True)
    finally:
        writer.close()
    part_path = str(part_directory) if any(ast_rows.values()) else ""
    failure_path = str(failure_part) if failure_rows else ""
    return S02aExtractCadqueryAstResult(
        ast_part_directory=part_path,
        failure_part_path=failure_path,
        success_count=success_count,
        failure_count=len(failure_rows),
        ast_schema_version=AST_SCHEMA_VERSION,
    )


def _write_tables(
    part_directory: Path,
    tables: Mapping[str, pa.Table],
    request: S02aExtractCadqueryAstRequest,
    complete: bool = True,
) -> None:
    part_directory.parent.mkdir(parents=True, exist_ok=True)
    temporary = part_directory.parent / f".{part_directory.name}.tmp-{uuid.uuid4().hex}"
    temporary.mkdir(parents=True, exist_ok=False)
    try:
        for file_name in AST_TABLES:
            write_parquet_atomic(
                temporary / file_name,
                tables[file_name],
                {
                    "cadqa.pipeline_stage": PIPELINE_STAGE,
                    "cadqa.shard": f"{request.shard_index:02d}-of-{request.shard_count:02d}",
                    "cadqa.artifact_identity_sha256": request.artifact_identity_sha256,
                    "cadqa.schema_version": AST_SCHEMA_VERSION,
                    "cadqa.generator_version": request.generator_version,
                    "cadqa.complete": "true" if complete else "false",
                },
            )
        descriptor = os.open(temporary, os.O_RDONLY)
        try:
            os.fsync(descriptor)
        finally:
            os.close(descriptor)
        replace_directory(temporary, part_directory)
    finally:
        if temporary.exists():
            shutil.rmtree(temporary, ignore_errors=True)
