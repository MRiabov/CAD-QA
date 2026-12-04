import { useEffect, useRef, useState } from "react";
import * as THREE from "three";
import { toCreasedNormals } from "three/addons/utils/BufferGeometryUtils.js";
import { ViewHelper } from "three/addons/helpers/ViewHelper.js";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";
import type { Color, ScenePayload } from "./types";
import { cssColor, useColorScheme } from "./theme";

const CREASE_ANGLE = Math.PI / 6;
//: Fallbacks for the neutral palette, used only when a served legend lacks the
//: body or edge row; the legend is the normal source.
const FALLBACK_BODY: Color = [0.68, 0.73, 0.8];
const FALLBACK_EDGE: Color = [0.12, 0.14, 0.18];
//: A multiple-choice option is task content, not part of the solution overlay:
//: a dark round badge with the option letter, anchored just above the entity.
const CHOICE_BADGE_COLOR = 0x2b3440;

//: Four fixed directional lights around the part: one key from the front
//: right, and softer fills from the other three quadrants, so no face depends
//: on a single light direction. The hemisphere light adds the top/bottom fill.
const PART_LIGHTS: ReadonlyArray<{ direction: [number, number, number]; intensity: number }> = [
  { direction: [1.0, 1.0, 1.2], intensity: 1.1 },
  { direction: [-1.0, 0.8, 0.9], intensity: 0.75 },
  { direction: [-0.6, -1.0, 0.8], intensity: 0.7 },
  { direction: [0.8, -0.8, 0.7], intensity: 0.6 },
];

//: The axes aid is a CAD-style floor grid: a grid on the XY plane under the
//: part, the X and Y axes through the origin on that floor, and the Z axis
//: rising from it. The grid step is a round number chosen so about this many
//: cells cover the scene, so a ten-millimetre part gets millimetre cells and a
//: large one gets tens of millimetres.
const AXIS_TARGET_TICKS = 10;
//: The light-mode defaults; the stylesheet's scene custom properties override
//: them, so the grid, axes, and background follow the OS light/dark scheme.
const AXIS_GRID_FALLBACK = "#aab3c2";
const AXIS_X_FALLBACK = "#b03a2e";
const AXIS_Y_FALLBACK = "#1e7a40";
const AXIS_Z_FALLBACK = "#23609b";
const SCENE_CLEAR_FALLBACK = "#f7f7f9";
const SCENE_HALO_FALLBACK = "rgba(255, 255, 255, 0.92)";
//: Labels are a constant screen size, like the clue sprites, so they stay
//: legible when the whole part is in view; their density drops when one grid
//: line is too narrow for a number to fit.
const AXIS_LABEL_WIDTH = 0.048;
const AXIS_LABEL_HEIGHT = 0.024;
const AXIS_LABEL_MIN_STEP_PX = 30;

interface ScenePalette {
  clear: string;
  halo: string;
  grid: THREE.Color;
  x: THREE.Color;
  y: THREE.Color;
  z: THREE.Color;
}

function readScenePalette(): ScenePalette {
  return {
    clear: cssColor("--scene-clear", SCENE_CLEAR_FALLBACK),
    halo: cssColor("--scene-halo", SCENE_HALO_FALLBACK),
    grid: new THREE.Color(cssColor("--scene-grid", AXIS_GRID_FALLBACK)),
    x: new THREE.Color(cssColor("--scene-axis-x", AXIS_X_FALLBACK)),
    y: new THREE.Color(cssColor("--scene-axis-y", AXIS_Y_FALLBACK)),
    z: new THREE.Color(cssColor("--scene-axis-z", AXIS_Z_FALLBACK)),
  };
}

function textSprite(
  text: string,
  color: THREE.Color,
  width: number,
  height: number,
  halo: string,
): { sprite: THREE.Sprite; material: THREE.Material; texture: THREE.Texture } | null {
  const canvas = document.createElement("canvas");
  canvas.width = 256;
  canvas.height = 128;
  const context = canvas.getContext("2d");
  if (context === null) return null;
  context.font = "bold 88px system-ui, sans-serif";
  context.textAlign = "center";
  context.textBaseline = "middle";
  // An outline in the scene background colour keeps a number readable where
  // the ruler crosses the solid, in either mode.
  context.lineWidth = 16;
  context.strokeStyle = halo;
  context.strokeText(text, 128, 70);
  context.fillStyle = `#${color.getHexString()}`;
  context.fillText(text, 128, 70);
  const texture = new THREE.CanvasTexture(canvas);
  const material = new THREE.SpriteMaterial({
    map: texture,
    transparent: true,
    depthTest: false,
    depthWrite: false,
    sizeAttenuation: false,
  });
  const sprite = new THREE.Sprite(material);
  sprite.scale.set(width, height, 1);
  // Anchor the bottom edge so the number sits just clear of its tick in screen
  // space at any zoom.
  sprite.center.set(0.5, 0);
  sprite.renderOrder = 5;
  return { sprite, material, texture };
}

//: A round badge with the option letter. It anchors at its bottom edge, a
//: little above the entity's centre, so it never covers the clue label there.
function choiceSprite(
  label: string,
): { sprite: THREE.Sprite; material: THREE.Material; texture: THREE.Texture } | null {
  const canvas = document.createElement("canvas");
  canvas.width = 128;
  canvas.height = 128;
  const context = canvas.getContext("2d");
  if (context === null) return null;
  context.fillStyle = `#${new THREE.Color(CHOICE_BADGE_COLOR).getHexString()}`;
  context.beginPath();
  context.arc(64, 64, 58, 0, Math.PI * 2);
  context.fill();
  context.strokeStyle = "rgba(255, 255, 255, 0.95)";
  context.lineWidth = 8;
  context.stroke();
  context.fillStyle = "#ffffff";
  context.font = "bold 72px system-ui, sans-serif";
  context.textAlign = "center";
  context.textBaseline = "middle";
  context.fillText(label, 64, 68);
  const texture = new THREE.CanvasTexture(canvas);
  const material = new THREE.SpriteMaterial({
    map: texture,
    transparent: true,
    depthTest: false,
    depthWrite: false,
    sizeAttenuation: false,
  });
  const sprite = new THREE.Sprite(material);
  sprite.scale.set(0.04, 0.04, 1);
  sprite.center.set(0.5, -0.6);
  sprite.renderOrder = 6;
  return { sprite, material, texture };
}

interface AxisLabel {
  sprite: THREE.Sprite;
  value: number;
  step: number;
}

//: A round tick step for a span: 1, 2, or 5 times a power of ten, sized so
//: about AXIS_TARGET_TICKS of them cover the span.
function niceStep(span: number): number {
  const raw = span / AXIS_TARGET_TICKS;
  if (!Number.isFinite(raw) || raw <= 0) return 1;
  const exponent = Math.floor(Math.log10(raw));
  const base = 10 ** exponent;
  const fraction = raw / base;
  const nice = fraction <= 1 ? 1 : fraction <= 2 ? 2 : fraction <= 5 ? 5 : 10;
  return nice * base;
}

//: Decimals to print for a step, so index * step does not show float noise.
function decimalsFor(step: number): number {
  return Math.max(0, Math.ceil(-Math.log10(step)) + 1);
}

//: A CAD-style floor grid on the XY plane under the part: grey grid lines, the
//: X and Y axes through the origin on that floor, and the Z axis rising from it.
//: The grid covers the model's footprint rounded out to whole cells, and the
//: numbers line the front and right edges. The floor is depth-tested, so the
//: solid covers it; the Z axis and the numbers stay visible. A view aid only,
//: never part of the served scene or its hash.
function buildCadAxes(
  bounds: THREE.Box3,
  extent: number,
  geometries: THREE.BufferGeometry[],
  materials: THREE.Material[],
  textures: THREE.Texture[],
  palette: ScenePalette,
): { group: THREE.Group; labels: AxisLabel[] } {
  const group = new THREE.Group();
  const labels: AxisLabel[] = [];

  const spanX = bounds.max.x - bounds.min.x;
  const spanY = bounds.max.y - bounds.min.y;
  const spanZ = bounds.max.z - bounds.min.z;
  const step = niceStep(Math.max(spanX, spanY, extent * 0.25));
  const zStep = niceStep(Math.max(spanZ, extent * 0.25));
  const floorZ = bounds.min.z - extent * 0.002;
  // The frame sits half a cell outside the footprint, so the origin axes stay
  // visible in the margin instead of hiding entirely under the body.
  const margin = step * 0.5;
  const xMin = bounds.min.x - margin;
  const xMax = bounds.max.x + margin;
  const yMin = bounds.min.y - margin;
  const yMax = bounds.max.y + margin;
  const labelOffset = step * 0.12;
  const xColor = palette.x;
  const yColor = palette.y;
  const zColor = palette.z;

  const addLine = (points: number[], color: THREE.Color, opacity: number, visible: boolean) => {
    const material = new THREE.LineBasicMaterial({
      color,
      transparent: true,
      opacity,
      depthTest: visible,
      depthWrite: false,
    });
    const geometry = new THREE.BufferGeometry();
    geometry.setAttribute("position", new THREE.Float32BufferAttribute(points, 3));
    materials.push(material);
    geometries.push(geometry);
    const lines = new THREE.LineSegments(geometry, material);
    if (!visible) lines.renderOrder = 4;
    group.add(lines);
  };

  const gridPositions: number[] = [];
  const firstX = Math.ceil(xMin / step - 1e-9);
  const lastX = Math.floor(xMax / step + 1e-9);
  const firstY = Math.ceil(yMin / step - 1e-9);
  const lastY = Math.floor(yMax / step + 1e-9);
  for (let index = firstX; index <= lastX; index += 1) {
    const x = index * step;
    gridPositions.push(x, yMin, floorZ, x, yMax, floorZ);
  }
  for (let index = firstY; index <= lastY; index += 1) {
    const y = index * step;
    gridPositions.push(xMin, y, floorZ, xMax, y, floorZ);
  }
  // A frame at the exact footprint, so the grid reads as a plot border.
  gridPositions.push(
    xMin,
    yMin,
    floorZ,
    xMax,
    yMin,
    floorZ,
    xMax,
    yMin,
    floorZ,
    xMax,
    yMax,
    floorZ,
    xMax,
    yMax,
    floorZ,
    xMin,
    yMax,
    floorZ,
    xMin,
    yMax,
    floorZ,
    xMin,
    yMin,
    floorZ,
  );
  addLine(gridPositions, palette.grid, 0.55, true);

  // The origin axes, when the origin falls inside the grid.
  if (yMin <= 0 && yMax >= 0) addLine([xMin, 0, floorZ, xMax, 0, floorZ], xColor, 0.9, true);
  if (xMin <= 0 && xMax >= 0) addLine([0, yMin, floorZ, 0, yMax, floorZ], yColor, 0.9, true);
  // The Z graduation stands on the far-left frame corner rather than through
  // the body, so the model area stays clear for review.
  const zTop = bounds.max.z + extent * 0.02;
  const zCornerX = xMax;
  const zCornerY = yMin;
  addLine([zCornerX, zCornerY, floorZ, zCornerX, zCornerY, zTop], zColor, 0.9, true);

  const addLabel = (
    value: number,
    position: THREE.Vector3,
    color: THREE.Color,
    stepValue: number,
    centerX: number,
    centerY: number,
  ) => {
    const label = textSprite(
      String(Number(value.toFixed(decimalsFor(stepValue)))),
      color,
      AXIS_LABEL_WIDTH,
      AXIS_LABEL_HEIGHT,
      palette.halo,
    );
    if (label === null) return;
    label.sprite.center.set(centerX, centerY);
    label.sprite.position.copy(position);
    materials.push(label.material);
    textures.push(label.texture);
    group.add(label.sprite);
    labels.push({ sprite: label.sprite, value, step: stepValue });
  };

  // Numbers line the front (max Y) and right (max X) edges, outside the part.
  for (let index = firstX; index <= lastX; index += 1) {
    const value = index * step;
    addLabel(value, new THREE.Vector3(value, yMax + labelOffset, floorZ), xColor, step, 0.5, 0.5);
  }
  for (let index = firstY; index <= lastY; index += 1) {
    const value = index * step;
    addLabel(value, new THREE.Vector3(xMax + labelOffset, value, floorZ), yColor, step, 0.5, 0.5);
  }

  const firstZ = Math.ceil(bounds.min.z / zStep - 1e-9);
  const lastZ = Math.floor(bounds.max.z / zStep + 1e-9);
  for (let index = firstZ; index <= lastZ; index += 1) {
    const value = index * zStep;
    addLabel(value, new THREE.Vector3(zCornerX, zCornerY, value), zColor, zStep, 1, 0.5);
  }

  const addLetter = (text: string, position: THREE.Vector3, color: THREE.Color) => {
    const label = textSprite(
      text,
      color,
      AXIS_LABEL_WIDTH * 1.6,
      AXIS_LABEL_HEIGHT * 1.6,
      palette.halo,
    );
    if (label === null) return;
    label.sprite.center.set(0.5, 0.5);
    label.sprite.position.copy(position);
    materials.push(label.material);
    textures.push(label.texture);
    group.add(label.sprite);
  };
  addLetter("Z", new THREE.Vector3(zCornerX, zCornerY, zTop + extent * 0.04), zColor);

  return { group, labels };
}

function newGhostPart(
  geometry: THREE.BufferGeometry,
  color: THREE.Color,
  triangles: boolean,
  materials: THREE.Material[],
): THREE.Mesh | THREE.LineSegments {
  if (triangles) {
    // The ghost is an x-ray cue, not a surface: an unlit material keeps the
    // highlight colour on a face whose normal points away from the lights,
    // where a shaded material renders almost black. The negative polygon
    // offset pulls the ghost just in front of its own coplanar face, so the
    // GreaterDepth test never draws the ghost over the entity itself; it still
    // passes where the face is occluded by the solid.
    const material = new THREE.MeshBasicMaterial({
      color,
      side: THREE.DoubleSide,
      transparent: true,
      opacity: 0.3,
      depthWrite: false,
      depthFunc: THREE.GreaterDepth,
      polygonOffset: true,
      polygonOffsetFactor: -1,
      polygonOffsetUnits: -1,
    });
    materials.push(material);
    const ghost = new THREE.Mesh(geometry, material);
    ghost.renderOrder = 2;
    ghost.visible = false;
    return ghost;
  }
  const material = new THREE.LineBasicMaterial({
    color,
    transparent: true,
    opacity: 0.9,
    depthWrite: false,
    depthFunc: THREE.GreaterDepth,
  });
  materials.push(material);
  const ghost = new THREE.LineSegments(geometry, material);
  ghost.renderOrder = 2;
  ghost.visible = false;
  return ghost;
}

interface PartHandle {
  ghost: THREE.Mesh | THREE.LineSegments | null;
  object: THREE.Mesh | THREE.LineSegments;
  material: THREE.MeshStandardMaterial | THREE.LineBasicMaterial;
  geometry: THREE.BufferGeometry;
  triangles: boolean;
  //: The colour the backend gave a highlighted part, or null for a neutral one.
  highlightColor: THREE.Color | null;
  neutralColor: THREE.Color;
  //: A marker stands in for an entity with no geometry (a vertex cross or a
  //: membership probe), so it is an answer cue, not part of the solid.
  marker: boolean;
}

export function SceneView({ scene }: { scene: ScenePayload | null }) {
  const container = useRef<HTMLDivElement | null>(null);
  const partHandles = useRef<PartHandle[] | null>(null);
  const labelSprites = useRef<THREE.Sprite[] | null>(null);
  const choiceSprites = useRef<THREE.Sprite[] | null>(null);
  const axesRuler = useRef<THREE.Group | null>(null);
  const renderScene = useRef<(() => void) | null>(null);
  const [xray, setXray] = useState(true);
  const [smooth, setSmooth] = useState(true);
  const [solution, setSolution] = useState(true);
  const [choices, setChoices] = useState(true);
  const [axes, setAxes] = useState(true);
  const choicesAvailable = scene !== null && scene.choices.length > 0;
  const scheme = useColorScheme();

  useEffect(() => {
    const element = container.current;
    if (!element || scene === null) return;

    const palette = readScenePalette();
    const renderer = new THREE.WebGLRenderer({ antialias: true });
    renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2));
    renderer.setClearColor(palette.clear, 1);
    renderer.autoClear = false;
    element.appendChild(renderer.domElement);

    const world = new THREE.Scene();
    world.background = new THREE.Color(palette.clear);
    const camera = new THREE.PerspectiveCamera(45, 1, 0.01, 100_000);
    camera.up.set(0, 0, 1);

    const bounds = new THREE.Box3(
      new THREE.Vector3(...scene.bounds_min),
      new THREE.Vector3(...scene.bounds_max),
    );
    const center = bounds.getCenter(new THREE.Vector3());
    const size = bounds.getSize(new THREE.Vector3());
    const extent = Math.max(size.x, size.y, size.z, 0.5);

    const controls = new OrbitControls(camera, renderer.domElement);
    controls.target.copy(center);
    controls.enableDamping = false;
    controls.screenSpacePanning = true;
    camera.position
      .copy(center)
      .add(new THREE.Vector3(1.3, 1.0, 1.1).normalize().multiplyScalar(extent * 2.4));
    camera.near = Math.max(extent / 1000, 0.01);
    camera.far = extent * 100;
    camera.updateProjectionMatrix();
    controls.update();

    world.add(new THREE.HemisphereLight(0xffffff, 0x778899, 1.2));
    // Four fixed lights around the part, not one headlight: every outward
    // normal sees at least one of them, and the overlapping soft fill keeps the
    // shading even when the reviewer orbits to the far side.
    const lightTarget = new THREE.Object3D();
    lightTarget.position.copy(center);
    world.add(lightTarget);
    for (const { direction, intensity } of PART_LIGHTS) {
      const light = new THREE.DirectionalLight(0xffffff, intensity);
      light.position
        .copy(center)
        .add(new THREE.Vector3(...direction).normalize().multiplyScalar(extent * 2));
      light.target = lightTarget;
      world.add(light);
    }

    // The legend always carries the body and edge rows, so the neutral scene
    // colour the solution toggle restores comes from the served payload rather
    // than a second copy of the palette in the frontend.
    const bodyEntry = scene.legend.find((entry) => entry.key === "body");
    const edgeEntry = scene.legend.find((entry) => entry.key === "edge");
    const neutralBody = new THREE.Color(...(bodyEntry?.color ?? FALLBACK_BODY));
    const neutralEdge = new THREE.Color(...(edgeEntry?.color ?? FALLBACK_EDGE));

    const geometries: THREE.BufferGeometry[] = [];
    const materials: THREE.Material[] = [];
    const handles: PartHandle[] = [];
    for (const part of scene.parts) {
      const geometry = new THREE.BufferGeometry();
      geometry.setAttribute("position", new THREE.Float32BufferAttribute(part.positions, 3));
      geometries.push(geometry);
      const color = new THREE.Color(...part.color);
      const highlighted = part.key !== null;
      if (part.primitive_kind === "triangles") {
        geometry.computeVertexNormals();
        const material = new THREE.MeshStandardMaterial({
          color,
          side: THREE.DoubleSide,
          metalness: 0.0,
          roughness: 0.65,
        });
        materials.push(material);
        const mesh = new THREE.Mesh(geometry, material);
        world.add(mesh);
        const ghost = highlighted ? newGhostPart(geometry, color, true, materials) : null;
        if (ghost !== null) world.add(ghost);
        handles.push({
          ghost,
          object: mesh,
          material,
          geometry,
          triangles: true,
          highlightColor: highlighted ? color : null,
          neutralColor: neutralBody,
          marker: part.marker,
        });
      } else {
        const overlay = part.key === "probe";
        const material = new THREE.LineBasicMaterial({
          color,
          // A probe point can sit inside the solid; draw its cross through the
          // body so the reviewer can still see where it is.
          depthTest: !overlay,
        });
        materials.push(material);
        const lines = new THREE.LineSegments(geometry, material);
        if (overlay) lines.renderOrder = 3;
        world.add(lines);
        const ghost = highlighted ? newGhostPart(geometry, color, false, materials) : null;
        if (ghost !== null) world.add(ghost);
        handles.push({
          ghost,
          object: lines,
          material,
          geometry,
          triangles: false,
          highlightColor: highlighted ? color : null,
          neutralColor: neutralEdge,
          marker: part.marker,
        });
      }
    }
    partHandles.current = handles;

    const sprites: THREE.Sprite[] = [];
    const labelTextures: THREE.Texture[] = [];
    const labelMaterials: THREE.Material[] = [];
    for (const label of scene.labels) {
      const canvas = document.createElement("canvas");
      canvas.width = 160;
      canvas.height = 80;
      const context = canvas.getContext("2d");
      if (context === null) continue;
      const [red, green, blue] = label.color;
      context.fillStyle = `rgb(${Math.round(red * 255)}, ${Math.round(green * 255)}, ${Math.round(blue * 255)})`;
      context.beginPath();
      context.roundRect(4, 4, 152, 72, 16);
      context.fill();
      context.fillStyle = "#ffffff";
      // A shared entity can carry several bindings, so wrap a long merged
      // label into two balanced lines and shrink it until it fits the card.
      const tokens = label.text.split(",");
      let lines = [label.text];
      if (tokens.length > 2) {
        let bestWidth = label.text.length;
        for (let index = 1; index < tokens.length; index += 1) {
          const first = tokens.slice(0, index).join(",");
          const second = tokens.slice(index).join(",");
          const width = Math.max(first.length, second.length);
          if (width < bestWidth) {
            bestWidth = width;
            lines = [first, second];
          }
        }
      }
      let fontSize = lines.length > 1 ? 30 : 44;
      context.font = `bold ${fontSize}px system-ui, sans-serif`;
      const widest = () => Math.max(...lines.map((line) => context.measureText(line).width));
      while (fontSize > 16 && widest() > 144) {
        fontSize -= 2;
        context.font = `bold ${fontSize}px system-ui, sans-serif`;
      }
      context.textAlign = "center";
      context.textBaseline = "middle";
      const lineHeight = fontSize * 1.15;
      const startY = 42 - ((lines.length - 1) * lineHeight) / 2;
      lines.forEach((line, index) => {
        context.fillText(line, 80, startY + index * lineHeight);
      });
      const texture = new THREE.CanvasTexture(canvas);
      const material = new THREE.SpriteMaterial({
        map: texture,
        depthTest: false,
        transparent: true,
        // Keep the label a constant screen size. A world-scaled sprite covers
        // the shape as soon as the reviewer zooms in on a small entity.
        sizeAttenuation: false,
      });
      labelTextures.push(texture);
      labelMaterials.push(material);
      const sprite = new THREE.Sprite(material);
      sprite.position.set(...label.position);
      sprite.scale.set(0.075, 0.0375, 1);
      world.add(sprite);
      sprites.push(sprite);
    }
    labelSprites.current = sprites;

    const options: THREE.Sprite[] = [];
    for (const choice of scene.choices) {
      const badge = choiceSprite(choice.label);
      if (badge === null) continue;
      badge.sprite.position.set(...choice.position);
      labelTextures.push(badge.texture);
      labelMaterials.push(badge.material);
      world.add(badge.sprite);
      options.push(badge.sprite);
    }
    choiceSprites.current = options;

    const ruler = buildCadAxes(bounds, extent, geometries, materials, labelTextures, palette);
    world.add(ruler.group);
    axesRuler.current = ruler.group;
    const axisLabels = ruler.labels;

    const viewHelper = new ViewHelper(camera, renderer.domElement);
    viewHelper.setLabels("X", "Y", "Z");

    const render = () => {
      // Numbers keep one screen size, so drop every other label, then every
      // fourth, until the ones left no longer collide. All ticks stay drawn.
      const distance = Math.max(camera.position.length(), 1e-6);
      const halfFov = THREE.MathUtils.degToRad(camera.fov) / 2;
      const pixelsPerUnit = element.clientHeight / 2 / (Math.tan(halfFov) * distance);
      for (const label of axisLabels) {
        let step = label.step;
        while (step * pixelsPerUnit < AXIS_LABEL_MIN_STEP_PX) step *= 2;
        const ratio = label.value / step;
        label.sprite.visible = Math.abs(ratio - Math.round(ratio)) < 1e-6;
      }
      renderer.clear();
      renderer.render(world, camera);
      viewHelper.render(renderer);
    };
    renderScene.current = render;
    const resize = () => {
      const width = Math.max(1, element.clientWidth);
      const height = Math.max(1, element.clientHeight);
      renderer.setSize(width, height);
      camera.aspect = width / height;
      camera.updateProjectionMatrix();
      render();
    };
    const observer = new ResizeObserver(resize);
    observer.observe(element);
    controls.addEventListener("change", render);
    resize();

    return () => {
      observer.disconnect();
      controls.removeEventListener("change", render);
      controls.dispose();
      partHandles.current = null;
      labelSprites.current = null;
      choiceSprites.current = null;
      axesRuler.current = null;
      renderScene.current = null;
      for (const geometry of geometries) geometry.dispose();
      for (const material of materials) material.dispose();
      for (const material of labelMaterials) material.dispose();
      for (const texture of labelTextures) texture.dispose();
      viewHelper.dispose();
      renderer.dispose();
      if (renderer.domElement.parentNode === element) {
        element.removeChild(renderer.domElement);
      }
    };
  }, [scene, scheme]);

  useEffect(() => {
    const handles = partHandles.current;
    if (handles === null) return;
    for (const handle of handles) {
      if (handle.ghost !== null) {
        // A ghost only exists for a highlighted entity, so it is part of the
        // solution cue and follows both switches.
        handle.ghost.visible = xray && solution;
      }
      if (handle.highlightColor !== null) {
        handle.material.color.copy(solution ? handle.highlightColor : handle.neutralColor);
      }
      if (handle.marker) handle.object.visible = solution;
      if (handle.triangles) {
        if (smooth) {
          toCreasedNormals(handle.geometry, CREASE_ANGLE);
        } else {
          handle.geometry.computeVertexNormals();
        }
        handle.geometry.attributes.normal.needsUpdate = true;
      }
    }
    for (const sprite of labelSprites.current ?? []) {
      sprite.visible = solution;
    }
    for (const sprite of choiceSprites.current ?? []) {
      sprite.visible = choices;
    }
    if (axesRuler.current !== null) axesRuler.current.visible = axes;
    renderScene.current?.();
  }, [scene, xray, smooth, solution, choices, axes, scheme]);

  return (
    <div className="scene-view" ref={container}>
      {scene === null ? (
        <p className="scene-empty">Select a task to load its final solid state.</p>
      ) : (
        <div className="scene-controls">
          <label>
            <input
              type="checkbox"
              checked={xray}
              onChange={(event) => setXray(event.currentTarget.checked)}
            />
            x-ray
          </label>
          <label>
            <input
              type="checkbox"
              checked={smooth}
              onChange={(event) => setSmooth(event.currentTarget.checked)}
            />
            smooth
          </label>
          <label>
            <input
              type="checkbox"
              checked={solution}
              onChange={(event) => setSolution(event.currentTarget.checked)}
            />
            solution
          </label>
          <label
            className={choicesAvailable ? undefined : "disabled"}
            title={
              choicesAvailable
                ? undefined
                : "This task has no multiple-choice option tied to the final solid"
            }
          >
            <input
              type="checkbox"
              checked={choices && choicesAvailable}
              disabled={!choicesAvailable}
              onChange={(event) => setChoices(event.currentTarget.checked)}
            />
            options
          </label>
          <label>
            <input
              type="checkbox"
              checked={axes}
              onChange={(event) => setAxes(event.currentTarget.checked)}
            />
            axes
          </label>
        </div>
      )}
    </div>
  );
}
