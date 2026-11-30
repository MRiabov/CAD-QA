"""Reproduce the first-release review findings against one release table.

The review record is ``plans/nov/29/first-dataset-bugs-review.md``. Each
finding there names a number that a person can check without trusting the
review: a count of rows, a ratio, or a geometry claim. This script recomputes
those numbers from the release table, and for the three findings whose claim is
about geometry it re-executes one CadQuery program and prints what it measured.

Subcommands::

    # the table-level findings, one block per finding
    uv run python tools/manual-verification/check_release_findings.py census \
        --release runs/manual_verification/w5-plan-full-pool/runs/run0007/release/current

    # B7: is the region centroid the removed material, the tool body, or neither?
    uv run python tools/manual-verification/check_release_findings.py region \
        --release <dir> --task cadqatask:0274c3f5...

    # B9: how many faces pass the facing predicate exactly and inside a 1° margin
    uv run python tools/manual-verification/check_release_findings.py facing \
        --release <dir> --task cadqatask:06f8bbe4...

    # B6: what does the program that shipped a zero answer actually build
    uv run python tools/manual-verification/check_release_findings.py program \
        --release <dir> --task cadqatask:89253be4...

The tool prints every input it used. It is read-only and writes nothing. It is a
manual-verification devtool; the generator never imports it.
"""

from __future__ import annotations

import argparse
import collections
import math
import re
import statistics
import sys
from decimal import Decimal
from enum import StrEnum
from pathlib import Path
from typing import Any

import pyarrow.parquet as pq
from pydantic import BaseModel, ConfigDict, Field

sys.path.insert(0, str(Path(__file__).parent))

from task_release import program_text

TOLERANCE_RELATIVE_LIMIT = Decimal("0.01")
OPTION_LIMIT = 500
SIGNIFICANT_FIGURES = 4
EXACT_DOT = 1.0 - 1e-9
DIRECTION_MARGIN_DEGREES = 1.0
COUNT_CLUE_RE = re.compile(
    r"\b(?:face|edge|vertex) count\b[^.\n]{0,80}"
    r"\b(?:greater than|less than|at least|at most|between|equal to)\b",
    re.IGNORECASE,
)


class Point3D(BaseModel):
    model_config = ConfigDict(extra="ignore")

    x: float
    y: float
    z: float


class BoundingBox(BaseModel):
    model_config = ConfigDict(extra="ignore")

    min: Point3D
    max: Point3D


class GoldAnswer(BaseModel):
    model_config = ConfigDict(extra="ignore", populate_by_name=True)

    value_kind: str = Field(alias="kind", min_length=1)
    label: str | None = None
    number_text: str | None = None
    integer: int | None = None
    boolean: bool | None = None
    point: Point3D | None = None
    bounding_box: BoundingBox | None = None


class Tolerance(BaseModel):
    model_config = ConfigDict(extra="ignore")

    value_text: str | None = None


class Choice(BaseModel):
    model_config = ConfigDict(extra="ignore")

    label: str = Field(min_length=1)
    candidate: str


class ReleaseTask(BaseModel):
    model_config = ConfigDict(extra="ignore")

    task_id: str = Field(min_length=1)
    split: str = Field(min_length=1)
    subset: str = Field(min_length=1)
    prompt: str = Field(min_length=1)
    program_id: str = Field(min_length=1)
    task_reasoning_step_count: int = Field(ge=0)
    target_category: str = Field(min_length=1)
    answer_format: str = Field(min_length=1)
    answer_meaning: str = Field(min_length=1)
    clue_types: list[str] = Field(default_factory=list)
    choices: list[Choice] = Field(default_factory=list)
    gold_answer: GoldAnswer
    tolerance: Tolerance | None = None
    answer_equivalent_count: int = Field(default=1, ge=0)
    evidence_nodes: list[str] = Field(default_factory=list)

    @classmethod
    def from_row(cls, row: dict[str, Any]) -> ReleaseTask:
        evidence = row.get("answer_evidence") or {}
        references = evidence.get("evidence_refs") or []
        nodes = [
            str(reference["node"]["node_id"])
            for reference in references
            if reference.get("kind") == "node" and reference.get("node")
        ]
        return cls(
            task_id=row["task_id"],
            split=row["split"],
            subset=row["subset"],
            prompt=row["prompt"],
            program_id=row["program_id"],
            task_reasoning_step_count=row["task_reasoning_step_count"],
            target_category=row["target_category"],
            answer_format=row["answer_format"],
            answer_meaning=row["answer_meaning"],
            clue_types=list(row.get("clue_types") or []),
            choices=list(row.get("choices") or []),
            gold_answer=row["gold_answer"],
            tolerance=row.get("tolerance"),
            answer_equivalent_count=int(evidence.get("answer_equivalent_count") or 1),
            evidence_nodes=nodes,
        )


class Status(StrEnum):
    CLEAR = "clear"
    OPEN = "open"


class Finding(BaseModel):
    identifier: str = Field(min_length=2)
    title: str = Field(min_length=1)
    status: Status
    detail: str
    examples: list[str] = Field(default_factory=list)


def release_table(path: Path) -> Path:
    return path / "release.parquet" if path.is_dir() else path


def load_tasks(path: Path) -> list[ReleaseTask]:
    rows = pq.read_table(release_table(path)).to_pylist()
    return [ReleaseTask.from_row(row) for row in rows]


def question(tasks: list[ReleaseTask], task_id: str) -> tuple[ReleaseTask, str]:
    for task in tasks:
        if task.task_id == task_id:
            return task, program_text(task.prompt)
    raise SystemExit(f"task {task_id} is not in the release")


def expected_tolerance(value: float) -> Decimal:
    """Half a unit in the last place four significant figures reach."""

    if value == 0:
        return Decimal(0)
    rounded = float(f"{value:.{SIGNIFICANT_FIGURES - 1}e}")
    exponent = math.floor(math.log10(abs(rounded)))
    return Decimal(f"0.5e{exponent - SIGNIFICANT_FIGURES + 1}")


def relative_tolerance(task: ReleaseTask) -> Decimal | None:
    answer = task.gold_answer.number_text
    shipped = task.tolerance.value_text if task.tolerance else None
    if not answer or not shipped:
        return None
    value = abs(Decimal(answer))
    if value == 0:
        return None
    return abs(Decimal(shipped)) / value


def scientific_notation(text: str) -> bool:
    return re.search(r"(?<![\w.])-?\d+(?:\.\d+)?[eE][+-]\d+", text) is not None


def census(tasks: list[ReleaseTask]) -> list[Finding]:
    findings = [
        option_findings(tasks),
        label_findings(tasks),
        tolerance_findings(tasks),
    ]
    findings.append(notation_findings(tasks))
    findings.append(article_findings(tasks))
    findings.append(degenerate_findings(tasks))
    findings.append(provenance_findings(tasks))
    findings.append(equivalence_findings(tasks))
    findings.append(mix_findings(tasks))
    findings.append(count_clue_findings(tasks))
    return findings


def option_findings(tasks: list[ReleaseTask]) -> Finding:
    options = [choice.candidate for task in tasks for choice in task.choices]
    if not options:
        return Finding(
            identifier="B1",
            title="choice option text",
            status=Status.CLEAR,
            detail="the release has no multiple-choice row",
        )
    per_row = [len(choice.candidate) for task in tasks for choice in task.choices]
    repeated = sum(
        1
        for task in tasks
        if any(
            choice.candidate.count("the edge whose")
            + choice.candidate.count("the face whose")
            + choice.candidate.count("the CadQuery profile whose")
            > 2
            for choice in task.choices
        )
    )
    over = sum(1 for size in per_row if size > OPTION_LIMIT)
    open_ = over > 0 or repeated > 0
    widest = sorted(
        tasks, key=lambda task: max((len(c.candidate) for c in task.choices), default=0)
    )
    return Finding(
        identifier="B1",
        title="a choice option is a conjunction of every distinguishing fact",
        status=Status.OPEN if open_ else Status.CLEAR,
        detail=(
            f"{len(options)} options over {len(tasks)} rows; option chars median "
            f"{statistics.median(per_row):.0f}, max {max(per_row)}; "
            f"{over} options exceed {OPTION_LIMIT} chars; {repeated} rows repeat "
            f"the target noun inside one option"
        ),
        examples=[task.task_id for task in widest[-2:]],
    )


def label_findings(tasks: list[ReleaseTask]) -> Finding:
    pools = [task for task in tasks if task.answer_format == "multiple_choice"]
    if not pools:
        return Finding(
            identifier="B2",
            title="correct-choice position",
            status=Status.CLEAR,
            detail="the release has no multiple-choice row",
        )
    by_size: dict[int, collections.Counter[int]] = collections.defaultdict(
        collections.Counter
    )
    for task in pools:
        labels = [choice.label for choice in task.choices]
        gold = task.gold_answer.label
        if gold is None or gold not in labels:
            continue
        by_size[len(labels)][labels.index(gold)] += 1
    worst = max(
        (
            (count / sum(counter.values()), size, index)
            for size, counter in by_size.items()
            for index, count in counter.items()
            if sum(counter.values()) >= 20
        ),
        default=(0.0, 0, 0),
    )
    uniform = 1.0 / worst[1] if worst[1] else 0.0
    open_ = worst[0] > max(0.25, 2.5 * uniform)
    table = "; ".join(
        f"{size}: "
        + ", ".join(f"{index}={count}" for index, count in sorted(counter.items()))
        for size, counter in sorted(by_size.items())
    )
    modes = collections.Counter(
        task.gold_answer.label for task in pools if task.gold_answer.label is not None
    )
    return Finding(
        identifier="B2",
        title="the correct choice is over-represented in one position",
        status=Status.OPEN if open_ else Status.CLEAR,
        detail=(
            f"{len(pools)} multiple-choice rows; gold labels {modes.most_common()}; "
            f"worst position share {worst[0]:.1%} of {worst[1]}-option pools "
            f"(index {worst[2]}, uniform {uniform:.1%}); index counts {table}"
        ),
        examples=[task.task_id for task in pools[:1]],
    )


def tolerance_findings(tasks: list[ReleaseTask]) -> Finding:
    loose: list[tuple[Decimal, ReleaseTask]] = []
    drifted: list[ReleaseTask] = []
    for task in tasks:
        ratio = relative_tolerance(task)
        if ratio is not None and ratio > TOLERANCE_RELATIVE_LIMIT:
            loose.append((ratio, task))
        answer = task.gold_answer.number_text
        shipped = task.tolerance.value_text if task.tolerance else None
        if answer and shipped:
            expected = expected_tolerance(float(answer))
            if Decimal(shipped) != expected:
                drifted.append(task)
    loose.sort(key=lambda item: item[0], reverse=True)
    worst = loose[0] if loose else (Decimal(0), None)
    open_ = bool(loose) or bool(drifted)
    return Finding(
        identifier="B3",
        title="grading tolerance exceeds the stated precision",
        status=Status.OPEN if open_ else Status.CLEAR,
        detail=(
            f"{len(loose)} rows above {TOLERANCE_RELATIVE_LIMIT:.0%} relative "
            f"tolerance (worst {worst[0]:.1%}); {len(drifted)} rows whose shipped "
            f"tolerance differs from half a unit at {SIGNIFICANT_FIGURES} "
            f"significant figures"
        ),
        examples=[task.task_id for _, task in loose[:2]],
    )


def notation_findings(tasks: list[ReleaseTask]) -> Finding:
    hits: list[tuple[ReleaseTask, str]] = []
    for task in tasks:
        tail = task.prompt.rsplit("```\n\n", 1)[-1]
        offender = next(
            (line.strip() for line in tail.splitlines() if scientific_notation(line)),
            None,
        )
        if (
            offender is None
            and task.gold_answer.number_text
            and scientific_notation(task.gold_answer.number_text)
        ):
            offender = f"number_text {task.gold_answer.number_text}"
        if offender is None:
            offender = next(
                (
                    f"choice {choice.label} {choice.candidate}"
                    for choice in task.choices
                    if scientific_notation(choice.candidate)
                ),
                None,
            )
        if offender is not None:
            hits.append((task, offender[:120]))
    return Finding(
        identifier="B4",
        title="scientific notation in prompt prose and answer text",
        status=Status.OPEN if hits else Status.CLEAR,
        detail=(
            f"{len(hits)} rows carry an exponent-form number in the prompt prose "
            f"or answer text"
        ),
        examples=[task.task_id for task, _ in hits[:2]]
        + [sample for _, sample in hits[:2]],
    )


def article_findings(tasks: list[ReleaseTask]) -> Finding:
    hits = [task for task in tasks if re.search(r"\ba edge\b", task.prompt)]
    return Finding(
        identifier="B5",
        title="indefinite article before a vowel-initial noun",
        status=Status.OPEN if hits else Status.CLEAR,
        detail=f"{len(hits)} rows contain 'a edge'",
        examples=[task.task_id for task in hits[:2]],
    )


def degenerate_findings(tasks: list[ReleaseTask]) -> Finding:
    hits = []
    for task in tasks:
        answer = task.gold_answer
        zero = answer.number_text is not None and float(answer.number_text) == 0
        flat = answer.bounding_box is not None and any(
            getattr(answer.bounding_box.min, axis)
            == getattr(answer.bounding_box.max, axis)
            for axis in ("x", "y", "z")
        )
        if zero or flat:
            hits.append(task)
    return Finding(
        identifier="B6",
        title="a degenerate shape is a task target",
        status=Status.OPEN if hits else Status.CLEAR,
        detail=f"{len(hits)} rows answer zero or a zero-extent box",
        examples=[task.task_id for task in hits],
    )


def provenance_findings(tasks: list[ReleaseTask]) -> Finding:
    hits = [task for task in tasks if "provenance" in task.clue_types]
    return Finding(
        identifier="B8",
        title="P1 provenance clue in a P0 release",
        status=Status.OPEN if hits else Status.CLEAR,
        detail=f"{len(hits)} rows carry a provenance clue",
        examples=[task.task_id for task in hits[:2]],
    )


def equivalence_findings(tasks: list[ReleaseTask]) -> Finding:
    sizes = sorted(task.answer_equivalent_count for task in tasks)
    over = [task for task in tasks if task.answer_equivalent_count >= 20]
    return Finding(
        identifier="B11",
        title="the answer-equivalent set is large",
        status=Status.CLEAR,
        detail=(
            f"median {sizes[len(sizes) // 2]}, 90th percentile "
            f"{sizes[int(len(sizes) * 0.9)]}, max {sizes[-1]}; "
            f"{len(over)} rows reach 20 entities"
        ),
        examples=[
            task.task_id
            for task in sorted(over, key=lambda t: -t.answer_equivalent_count)[:2]
        ],
    )


def count_clue_findings(tasks: list[ReleaseTask]) -> Finding:
    hits = []
    for task in tasks:
        tail = task.prompt.rsplit("```\n\n", 1)[-1]
        if COUNT_CLUE_RE.search(tail):
            hits.append(task)
    return Finding(
        identifier="B13",
        title="a count is stated as a task clue",
        status=Status.OPEN if hits else Status.CLEAR,
        detail=f"{len(hits)} prompts state a face, edge, or vertex count as a condition",
        examples=[task.task_id for task in hits[:2]],
    )


def mix_findings(tasks: list[ReleaseTask]) -> Finding:
    steps = collections.Counter(task.task_reasoning_step_count for task in tasks)
    total = len(tasks)
    warmup = sum(1 for task in tasks if task.subset == "warmup")
    shares = ", ".join(
        f"{step}={count / total:.1%}" for step, count in sorted(steps.items())
    )
    categories = dict(
        collections.Counter(task.target_category for task in tasks).most_common()
    )
    meanings = dict(
        collections.Counter(task.answer_meaning for task in tasks).most_common()
    )
    return Finding(
        identifier="B12",
        title="the release mix against the balance policy",
        status=Status.CLEAR,
        detail=(
            f"{total} tasks; step shares {shares}; warmup {warmup / total:.1%}; "
            f"target categories {categories}; answer meanings {meanings}"
        ),
    )


def print_census(tasks: list[ReleaseTask], release: Path) -> None:
    print(f"release: {release_table(release)}")
    print(f"tasks:   {len(tasks)}")
    for finding in census(tasks):
        print()
        print(f"{finding.identifier} [{finding.status}] {finding.title}")
        print(f"  {finding.detail}")
        for example in finding.examples:
            print(f"  -> {example}")


def program_namespace(text: str) -> dict[str, Any]:
    namespace: dict[str, Any] = {"__name__": "__release_review__"}
    exec(compile(text, "<release-program>", "exec"), namespace)  # noqa: S102 - reviewed input
    return namespace


def shape_of(namespace: dict[str, Any], name: str) -> Any | None:
    """The linear solid state a ``wpN`` name holds, or None for a bare frame."""

    value = namespace.get(name)
    if value is None:
        return None
    if hasattr(value, "val"):
        value = value.val()
    from OCP.TopoDS import TopoDS_Shape  # pyrefly: ignore[missing-module-attribute]

    wrapped = getattr(value, "wrapped", None)
    return value if isinstance(wrapped, TopoDS_Shape) else None


def solid_of(text: str) -> Any:
    namespace = program_namespace(text)
    result = namespace.get("result")
    return result.val() if hasattr(result, "val") else result


def volume_centroid(shape: Any) -> tuple[float, tuple[float, float, float]]:
    from OCP.BRepGProp import BRepGProp  # pyrefly: ignore[missing-module-attribute]
    from OCP.GProp import GProp_GProps  # pyrefly: ignore[missing-module-attribute]

    wrapped = shape.wrapped if hasattr(shape, "wrapped") else shape
    properties = GProp_GProps()
    BRepGProp.VolumeProperties_s(wrapped, properties)
    centre = properties.CentreOfMass()
    return properties.Mass(), (centre.X(), centre.Y(), centre.Z())


def close(
    first: tuple[float, float, float], second: tuple[float, float, float]
) -> bool:
    return all(
        abs(left - right) <= 1e-6 * max(1.0, abs(left), abs(right))
        for left, right in zip(first, second)
    )


def graph_entities(graph: Path, program_id: str) -> list[dict[str, Any]]:
    candidates = [graph / "nodes.parquet"] if (graph / "nodes.parquet").exists() else []
    candidates += sorted(graph.glob("*/nodes.parquet"))
    entities: list[dict[str, Any]] = []
    for part in candidates:
        entities += pq.read_table(
            part,
            columns=["node_id", "node_type", "local_id", "operation_id", "attributes"],
            filters=[("program_id", "=", program_id)],
        ).to_pylist()
    return entities


def statement_at(lines: list[str], program_line: int) -> str:
    collected: list[str] = []
    depth = 0
    for line in lines[program_line - 1 :]:
        collected.append(line)
        depth += line.count("(") - line.count(")")
        if depth <= 0:
            break
    return "\n".join(collected)


def region_probe(
    release: Path, task_id: str, graph: Path | None, program_line: int | None
) -> None:
    task, text = question(load_tasks(release), task_id)
    lines = text.splitlines()
    sign = ""
    if program_line is None:
        if graph is None:
            raise SystemExit("pass --graph or --source-line to locate the operation")
        entities = graph_entities(graph, task.program_id)
        by_id = {str(entity["node_id"]): entity for entity in entities}
        region = next(
            (
                by_id[entity_id]
                for entity_id in task.evidence_nodes
                if entity_id in by_id and by_id[entity_id]["node_type"] == "region"
            ),
            None,
        )
        if region is None:
            raise SystemExit("the target evidence carries no region node")
        sign = str((region["attributes"].get("region") or {}).get("region_sign") or "")
        operation_id = str(region["operation_id"])
        operation = next(
            (
                entity
                for entity in entities
                if entity["node_type"] == "operation"
                and str(entity["local_id"]).startswith(operation_id)
            ),
            None,
        )
        if operation is None:
            raise SystemExit(f"no operation node for {operation_id}")
        program_line = int(operation["attributes"]["operation"]["source_line"])
    statement = statement_at(lines, program_line)
    match = re.match(r"\s*(wp\d+)\s*=\s*(wp\d+)\.(\w+)\(", statement)
    if match is None:
        raise SystemExit(
            f"line {program_line} is not a wpN = wpM.method( statement:{chr(10)}{statement}"
        )
    after_name, before_name, method = match.groups()
    namespace = program_namespace(text)
    before = shape_of(namespace, before_name)
    after = shape_of(namespace, after_name)
    if after is None:
        raise SystemExit(f"{after_name} holds no shape")
    created_volume, created_centre = volume_centroid(after)
    before_volume = volume_centroid(before)[0] if before is not None else 0.0
    print(f"task:      {task.task_id}")
    print(f"program:   {task.program_id}")
    print(
        f"target:    region ({sign or 'sign unread'}), {task.answer_meaning} ({task.answer_format})"
    )
    print(
        f"operation: line {program_line}, {before_name}.{method}(...) -> {after_name}"
    )
    print(
        f"  body the operation creates, {after_name}: volume {created_volume:.6g} at "
        f"({created_centre[0]:.6g}, {created_centre[1]:.6g}, {created_centre[2]:.6g})"
    )
    print(f"  previous state, {before_name}: volume {before_volume:.6g}")
    delta_centre = None
    if before is not None and before_volume > 0 and method == "cut":
        delta_centre = volume_centroid(before.cut(after))[1]
        print(f"  material the cut removes: {delta_centre}")
    elif before is not None and before_volume > 0:
        delta_centre = volume_centroid(after.cut(before))[1]
        print(
            f"  material the operation adds beyond the previous state: {delta_centre}"
        )
    else:
        print("  no material delta: the previous state is not a body")
    gold = task.gold_answer.point
    if gold is None:
        return
    wanted = (gold.x, gold.y, gold.z)
    print(f"  gold centroid: ({wanted[0]:.6g}, {wanted[1]:.6g}, {wanted[2]:.6g})")
    matched = [
        name
        for name, centre in (
            ("the body the operation creates", created_centre),
            ("the material delta", delta_centre),
        )
        if centre is not None and close(centre, wanted)
    ]
    print(
        f"  verdict: the gold answer is {matched[0] if matched else 'neither candidate'}"
    )


def outward_normal(face: Any) -> tuple[float, float, float]:
    from OCP.BRep import BRep_Tool  # pyrefly: ignore[missing-module-attribute]
    from OCP.BRepTools import BRepTools  # pyrefly: ignore[missing-module-attribute]
    from OCP.GeomLProp import GeomLProp_SLProps  # pyrefly: ignore[missing-module-attribute]
    from OCP.TopAbs import TopAbs_REVERSED  # pyrefly: ignore[missing-module-attribute]
    from OCP.TopoDS import TopoDS

    face = TopoDS.Face_s(face)
    low_u, high_u, low_v, high_v = BRepTools.UVBounds_s(face)
    properties = GeomLProp_SLProps(
        BRep_Tool.Surface_s(face), (low_u + high_u) / 2, (low_v + high_v) / 2, 1, 1e-9
    )
    normal = properties.Normal()
    sign = -1.0 if face.Orientation() == TopAbs_REVERSED else 1.0
    return (sign * normal.X(), sign * normal.Y(), sign * normal.Z())


def axis_vector(axis: str) -> tuple[float, float, float]:
    table = {
        "+x": (1, 0, 0),
        "-x": (-1, 0, 0),
        "+y": (0, 1, 0),
        "-y": (0, -1, 0),
        "+z": (0, 0, 1),
        "-z": (0, 0, -1),
    }
    return table[axis]


def facing_probe(release: Path, task_id: str, axis: str) -> None:
    task, text = question(load_tasks(release), task_id)
    solid = solid_of(text)
    faces = solid.Faces()
    direction = axis_vector(axis)
    rows = []
    for index, face in enumerate(faces):
        normal = outward_normal(face.wrapped)
        dot = sum(component * want for component, want in zip(normal, direction))
        dot = max(-1.0, min(1.0, dot))
        rows.append((math.degrees(math.acos(dot)), dot, index, face.Area()))
    rows.sort()
    exact = [row for row in rows if row[1] > EXACT_DOT]
    print(f"task:    {task.task_id}")
    print(f"program: {task.program_id}")
    print(f"axis:    facing {axis}")
    margins = (1e-4, 0.1, 1.0, 5.0)
    counts = ", ".join(
        f"{sum(1 for row in rows if row[0] <= margin):d} within {margin:g}°"
        for margin in margins
    )
    print(f"  faces: {len(faces)}; exact test (dot > 1 - 1e-9): {len(exact)}; {counts}")
    near = [row for row in rows if row[0] <= max(margins)]
    for angle, dot, index, area in near[:14] if near else rows[:4]:
        mark = "exact" if dot > EXACT_DOT else "near "
        print(
            f"  face {index:3d} area {area:10.4g} angle {angle:9.6f}° dot {dot:.12f}  {mark}"
        )


def program_probe(release: Path, task_id: str) -> None:
    task, text = question(load_tasks(release), task_id)
    solid = solid_of(text)
    volume, centre = volume_centroid(solid)
    from OCP.Bnd import Bnd_Box  # pyrefly: ignore[missing-module-attribute]
    from OCP.BRepBndLib import BRepBndLib  # pyrefly: ignore[missing-module-attribute]

    box = Bnd_Box()
    BRepBndLib.Add_s(solid.wrapped if hasattr(solid, "wrapped") else solid, box)
    low_x, low_y, low_z, high_x, high_y, high_z = box.Get()
    print(f"task:    {task.task_id}")
    print(f"program: {task.program_id}")
    print(f"meaning: {task.answer_meaning} on {task.target_category}")
    print(f"  gold:       {task.gold_answer.model_dump(exclude_none=True)}")
    print(f"  volume:     {volume:.6g}")
    print(f"  centroid:   ({centre[0]:.6g}, {centre[1]:.6g}, {centre[2]:.6g})")
    print(
        f"  bounding box: ({low_x:.6g}, {low_y:.6g}, {low_z:.6g}) "
        f"to ({high_x:.6g}, {high_y:.6g}, {high_z:.6g})"
    )
    print(f"  faces: {len(solid.Faces())}, edges: {len(solid.Edges())}")


def main() -> None:
    parser = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter
    )
    commands = parser.add_subparsers(dest="command", required=True)
    common = argparse.ArgumentParser(add_help=False)
    common.add_argument(
        "--release",
        type=Path,
        required=True,
        help="release directory or release.parquet",
    )

    commands.add_parser("census", parents=[common], help="the table-level findings")

    region = commands.add_parser(
        "region", parents=[common], help="B7: what the region centroid measures"
    )
    region.add_argument("--task", required=True)
    region.add_argument(
        "--graph", type=Path, help="one 02c part directory or a parts directory"
    )
    region.add_argument(
        "--source-line",
        dest="program_line",
        type=int,
        help="override the operation line",
    )

    facing = commands.add_parser(
        "facing", parents=[common], help="B9: the direction predicate's margin"
    )
    facing.add_argument("--task", required=True)
    facing.add_argument(
        "--axis",
        default="-y",
        choices=["+x", "-x", "+y", "-y", "+z", "-z"],
        help="write it as --axis=-y; a bare -y is read as an option",
    )

    program = commands.add_parser(
        "program", parents=[common], help="B6: what the program builds"
    )
    program.add_argument("--task", required=True)

    arguments = parser.parse_args()
    if arguments.command == "census":
        print_census(load_tasks(arguments.release), arguments.release)
    elif arguments.command == "region":
        region_probe(
            arguments.release, arguments.task, arguments.graph, arguments.program_line
        )
    elif arguments.command == "facing":
        facing_probe(arguments.release, arguments.task, arguments.axis)
    else:
        program_probe(arguments.release, arguments.task)


if __name__ == "__main__":
    main()
