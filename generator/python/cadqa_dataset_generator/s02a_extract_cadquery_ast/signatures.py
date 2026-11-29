"""Closed 02a CadQuery allowlist and call signatures.

This table is the implementation of
``docs/dataset/implementation/pipeline/extraction/ast/algorithm/allowlist.md``
and ``method-signatures.md``. It carries classification, receiver binding, and
argument names only. Argument and receiver expressions are not projected yet;
that projection is the ``AstExpression`` work recorded as `MC-77`.
"""

from __future__ import annotations

from dataclasses import dataclass
from enum import StrEnum
from typing import Any, Unpack

from typing_extensions import TypedDict

# The CadQuery alias. It is the only module binding a program may use.
MODULE_ALIAS = "cq"


class BindingKind(StrEnum):
    """Binding kinds from the 02a pipeline contract."""

    MODULE = "module"
    CADQUERY_WORKPLANE = "cadquery_workplane"
    SHAPE = "shape"
    SHAPE_LIST = "shape_list"
    EDGE = "edge"
    WIRE = "wire"
    SCALAR = "scalar"
    LIST = "list"
    CADQUERY_WORKPLANE_LIST = "cadquery_workplane_list"
    NONE = "none"


# `SH` in the method-signature table: a shape binding created by `val`,
# `findSolid`, a shape constructor, or a shape-returning assembly call.
SHAPE_KINDS = frozenset({BindingKind.SHAPE, BindingKind.EDGE, BindingKind.WIRE})
CADQUERY_WORKPLANE_RECEIVER = frozenset({BindingKind.CADQUERY_WORKPLANE})
SHAPE_RECEIVER = frozenset({BindingKind.SHAPE})
EDGE_RECEIVER = frozenset({BindingKind.EDGE})
MODULE_RECEIVER = frozenset({BindingKind.MODULE})

# CadQuery selector methods the contract excludes by scope. They are real
# CadQuery methods, so the reason is `unsupported_call`, not `unknown_method`.
SCOPE_EXCLUDED_METHODS = frozenset({"wires", "solids"})

# Named CadQuery plane constants: (origin, x direction, normal).
NAMED_PLANES = {
    "XY": ((0.0, 0.0, 0.0), (1.0, 0.0, 0.0), (0.0, 0.0, 1.0)),
    "XZ": ((0.0, 0.0, 0.0), (1.0, 0.0, 0.0), (0.0, -1.0, 0.0)),
    "YZ": ((0.0, 0.0, 0.0), (0.0, 1.0, 0.0), (1.0, 0.0, 0.0)),
}

# CadQuery profile kind and closed flag per profile method.
CADQUERY_PROFILE_KINDS = {
    "circle": ("circle", True),
    "rect": ("rectangle", True),
    "ellipse": ("ellipse", True),
    "polygon": ("polygon", True),
    "slot2D": ("slot", True),
    "offset2D": ("other", True),
    "pushPoints": ("other", False),
}

# CadQuery path kind and closed flag per path method.
PATH_KINDS = {
    "moveTo": ("line", False),
    "lineTo": ("line", False),
    "hLine": ("line", False),
    "vLine": ("line", False),
    "threePointArc": ("arc", False),
    "polyline": ("polyline", False),
    "close": ("line", True),
    "line": ("line", False),
    "spline": ("spline", False),
    "splineApprox": ("spline", False),
    "wire": ("other", False),
    "makeLine": ("line", False),
    "makeSpline": ("spline", False),
    "makeCircle": ("arc", False),
    "makePolygon": ("polyline", False),
    "assembleEdges": ("other", False),
}

# CadQuery selector method to selected entity category.
CADQUERY_SELECTOR_CATEGORIES = {"faces": "face", "edges": "edge", "vertices": "vertex"}


@dataclass
class Binding:
    """One name introduced by a top-level assignment."""

    binding_kind: BindingKind
    cadquery_workplane_id: str | None = None
    cadquery_workplane: dict[str, Any] | None = None
    selected_category: str | None = None
    cadquery_selector_id: str | None = None
    tag: str | None = None
    # The CadQuery workplane constructor a binding descends from. Its pending
    # wire set is per context, not per frame, so a sketch run is keyed by it.
    ctx_id: str | None = None


class _SignatureOptions(TypedDict, total=False, closed=True):
    """The optional :class:`Signature` fields a table setter may pass.

    ``closed`` matters: Pyrefly only rejects a misspelled option name when the
    typed dict has no extra keys.
    """

    optional: tuple[str, ...]
    variadic: bool
    open_arguments: bool
    operation_kind: str
    result: BindingKind
    state_producing: bool
    feature_kind: str | None
    solid_kind: str | None


@dataclass(frozen=True)
class Signature:
    """One row of the closed 02a call contract."""

    qualifier: str | None
    method: str
    receivers: frozenset[BindingKind]
    required: tuple[str, ...] = ()
    optional: tuple[str, ...] = ()
    variadic: bool = False
    open_arguments: bool = False
    operation_kind: str = "modifier"
    result: BindingKind = BindingKind.CADQUERY_WORKPLANE
    state_producing: bool = False
    feature_kind: str | None = None
    solid_kind: str | None = None


def _method(method: str, *args: str, **kwargs: Unpack[_SignatureOptions]) -> Signature:
    return Signature(None, method, CADQUERY_WORKPLANE_RECEIVER, args, **kwargs)


def _constructor(
    qualifier: str, method: str, *args: str, **kwargs: Unpack[_SignatureOptions]
) -> Signature:
    return Signature(qualifier, method, MODULE_RECEIVER, args, **kwargs)


SIGNATURES: tuple[Signature, ...] = (
    # CadQuery workplane and shape constructors; the module Workplane constructor
    # has two accepted forms, so the extractor validates it.
    _constructor(
        "cq", "Workplane", "inPlane", optional=("origin",), operation_kind="workplane"
    ),
    _constructor(
        "cq.Edge",
        "makeLine",
        "v1",
        "v2",
        operation_kind="path",
        result=BindingKind.EDGE,
    ),
    _constructor(
        "cq.Edge",
        "makeSpline",
        "listOfVector",
        optional=("tangents", "periodic", "parameters", "scale", "tol"),
        operation_kind="path",
        result=BindingKind.EDGE,
    ),
    _constructor(
        "cq.Edge",
        "makeCircle",
        "radius",
        optional=("pnt", "dir", "angle1", "angle2", "orientation"),
        operation_kind="path",
        result=BindingKind.EDGE,
    ),
    _constructor(
        "cq.Wire",
        "makePolygon",
        "listOfVertices",
        optional=("forConstruction", "close"),
        operation_kind="path",
        result=BindingKind.WIRE,
    ),
    _constructor(
        "cq.Wire",
        "assembleEdges",
        "listOfEdges",
        operation_kind="path",
        result=BindingKind.WIRE,
    ),
    _constructor(
        "cq.Solid",
        "makeSphere",
        "radius",
        optional=(
            "pnt",
            "dir",
            "angleDegrees1",
            "angleDegrees2",
            "angleDegrees3",
        ),
        operation_kind="solid",
        result=BindingKind.SHAPE,
        state_producing=True,
        feature_kind="add_material",
        solid_kind="primitive",
    ),
    # `fuse` and the CadQuery workplane methods below.
    Signature(
        "cq.Solid",
        "fuse",
        MODULE_RECEIVER,
        required=("self",),
        optional=("glue", "tol"),
        variadic=True,
        operation_kind="assembly",
        result=BindingKind.SHAPE,
        state_producing=True,
        feature_kind="add_material",
        solid_kind="assembly",
    ),
    Signature(
        "cq.Compound",
        "fuse",
        MODULE_RECEIVER,
        required=("self",),
        optional=("glue", "tol"),
        variadic=True,
        operation_kind="assembly",
        result=BindingKind.SHAPE,
        state_producing=True,
        feature_kind="add_material",
        solid_kind="assembly",
    ),
    _method(
        "workplane",
        optional=("offset", "invert", "centerOption", "origin"),
        operation_kind="workplane",
    ),
    _method("workplaneFromTagged", "name", operation_kind="workplane"),
    _method("transformed", optional=("rotate", "offset"), operation_kind="workplane"),
    _method("center", "x", "y", operation_kind="sketch"),
    _method(
        "translate",
        "vec",
        operation_kind="transform",
        state_producing=True,
        feature_kind="modify",
        solid_kind="transform",
    ),
    _method(
        "rotate",
        "axisStartPoint",
        "axisEndPoint",
        "angleDegrees",
        operation_kind="transform",
        state_producing=True,
        feature_kind="modify",
        solid_kind="transform",
    ),
    _method(
        "mirror",
        optional=("mirrorPlane", "basePointVector", "union"),
        operation_kind="transform",
        state_producing=True,
        feature_kind="modify",
        solid_kind="transform",
    ),
    _method("tag", "name", operation_kind="modifier"),
    _method("toPending", operation_kind="modifier"),
    # Sketch and path methods.
    _method("moveTo", optional=("x", "y"), operation_kind="path"),
    _method("lineTo", "x", "y", optional=("forConstruction",), operation_kind="path"),
    _method("hLine", "distance", optional=("forConstruction",), operation_kind="path"),
    _method("vLine", "distance", optional=("forConstruction",), operation_kind="path"),
    _method(
        "threePointArc",
        "point1",
        "point2",
        optional=("forConstruction",),
        operation_kind="path",
    ),
    _method(
        "polyline",
        "listOfXYTuple",
        optional=("forConstruction", "includeCurrent"),
        operation_kind="path",
    ),
    _method("close", operation_kind="path"),
    _method(
        "line", "xDist", "yDist", optional=("forConstruction",), operation_kind="path"
    ),
    _method(
        "spline",
        "listOfXYTuple",
        optional=(
            "tangents",
            "periodic",
            "parameters",
            "scale",
            "tol",
            "forConstruction",
            "includeCurrent",
            "makeWire",
        ),
        operation_kind="path",
    ),
    _method(
        "splineApprox",
        "points",
        optional=(
            "tol",
            "minDeg",
            "maxDeg",
            "smoothing",
            "forConstruction",
            "includeCurrent",
            "makeWire",
        ),
        operation_kind="path",
    ),
    _method("wire", optional=("forConstruction",), operation_kind="path"),
    _method("circle", "radius", optional=("forConstruction",), operation_kind="sketch"),
    _method(
        "rect",
        "xLen",
        "yLen",
        optional=("centered", "forConstruction"),
        operation_kind="sketch",
    ),
    _method(
        "ellipse",
        "x_radius",
        "y_radius",
        optional=("rotation_angle", "forConstruction"),
        operation_kind="sketch",
    ),
    _method(
        "polygon",
        "nSides",
        "diameter",
        optional=("forConstruction", "circumscribed"),
        operation_kind="sketch",
    ),
    _method(
        "slot2D", "length", "diameter", optional=("angle",), operation_kind="sketch"
    ),
    _method(
        "offset2D", "d", optional=("kind", "forConstruction"), operation_kind="sketch"
    ),
    _method("pushPoints", "pntList", operation_kind="sketch"),
    # Solid, boolean, and assembly methods.
    _method(
        "box",
        "length",
        "width",
        "height",
        optional=("centered", "combine", "clean"),
        operation_kind="solid",
        state_producing=True,
        feature_kind="add_material",
        solid_kind="primitive",
    ),
    _method(
        "cylinder",
        "height",
        "radius",
        optional=("direct", "angle", "centered", "combine", "clean"),
        operation_kind="solid",
        state_producing=True,
        feature_kind="add_material",
        solid_kind="primitive",
    ),
    _method(
        "sphere",
        "radius",
        optional=(
            "direct",
            "angle1",
            "angle2",
            "angle3",
            "centered",
            "combine",
            "clean",
        ),
        operation_kind="solid",
        state_producing=True,
        feature_kind="add_material",
        solid_kind="primitive",
    ),
    _method(
        "extrude",
        "until",
        optional=("combine", "clean", "both", "taper"),
        operation_kind="solid",
        state_producing=True,
        feature_kind="add_material",
        solid_kind="extrude",
    ),
    _method(
        "loft",
        optional=("ruled", "combine", "clean"),
        operation_kind="solid",
        state_producing=True,
        feature_kind="add_material",
        solid_kind="loft",
    ),
    _method(
        "sweep",
        "path",
        optional=(
            "multisection",
            "sweepAlongWires",
            "makeSolid",
            "isFrenet",
            "combine",
            "clean",
            "transition",
            "normal",
            "auxSpine",
        ),
        operation_kind="solid",
        state_producing=True,
        feature_kind="add_material",
        solid_kind="sweep",
    ),
    _method(
        "revolve",
        optional=("angleDegrees", "axisStart", "axisEnd", "combine", "clean"),
        operation_kind="solid",
        state_producing=True,
        feature_kind="add_material",
        solid_kind="revolve",
    ),
    _method(
        "twistExtrude",
        "distance",
        "angleDegrees",
        optional=("combine", "clean"),
        operation_kind="solid",
        state_producing=True,
        feature_kind="add_material",
        solid_kind="twist",
    ),
    _method(
        "text",
        "txt",
        "fontsize",
        "distance",
        optional=("combine", "clean", "font", "fontPath", "kind", "halign", "valign"),
        operation_kind="solid",
        state_producing=True,
        feature_kind="add_material",
        solid_kind="text",
    ),
    _method(
        "union",
        optional=("toUnion", "clean", "glue", "tol"),
        operation_kind="boolean",
        state_producing=True,
        feature_kind="add_material",
        solid_kind="boolean",
    ),
    _method(
        "cut",
        "toCut",
        optional=("clean", "tol"),
        operation_kind="boolean",
        state_producing=True,
        feature_kind="remove_material",
        solid_kind="boolean",
    ),
    _method(
        "intersect",
        "toIntersect",
        optional=("clean", "tol"),
        operation_kind="boolean",
        state_producing=True,
        feature_kind="modify",
        solid_kind="boolean",
    ),
    _method(
        "combine",
        optional=("clean", "glue", "tol"),
        operation_kind="assembly",
        state_producing=True,
        feature_kind="construction",
        solid_kind="assembly",
    ),
    _method(
        "newObject",
        "objlist",
        operation_kind="assembly",
        feature_kind="construction",
        solid_kind="assembly",
    ),
    _method(
        "add",
        "obj",
        operation_kind="assembly",
        feature_kind="add_material",
        solid_kind="assembly",
    ),
    _method(
        "cutBlind",
        "until",
        optional=("clean", "both", "taper"),
        operation_kind="modifier",
        state_producing=True,
        feature_kind="remove_material",
        solid_kind="modifier",
    ),
    _method(
        "cutThruAll",
        optional=("clean", "taper"),
        operation_kind="modifier",
        state_producing=True,
        feature_kind="remove_material",
        solid_kind="modifier",
    ),
    _method(
        "hole",
        "diameter",
        optional=("depth", "clean"),
        operation_kind="modifier",
        state_producing=True,
        feature_kind="remove_material",
        solid_kind="modifier",
    ),
    _method(
        "cskHole",
        "diameter",
        "cskDiameter",
        "cskAngle",
        optional=("depth", "clean"),
        operation_kind="modifier",
        state_producing=True,
        feature_kind="remove_material",
        solid_kind="modifier",
    ),
    _method(
        "cboreHole",
        "diameter",
        "cboreDiameter",
        "cboreDepth",
        optional=("depth", "clean"),
        operation_kind="modifier",
        state_producing=True,
        feature_kind="remove_material",
        solid_kind="modifier",
    ),
    _method(
        "fillet",
        "radius",
        operation_kind="modifier",
        state_producing=True,
        feature_kind="modify",
        solid_kind="modifier",
    ),
    _method(
        "chamfer",
        "length",
        optional=("length2",),
        operation_kind="modifier",
        state_producing=True,
        feature_kind="modify",
        solid_kind="modifier",
    ),
    _method(
        "shell",
        "thickness",
        optional=("kind",),
        operation_kind="modifier",
        state_producing=True,
        feature_kind="modify",
        solid_kind="modifier",
    ),
    _method(
        "split",
        operation_kind="modifier",
        state_producing=True,
        feature_kind="modify",
        solid_kind="modifier",
        open_arguments=True,
    ),
    _method(
        "clean",
        operation_kind="modifier",
        state_producing=True,
        feature_kind="modify",
        solid_kind="modifier",
    ),
    _method(
        "rarray",
        "xSpacing",
        "ySpacing",
        "xCount",
        "yCount",
        optional=("center",),
        operation_kind="modifier",
        state_producing=True,
        feature_kind="modify",
        solid_kind="modifier",
    ),
    # Selectors and accessors.
    _method(
        "faces",
        optional=("selector", "tag"),
        operation_kind="cadquery_selector",
    ),
    _method(
        "edges",
        optional=("selector", "tag"),
        operation_kind="cadquery_selector",
    ),
    _method(
        "vertices",
        optional=("selector", "tag"),
        operation_kind="cadquery_selector",
    ),
    _method(
        "filter",
        "f",
        operation_kind="cadquery_selector",
    ),
    _method("val", operation_kind="accessor", result=BindingKind.SHAPE),
    _method("vals", operation_kind="accessor", result=BindingKind.SHAPE_LIST),
    _method(
        "all", operation_kind="accessor", result=BindingKind.CADQUERY_WORKPLANE_LIST
    ),
    _method("first", operation_kind="accessor", result=BindingKind.CADQUERY_WORKPLANE),
    _method(
        "findSolid",
        optional=("searchStack", "searchParents"),
        operation_kind="accessor",
        result=BindingKind.SHAPE,
    ),
    Signature(
        None,
        "Edges",
        SHAPE_RECEIVER,
        operation_kind="accessor",
        result=BindingKind.SHAPE_LIST,
    ),
    Signature(
        None,
        "Solids",
        SHAPE_RECEIVER,
        operation_kind="accessor",
        result=BindingKind.SHAPE_LIST,
    ),
    Signature(
        None,
        "Length",
        EDGE_RECEIVER,
        operation_kind="accessor",
        result=BindingKind.SCALAR,
    ),
    Signature(
        None,
        "list",
        frozenset(),
        required=("vals",),
        operation_kind="accessor",
        result=BindingKind.LIST,
    ),
)

SIGNATURE_BY_CALL = {(row.qualifier, row.method): row for row in SIGNATURES}
