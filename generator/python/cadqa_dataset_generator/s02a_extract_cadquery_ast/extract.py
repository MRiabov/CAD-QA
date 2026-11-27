"""02a extract CadQuery AST — program structure without geometry.

The P0/P1 accepted subset is the flat CADEvolve-C program: one ``import
cadquery as cq``, top-level assignments, one CadQuery call per assignment, and
no control flow. A rejection is one failure record, never a partial result.

The closed allowlist and argument contract live in ``signatures``. The AST
document storage is settled (`EX-27`); expression-tree projection and the
`filter`/`transformed` methods remain the next `02a` depth item, so a call that
needs them is rejected rather than half-projected and the document carries empty
expression fields for now.
"""

from __future__ import annotations

import ast
import uuid
from dataclasses import dataclass, field, replace
from typing import Any, NoReturn

from cadqa_dataset_generator.canonicalization import (
    CANONICALIZATION_VERSION,
    canonical_json,
    sha256_canonical,
)
from cadqa_dataset_generator.s02a_extract_cadquery_ast.signatures import (
    CADQUERY_PROFILE_KINDS,
    CADQUERY_SELECTOR_CATEGORIES,
    DEFERRED_METHODS,
    MODULE_ALIAS,
    NAMED_PLANES,
    PATH_KINDS,
    SCOPE_EXCLUDED_METHODS,
    SIGNATURE_BY_CALL,
    Binding,
    BindingKind,
    Signature,
)

PIPELINE_STAGE = "02a_extract_cadquery_ast"
AST_SCHEMA_VERSION = "cadqa-ast-v2"
EXTRACTOR_VERSION = "2"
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
    program_row: dict[str, Any] | None = None
    operations: list[dict[str, Any]] = field(default_factory=list)
    aliases: list[dict[str, Any]] = field(default_factory=list)
    workplanes: list[dict[str, Any]] = field(default_factory=list)
    profiles: list[dict[str, Any]] = field(default_factory=list)
    paths: list[dict[str, Any]] = field(default_factory=list)
    selectors: list[dict[str, Any]] = field(default_factory=list)
    failure: dict[str, Any] | None = None

    def document(self) -> dict[str, list[dict[str, Any]]]:
        """Return the program's document members without the row identity.

        Expression fields are present with empty values until the expression
        projection lands; the document shape is the `cadqa-ast-v2` contract.
        """

        def clean(
            rows: list[dict[str, Any]], defaults: dict[str, Any]
        ) -> list[dict[str, Any]]:
            cleaned: list[dict[str, Any]] = []
            for row in rows:
                item = {
                    key: value
                    for key, value in row.items()
                    if key not in ("program_id", "program_sha256")
                }
                for key, default in defaults.items():
                    if key not in item:
                        item[key] = default() if callable(default) else default
                cleaned.append(item)
            return cleaned

        return {
            "operations": clean(
                self.operations,
                {"receiver": None, "args": list, "kwargs": dict},
            ),
            "aliases": clean(self.aliases, {"target_expression": None}),
            "workplanes": clean(self.workplanes, {"args": list}),
            "profiles": clean(self.profiles, {"dimensions": dict}),
            "paths": clean(self.paths, {"points": None, "segments": list}),
            "selectors": clean(self.selectors, {"filter_predicate": None}),
        }


def _span(ast_node: ast.expr | ast.stmt) -> dict[str, int]:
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


def _literal(ast_node: ast.AST | None) -> Any:
    if ast_node is None:
        return None
    try:
        return ast.literal_eval(ast_node)
    except (ValueError, SyntaxError):
        return None


def _is_number(value: Any) -> bool:
    return isinstance(value, (int, float)) and not isinstance(value, bool)


def _number(ast_node: ast.AST | None) -> float | None:
    value = _literal(ast_node)
    if _is_number(value):
        return float(value)
    return None


def _vector(ast_node: ast.AST | None) -> dict[str, float] | None:
    """Return a literal three-element point, or None.

    Only literal and unary-literal coordinates are fixed at AST time; a point
    that needs evaluation stays in the operation arguments (`MC-77`).
    """

    value = _literal(ast_node)
    if (
        isinstance(value, (list, tuple))
        and len(value) == 3
        and all(_is_number(coordinate) for coordinate in value)
    ):
        return {
            "x": float(value[0]),
            "y": float(value[1]),
            "z": float(value[2]),
        }
    return None


def _vector_expression(ast_node: ast.AST | None) -> dict[str, float] | None:
    """Return a fixed point from a literal or a `cq.Vector(...)` call."""

    literal = _vector(ast_node)
    if literal is not None:
        return literal
    if (
        isinstance(ast_node, ast.Call)
        and _call_name(ast_node) == "Vector"
        and isinstance(ast_node.func, ast.Attribute)
        and isinstance(ast_node.func.value, ast.Name)
        and ast_node.func.value.id == MODULE_ALIAS
    ):
        coordinates = [_literal(argument) for argument in ast_node.args]
        if len(coordinates) in (2, 3) and all(
            _is_number(coordinate) for coordinate in coordinates
        ):
            return {
                "x": float(coordinates[0]),
                "y": float(coordinates[1]),
                "z": float(coordinates[2]) if len(coordinates) == 3 else 0.0,
            }
    return None


class Extractor:
    """Extract the accepted CadQuery program subset into AST rows."""

    def __init__(
        self, program_id: str, program_sha256: str, normalization_version: str
    ):
        self.program_id = program_id
        self.program_sha256 = program_sha256
        self.normalization_version = normalization_version
        self.ast = ProgramAst(program_id, program_sha256, normalization_version)
        self.bindings: dict[str, Binding] = {MODULE_ALIAS: Binding(BindingKind.MODULE)}

    def reject(self, reason: str, detail: str, line: int | None = None) -> NoReturn:
        """Reject the program and never return: callers rely on the stop.

        ``NoReturn`` lets the checker narrow after every guard instead of
        treating the rejected branch as a path that falls through.
        """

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
        if alias.name != "cadquery" or alias.asname != MODULE_ALIAS:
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
        if target in self.bindings:
            self.reject(
                "duplicate_target", f"variable {target!r} is rebound", statement.lineno
            )
        operation_id = f"op:{order:06d}"
        value = statement.value
        if isinstance(value, ast.Name):
            target_binding = self._binding(value.id, statement)
            self._record_alias(statement, order, target, "name", value.id)
            self.bindings[target] = replace(target_binding)
            return
        if isinstance(value, ast.Subscript):
            root = self._subscript_root(value)
            target_binding = self.bindings.get(root) if root is not None else None
            self._record_alias(
                statement, order, target, "subscript", root if target_binding else None
            )
            self.bindings[target] = (
                replace(target_binding)
                if target_binding is not None
                else Binding(BindingKind.NONE)
            )
            return
        if not isinstance(value, ast.Call):
            self.reject(
                "unsupported_expression",
                f"unsupported assignment expression {type(value).__name__}",
                statement.lineno,
            )
        self._validate_call_shape(value, statement)
        if isinstance(value.func, ast.Attribute) and isinstance(
            value.func.value, (ast.Call, ast.Subscript)
        ):
            self.reject(
                "chained_call",
                "chained CadQuery calls are not accepted at P0",
                statement.lineno,
            )
        qualifier, method, receiver_name = self._resolve_callee(value, statement)
        if qualifier is None and receiver_name is None and method != "list":
            self.reject(
                "unsupported_call",
                f"the plain-name call {method}() is outside the accepted subset",
                statement.lineno,
            )
        if qualifier is None and method in SCOPE_EXCLUDED_METHODS:
            self.reject(
                "unsupported_call",
                f"{method}() is outside the P0 CadQuery selector scope",
                statement.lineno,
            )
        if qualifier is None and method in DEFERRED_METHODS:
            self.reject(
                "unsupported_call",
                f"{method}() is allowlisted; its expression projection is not "
                "implemented yet",
                statement.lineno,
            )
        signature = SIGNATURE_BY_CALL.get((qualifier, method))
        if signature is None:
            self.reject(
                "unknown_method",
                f"{method!r} is not a CadQuery method in the allowlist",
                statement.lineno,
            )
        self._validate_arguments(value, signature, statement)
        receiver_binding: Binding | None = None
        if signature.receivers and qualifier is None:
            receiver_binding = self._binding(receiver_name or "", statement)
            if receiver_binding.binding_kind not in signature.receivers:
                self.reject(
                    "unsupported_call",
                    f"{method}() cannot run on a {receiver_binding.binding_kind} binding",
                    statement.lineno,
                )
        self._record_operation(
            statement,
            value,
            signature,
            operation_id,
            order,
            target,
            receiver_name,
            qualifier,
        )
        self._derive_records(
            statement,
            value,
            signature,
            operation_id,
            target,
            receiver_name,
            receiver_binding,
        )

    def _validate_call_shape(self, call: ast.Call, statement: ast.stmt) -> None:
        for argument in call.args:
            if isinstance(argument, ast.Starred):
                self.reject(
                    "assignment_shape",
                    "starred call arguments are not accepted",
                    statement.lineno,
                )
        for keyword in call.keywords:
            if keyword.arg is None:
                self.reject(
                    "assignment_shape",
                    "**kwargs is not accepted",
                    statement.lineno,
                )

    def _resolve_callee(
        self, call: ast.Call, statement: ast.stmt
    ) -> tuple[str | None, str, str | None]:
        """Return (qualifier, method, receiver name) for one top-level call.

        The qualifier is `cq` or `cq.<Class>` for a module constructor. The
        receiver name is set only for a method on a program binding.
        """

        callee = call.func
        if isinstance(callee, ast.Name):
            return None, callee.id, None
        if isinstance(callee, ast.Attribute):
            if isinstance(callee.value, ast.Name):
                if callee.value.id == MODULE_ALIAS:
                    return MODULE_ALIAS, callee.attr, None
                return None, callee.attr, callee.value.id
            if (
                isinstance(callee.value, ast.Attribute)
                and isinstance(callee.value.value, ast.Name)
                and callee.value.value.id == MODULE_ALIAS
            ):
                return f"{MODULE_ALIAS}.{callee.value.attr}", callee.attr, None
        self.reject(
            "unsupported_call",
            "the call target is not a name, an attribute, or a qualified constructor",
            statement.lineno,
        )

    def _validate_arguments(
        self, call: ast.Call, signature: Signature, statement: ast.stmt
    ) -> None:
        if signature.open_arguments:
            return
        names = signature.required + signature.optional
        maximum = len(names)
        if not signature.variadic and len(call.args) > maximum:
            self.reject(
                "assignment_shape",
                f"{signature.method}() takes at most {maximum} positional arguments",
                statement.lineno,
            )
        bound = set(names[: len(call.args)])
        for keyword in call.keywords:
            if keyword.arg is None:
                continue
            if keyword.arg not in names:
                self.reject(
                    "assignment_shape",
                    f"{signature.method}() has no argument {keyword.arg!r}",
                    statement.lineno,
                )
            if keyword.arg in bound:
                self.reject(
                    "assignment_shape",
                    f"{signature.method}() argument {keyword.arg!r} is given twice",
                    statement.lineno,
                )
            bound.add(keyword.arg)
        missing = [name for name in signature.required if name not in bound]
        if missing:
            self.reject(
                "assignment_shape",
                f"{signature.method}() is missing required argument(s) "
                f"{', '.join(missing)}",
                statement.lineno,
            )

    def _binding(self, name: str, statement: ast.stmt) -> Binding:
        binding = self.bindings.get(name)
        if binding is None:
            self.reject(
                "unresolved_name",
                f"{name!r} is not defined earlier",
                statement.lineno,
            )
        return binding

    @staticmethod
    def _subscript_root(subscript_expression: ast.Subscript) -> str | None:
        value: ast.AST = subscript_expression.value
        while isinstance(value, ast.Subscript):
            value = value.value
        while isinstance(value, ast.Attribute):
            value = value.value
        return value.id if isinstance(value, ast.Name) else None

    def _record_alias(
        self,
        statement: ast.Assign,
        order: int,
        target: str,
        alias_kind: str,
        target_var: str | None,
    ) -> None:
        self.ast.aliases.append(
            {
                "program_id": self.program_id,
                "program_sha256": self.program_sha256,
                "alias_id": f"alias:{order:06d}",
                "alias_kind": alias_kind,
                "order": order,
                "source_line": statement.lineno,
                "result_var": target,
                "target_var": target_var,
                "source_span": _span(statement),
            }
        )

    def _input_vars(self, call: ast.Call) -> list[str]:
        names: list[str] = []

        def add(expression: ast.AST) -> None:
            for child in ast.walk(expression):
                if (
                    isinstance(child, ast.Name)
                    and child.id != MODULE_ALIAS
                    and child.id in self.bindings
                    and child.id not in names
                ):
                    names.append(child.id)

        if isinstance(call.func, ast.Attribute):
            add(call.func.value)
        for argument in call.args:
            add(argument)
        for keyword in call.keywords:
            add(keyword.value)
        return names

    def _record_operation(
        self,
        statement: ast.Assign,
        call: ast.Call,
        signature: Signature,
        operation_id: str,
        order: int,
        target: str,
        receiver_name: str | None,
        qualifier: str | None,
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
                "method": _display_method(signature),
                "operation_kind": signature.operation_kind,
                "receiver_var": receiver_name,
                "input_vars": self._input_vars(call),
                "is_state_producing": signature.state_producing,
                "feature_kind": signature.feature_kind
                if signature.state_producing
                else None,
                "solid_kind": signature.solid_kind
                if signature.state_producing
                else None,
            }
        )

    def _derive_records(
        self,
        statement: ast.Assign,
        call: ast.Call,
        signature: Signature,
        operation_id: str,
        target: str,
        receiver_name: str | None,
        receiver_binding: Binding | None,
    ) -> None:
        if signature.qualifier == MODULE_ALIAS and signature.method == "Workplane":
            row = self._constructor_workplane(call, operation_id, statement)
            self.ast.workplanes.append(row)
            self.bindings[target] = Binding(
                BindingKind.CADQUERY_WORKPLANE,
                cadquery_workplane_id=row["workplane_id"],
                cadquery_workplane=row,
            )
            return
        if signature.method in {"workplane", "workplaneFromTagged"}:
            row = self._derive_workplane(
                call, operation_id, receiver_binding, signature.method, statement
            )
            self.ast.workplanes.append(row)
            self.bindings[target] = Binding(
                BindingKind.CADQUERY_WORKPLANE,
                cadquery_workplane_id=row["workplane_id"],
                cadquery_workplane=row,
            )
            return
        if signature.result == BindingKind.CADQUERY_WORKPLANE:
            binding = _inherit(receiver_binding)
        else:
            binding = Binding(signature.result)
        if signature.method in CADQUERY_PROFILE_KINDS:
            cadquery_profile_kind, is_closed = CADQUERY_PROFILE_KINDS[signature.method]
            self.ast.profiles.append(
                {
                    "program_id": self.program_id,
                    "program_sha256": self.program_sha256,
                    "profile_id": f"{operation_id}:0",
                    "operation_id": operation_id,
                    "profile_kind": cadquery_profile_kind,
                    "points": [],
                    "is_closed": is_closed,
                    "workplane_id": (
                        receiver_binding.cadquery_workplane_id
                        if receiver_binding
                        else None
                    ),
                    "source_span": _span(call),
                }
            )
        if signature.method in PATH_KINDS:
            path_kind, is_closed = PATH_KINDS[signature.method]
            self.ast.paths.append(
                {
                    "program_id": self.program_id,
                    "program_sha256": self.program_sha256,
                    "path_id": f"{operation_id}:0",
                    "operation_id": operation_id,
                    "path_kind": path_kind,
                    "is_closed": is_closed,
                    "workplane_id": (
                        receiver_binding.cadquery_workplane_id
                        if receiver_binding
                        else None
                    ),
                    "source_span": _span(call),
                }
            )
        if signature.method in CADQUERY_SELECTOR_CATEGORIES:
            cadquery_selector_id = f"sel:{operation_id}:0"
            self._record_cadquery_selector(
                call,
                operation_id,
                cadquery_selector_id,
                signature.method,
                receiver_name,
                statement,
            )
            binding.selected_category = CADQUERY_SELECTOR_CATEGORIES[signature.method]
            binding.cadquery_selector_id = cadquery_selector_id
        if signature.state_producing:
            binding.selected_category = None
            binding.cadquery_selector_id = None
        if signature.method == "tag":
            tag_node = _argument(call, ("name",), "name")
            if isinstance(tag_node, ast.Constant) and isinstance(tag_node.value, str):
                binding.tag = tag_node.value
        self.bindings[target] = binding

    def _record_cadquery_selector(
        self,
        call: ast.Call,
        operation_id: str,
        cadquery_selector_id: str,
        method: str,
        receiver_name: str | None,
        statement: ast.stmt,
    ) -> None:
        cadquery_selector_expression: str | None = None
        cadquery_selector_kind = "implicit"
        if call.args:
            argument = call.args[0]
            literal = _literal(argument)
            if isinstance(literal, str):
                cadquery_selector_expression = literal
                cadquery_selector_kind = "string"
            elif isinstance(argument, ast.Call) and _call_name(argument) == (
                "NearestToPointSelector"
            ):
                cadquery_selector_kind = "call"
            else:
                self.reject(
                    "unsupported_expression",
                    "a CadQuery selector is a string or cq.NearestToPointSelector",
                    statement.lineno,
                )
        self.ast.selectors.append(
            {
                "program_id": self.program_id,
                "program_sha256": self.program_sha256,
                "selector_id": cadquery_selector_id,
                "operation_id": operation_id,
                "selector_kind": cadquery_selector_kind,
                "selected_entity_category": CADQUERY_SELECTOR_CATEGORIES[method],
                "selector_expression": cadquery_selector_expression,
                "receiver_var": receiver_name or "",
                "source_span": _span(call),
            }
        )

    def _constructor_workplane(
        self, call: ast.Call, operation_id: str, statement: ast.stmt
    ) -> dict[str, Any]:
        in_plane = _argument(call, ("inPlane",), "inPlane")
        origin_node = _argument(call, ("inPlane", "origin"), "origin")
        if isinstance(in_plane, ast.Constant) and isinstance(in_plane.value, str):
            name = in_plane.value.upper()
            if name not in NAMED_PLANES:
                self.reject(
                    "unsupported_call",
                    f"{in_plane.value!r} is not a named CadQuery workplane",
                    statement.lineno,
                )
            origin, x_direction, normal = NAMED_PLANES[name]
            if origin_node is not None:
                explicit = _vector(origin_node)
                if explicit is None:
                    return self._cadquery_workplane_row(
                        operation_id,
                        "named",
                        name.lower(),
                        None,
                        _point(x_direction),
                        _point(normal),
                        "unknown",
                        None,
                        None,
                        None,
                        None,
                        call,
                    )
                origin = (explicit["x"], explicit["y"], explicit["z"])
            return self._cadquery_workplane_row(
                operation_id,
                "named",
                name.lower(),
                _point(origin),
                _point(x_direction),
                _point(normal),
                "explicit",
                None,
                None,
                None,
                None,
                call,
            )
        if isinstance(in_plane, ast.Call) and _call_name(in_plane) == "Plane":
            plane_origin = _vector_expression(
                _argument(in_plane, ("origin", "xDir", "normal"), "origin")
            )
            x_direction = _vector_expression(
                _argument(in_plane, ("origin", "xDir", "normal"), "xDir")
            )
            normal = _vector_expression(
                _argument(in_plane, ("origin", "xDir", "normal"), "normal")
            )
            explicit = (
                plane_origin is not None
                and x_direction is not None
                and normal is not None
            )
            return self._cadquery_workplane_row(
                operation_id,
                "custom",
                None,
                plane_origin,
                x_direction,
                normal,
                "explicit" if explicit else "unknown",
                None,
                None,
                None,
                None,
                call,
            )
        self.reject(
            "unsupported_call",
            "Workplane() needs a named plane or a cq.Plane(...) expression",
            statement.lineno,
        )

    def _derive_workplane(
        self,
        call: ast.Call,
        operation_id: str,
        receiver: Binding | None,
        method: str,
        statement: ast.stmt,
    ) -> dict[str, Any]:
        receiver_row = receiver.cadquery_workplane if receiver is not None else None
        derived_from = receiver.cadquery_workplane_id if receiver is not None else None
        if method == "workplaneFromTagged":
            tag_node = _argument(call, ("name",), "name")
            tag = (
                tag_node.value
                if isinstance(tag_node, ast.Constant)
                and isinstance(tag_node.value, str)
                else None
            )
            return self._cadquery_workplane_row(
                operation_id,
                "custom",
                None,
                None,
                None,
                None,
                "unknown",
                derived_from,
                None,
                None,
                tag,
                call,
            )
        if receiver is not None and receiver.selected_category is not None:
            return self._cadquery_workplane_row(
                operation_id,
                "face",
                None,
                None,
                None,
                None,
                "unknown",
                derived_from,
                receiver.cadquery_selector_id,
                None,
                None,
                call,
            )
        offset_node = _argument(
            call, ("offset", "invert", "centerOption", "origin"), "offset"
        )
        offset = _number(offset_node) if offset_node is not None else None
        cadquery_workplane_kind = (
            receiver_row.get("workplane_kind") if receiver_row else "custom"
        )
        named_plane = receiver_row.get("named_plane") if receiver_row else None
        if receiver_row is None or (offset_node is not None and offset is None):
            return self._cadquery_workplane_row(
                operation_id,
                str(cadquery_workplane_kind),
                named_plane if isinstance(named_plane, str) else None,
                None,
                None,
                None,
                "unknown",
                derived_from,
                None,
                None,
                None,
                call,
            )
        origin = receiver_row.get("origin")
        x_direction = receiver_row.get("x_direction")
        normal = receiver_row.get("normal")
        if origin is None or x_direction is None or normal is None:
            return self._cadquery_workplane_row(
                operation_id,
                str(cadquery_workplane_kind),
                named_plane if isinstance(named_plane, str) else None,
                None,
                x_direction if isinstance(x_direction, dict) else None,
                normal if isinstance(normal, dict) else None,
                "unknown",
                derived_from,
                None,
                offset,
                None,
                call,
            )
        applied = offset or 0.0
        derived_origin = {
            axis: float(origin[axis]) + applied * float(normal[axis])
            for axis in ("x", "y", "z")
        }
        return self._cadquery_workplane_row(
            operation_id,
            str(cadquery_workplane_kind),
            named_plane if isinstance(named_plane, str) else None,
            derived_origin,
            x_direction if isinstance(x_direction, dict) else None,
            normal if isinstance(normal, dict) else None,
            "derived",
            derived_from,
            None,
            offset,
            None,
            call,
        )

    def _cadquery_workplane_row(
        self,
        operation_id: str,
        cadquery_workplane_kind: str,
        named_plane: str | None,
        origin: dict[str, float] | None,
        x_direction: dict[str, float] | None,
        normal: dict[str, float] | None,
        frame_status: str,
        derived_from: str | None,
        upstream_cadquery_selector_id: str | None,
        offset: float | None,
        tag: str | None,
        call: ast.Call,
    ) -> dict[str, Any]:
        return {
            "program_id": self.program_id,
            "program_sha256": self.program_sha256,
            "workplane_id": f"{operation_id}:0",
            "operation_id": operation_id,
            "workplane_kind": cadquery_workplane_kind,
            "named_plane": named_plane,
            "origin": origin,
            "x_direction": x_direction,
            "normal": normal,
            "frame_status": frame_status,
            "derived_from_workplane_id": derived_from,
            "source_selector_id": upstream_cadquery_selector_id,
            "offset": offset,
            "tag": tag,
            "source_span": _span(call),
        }

    def _finalize(self) -> None:
        if "result" not in self.bindings:
            self.reject("missing_result", "the final assignment must be `result`")
        document = self.ast.document()
        program_row: dict[str, Any] = {
            "program_id": self.program_id,
            "program_sha256": self.program_sha256,
            "normalization_version": self.normalization_version,
            "extractor_version": EXTRACTOR_VERSION,
            "ast_schema_version": AST_SCHEMA_VERSION,
            "canonicalization_version": CANONICALIZATION_VERSION,
            "ast_status": "success",
            "import_alias": MODULE_ALIAS,
            "ast_extraction_result_sha256": None,
            "failure_kind": None,
            "failure_message": None,
            "failure_line": None,
            "ast_json": canonical_json(document),
        }
        material = {
            "program": {
                key: value
                for key, value in program_row.items()
                if key not in ("ast_json", "ast_extraction_result_sha256")
            },
            "document": document,
        }
        program_row["ast_extraction_result_sha256"] = sha256_canonical(material)
        self.ast.program_row = program_row


def _display_method(signature: Signature) -> str:
    if signature.qualifier in (None, MODULE_ALIAS):
        return signature.method
    return f"{signature.qualifier.removeprefix(MODULE_ALIAS + '.')}.{signature.method}"


def _point(coordinates: tuple[float, float, float]) -> dict[str, float]:
    return {"x": coordinates[0], "y": coordinates[1], "z": coordinates[2]}


def _argument(call: ast.Call, names: tuple[str, ...], name: str) -> ast.AST | None:
    """Return the expression bound to one named argument.

    `names` is the signature's ordered positional name list, so a positional
    argument binds to the same name the keyword form uses.
    """

    index = names.index(name)
    if index < len(call.args):
        return call.args[index]
    for keyword in call.keywords:
        if keyword.arg == name:
            return keyword.value
    return None


def _inherit(receiver: Binding | None) -> Binding:
    if receiver is None:
        return Binding(BindingKind.CADQUERY_WORKPLANE)
    return Binding(
        BindingKind.CADQUERY_WORKPLANE,
        cadquery_workplane_id=receiver.cadquery_workplane_id,
        cadquery_workplane=receiver.cadquery_workplane,
        selected_category=receiver.selected_category,
        cadquery_selector_id=receiver.cadquery_selector_id,
        tag=receiver.tag,
    )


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
