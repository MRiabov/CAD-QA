"""02a AST value and expression projection.

The extractor stores an unevaluated typed expression tree for every operation,
CadQuery workplane, CadQuery profile, alias, and CadQuery selector. This module
owns the accepted expression forms and the narrow filter predicate; the
extractor owns program structure and bindings.
"""

from __future__ import annotations

import ast
from collections.abc import Callable
from typing import Any, NoReturn

from cadqa_dataset_generator.s02a_extract_cadquery_ast.signatures import (
    MODULE_ALIAS,
    Signature,
)

Reject = Callable[[str, str, int], NoReturn]


def call_name(call: ast.Call) -> str:
    if isinstance(call.func, ast.Name):
        return call.func.id
    if isinstance(call.func, ast.Attribute):
        return call.func.attr
    return ""


def span(ast_node: ast.expr | ast.stmt) -> dict[str, int]:
    return {
        "start_line": ast_node.lineno,
        "start_column": ast_node.col_offset,
        "end_line": getattr(ast_node, "end_lineno", ast_node.lineno) or ast_node.lineno,
        "end_column": getattr(ast_node, "end_col_offset", ast_node.col_offset)
        or ast_node.col_offset,
    }


def literal(ast_node: ast.AST | None) -> Any:
    if ast_node is None:
        return None
    try:
        return ast.literal_eval(ast_node)
    except (ValueError, SyntaxError):
        return None


def is_number(value: Any) -> bool:
    return isinstance(value, (int, float)) and not isinstance(value, bool)


def number(ast_node: ast.AST | None) -> float | None:
    value = literal(ast_node)
    if is_number(value):
        return float(value)
    return None


def vector(ast_node: ast.AST | None) -> dict[str, float] | None:
    """Return a literal three-element point, or None.

    Only literal and unary-literal coordinates are fixed at AST time; a point
    that needs evaluation stays in the operation arguments (`MC-77`).
    """

    value = literal(ast_node)
    if (
        isinstance(value, (list, tuple))
        and len(value) == 3
        and all(is_number(coordinate) for coordinate in value)
    ):
        return {
            "x": float(value[0]),
            "y": float(value[1]),
            "z": float(value[2]),
        }
    return None


def vector_expression(ast_node: ast.AST | None) -> dict[str, float] | None:
    """Return a fixed point from a literal or a `cq.Vector(...)` call."""

    fixed = vector(ast_node)
    if fixed is not None:
        return fixed
    if (
        isinstance(ast_node, ast.Call)
        and call_name(ast_node) == "Vector"
        and isinstance(ast_node.func, ast.Attribute)
        and isinstance(ast_node.func.value, ast.Name)
        and ast_node.func.value.id == MODULE_ALIAS
    ):
        coordinates = [literal(argument) for argument in ast_node.args]
        if len(coordinates) in (2, 3) and all(
            is_number(coordinate) for coordinate in coordinates
        ):
            return {
                "x": float(coordinates[0]),
                "y": float(coordinates[1]),
                "z": float(coordinates[2]) if len(coordinates) == 3 else 0.0,
            }
    return None


def _dotted_name(ast_node: ast.AST) -> str | None:
    """Return the dotted name of an attribute chain, or None."""

    parts: list[str] = []
    while isinstance(ast_node, ast.Attribute):
        parts.append(ast_node.attr)
        ast_node = ast_node.value
    if isinstance(ast_node, ast.Name):
        parts.append(ast_node.id)
        return ".".join(reversed(parts))
    return None


def _expression_document(expression_kind: str) -> dict[str, Any]:
    """Return an expression ast_node with every documented field present."""

    return {
        "expression_kind": expression_kind,
        "source_span": None,
        "literal_value": None,
        "name": None,
        "value_expression": None,
        "attribute": None,
        "subscript": None,
        "callee": None,
        "args": [],
        "kwargs": {},
        "elements": [],
        "entries": [],
        "operator": None,
        "operand": None,
        "lambda_parameter": None,
        "lambda_body": None,
    }


# The only nested calls the expression tree accepts; everything else rejects.
ALLOWED_NESTED_CALLS = frozenset(
    {
        "cq.Plane",
        "cq.Vector",
        "cq.Edge.makeLine",
        "cq.Edge.makeSpline",
        "cq.Edge.makeCircle",
        "cq.Wire.makePolygon",
        "cq.Wire.assembleEdges",
        "cq.NearestToPointSelector",
        "e.Length",
        "vals",
        "list",
    }
)


def literal_points(call: ast.Call, signature: Signature) -> list[dict[str, float]]:
    """Return a `pushPoints` literal point list, or none when it is not literal."""

    names = signature.required + signature.optional
    if "pntList" not in names:
        return []
    value = literal(argument(call, names, "pntList"))
    if not isinstance(value, (list, tuple)):
        return []
    points: list[dict[str, float]] = []
    for item in value:
        if not (
            isinstance(item, (list, tuple))
            and len(item) == 2
            and all(is_number(coordinate) for coordinate in item)
        ):
            return []
        points.append({"x": float(item[0]), "y": float(item[1])})
    return points


def expression(ast_node: ast.AST, line: int, reject: Reject) -> dict[str, Any]:
    """Project one unevaluated expression into the typed document tree."""

    if isinstance(ast_node, ast.Constant):
        value = ast_node.value
        if value is None or isinstance(value, (bool, int, float, str)):
            expression_row = _expression_document("literal")
            expression_row["literal_value"] = value
            expression_row["source_span"] = span(ast_node)
            return expression_row
        reject(
            "unsupported_expression",
            f"literal {type(value).__name__} is outside the expression subset",
            line,
        )
    if isinstance(ast_node, ast.Name):
        expression_row = _expression_document("name")
        expression_row["name"] = ast_node.id
        expression_row["source_span"] = span(ast_node)
        return expression_row
    if isinstance(ast_node, ast.Attribute):
        expression_row = _expression_document("attribute")
        expression_row["value_expression"] = expression(ast_node.value, line, reject)
        expression_row["attribute"] = ast_node.attr
        expression_row["source_span"] = span(ast_node)
        return expression_row
    if isinstance(ast_node, ast.Subscript):
        expression_row = _expression_document("subscript")
        expression_row["value_expression"] = expression(ast_node.value, line, reject)
        expression_row["subscript"] = expression(ast_node.slice, line, reject)
        expression_row["source_span"] = span(ast_node)
        return expression_row
    if isinstance(ast_node, ast.UnaryOp) and isinstance(
        ast_node.op, (ast.UAdd, ast.USub)
    ):
        expression_row = _expression_document("unary")
        expression_row["operator"] = (
            "neg" if isinstance(ast_node.op, ast.USub) else "pos"
        )
        expression_row["operand"] = expression(ast_node.operand, line, reject)
        expression_row["source_span"] = span(ast_node)
        return expression_row
    if isinstance(ast_node, ast.Call):
        dotted = _dotted_name(ast_node.func)
        if dotted not in ALLOWED_NESTED_CALLS:
            reject(
                "unsupported_expression",
                f"nested call {dotted or '?'}() is outside the expression subset",
                line,
            )
        if dotted == "list":
            if len(ast_node.args) != 1 or ast_node.keywords:
                reject(
                    "unsupported_expression",
                    "list() accepts exactly one positional argument",
                    line,
                )
            inner = ast_node.args[0]
            if not (isinstance(inner, ast.Call) and _dotted_name(inner.func) == "vals"):
                reject(
                    "unsupported_expression",
                    "list() is only accepted around vals()",
                    line,
                )
        if dotted in {"vals", "e.Length"} and (ast_node.args or ast_node.keywords):
            reject(
                "unsupported_expression",
                f"{dotted}() takes no arguments",
                line,
            )
        expression_row = _expression_document("call")
        expression_row["callee"] = expression(ast_node.func, line, reject)
        expression_row["args"] = [
            expression(argument, line, reject) for argument in ast_node.args
        ]
        expression_row["kwargs"] = {
            keyword.arg: expression(keyword.value, line, reject)
            for keyword in ast_node.keywords
            if keyword.arg is not None
        }
        expression_row["source_span"] = span(ast_node)
        return expression_row
    if isinstance(ast_node, ast.List):
        expression_row = _expression_document("list")
        expression_row["elements"] = [
            expression(element, line, reject) for element in ast_node.elts
        ]
        expression_row["source_span"] = span(ast_node)
        return expression_row
    if isinstance(ast_node, ast.Tuple):
        expression_row = _expression_document("tuple")
        expression_row["elements"] = [
            expression(element, line, reject) for element in ast_node.elts
        ]
        expression_row["source_span"] = span(ast_node)
        return expression_row
    if isinstance(ast_node, ast.Dict):
        if any(key is None for key in ast_node.keys):
            reject(
                "unsupported_expression",
                "a dict expansion is outside the expression subset",
                line,
            )
        expression_row = _expression_document("dict")
        entries = []
        for key, value in zip(ast_node.keys, ast_node.values):
            if key is None:
                reject(
                    "unsupported_expression",
                    "a dict expansion is outside the expression subset",
                    line,
                )
            entries.append(
                {
                    "key": expression(key, line, reject),
                    "value": expression(value, line, reject),
                }
            )
        expression_row["entries"] = entries
        expression_row["source_span"] = span(ast_node)
        return expression_row
    if isinstance(ast_node, ast.Lambda):
        reject(
            "unsupported_expression",
            "a lambda is only accepted as the filter predicate",
            line,
        )
    reject(
        "unsupported_expression",
        f"unsupported expression {type(ast_node).__name__}",
        line,
    )


def filter_predicate(ast_node: ast.AST, line: int, reject: Reject) -> dict[str, Any]:
    """Return the narrow `filter(lambda e: e.Length() < number)` predicate."""

    if not isinstance(ast_node, ast.Lambda):
        reject("unsupported_call", "filter() needs a lambda predicate", line)
    arguments = ast_node.args
    if (
        len(arguments.args) != 1
        or arguments.posonlyargs
        or arguments.vararg
        or arguments.kwonlyargs
        or arguments.kwarg
        or arguments.defaults
    ):
        reject(
            "unsupported_call",
            "the filter predicate takes exactly one parameter `e`",
            line,
        )
    if arguments.args[0].arg != "e":
        reject("unsupported_call", "the filter predicate parameter must be `e`", line)
    body = ast_node.body
    if (
        not isinstance(body, ast.Compare)
        or len(body.ops) != 1
        or not isinstance(body.ops[0], (ast.Lt, ast.LtE))
    ):
        reject(
            "unsupported_call",
            "the filter predicate is `e.Length() < threshold` or `<=`",
            line,
        )
    left = body.left
    if not (
        isinstance(left, ast.Call)
        and _dotted_name(left.func) == "e.Length"
        and not left.args
        and not left.keywords
    ):
        reject("unsupported_call", "the filter predicate compares e.Length()", line)
    threshold = number(body.comparators[0])
    if threshold is None:
        reject(
            "unsupported_call",
            "the filter threshold must be a numeric literal",
            line,
        )
    return {
        "attribute": "Length",
        "comparator": "lt" if isinstance(body.ops[0], ast.Lt) else "le",
        "threshold": threshold,
    }


def argument(call: ast.Call, names: tuple[str, ...], name: str) -> ast.AST | None:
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
