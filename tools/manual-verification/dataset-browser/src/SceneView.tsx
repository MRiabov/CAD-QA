import { useEffect, useRef, useState } from "react";
import * as THREE from "three";
import { toCreasedNormals } from "three/addons/utils/BufferGeometryUtils.js";
import { ViewHelper } from "three/addons/helpers/ViewHelper.js";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";
import type { ScenePayload } from "./types";

const CREASE_ANGLE = Math.PI / 6;

function newGhostPart(
  geometry: THREE.BufferGeometry,
  color: THREE.Color,
  triangles: boolean,
  materials: THREE.Material[],
): THREE.Mesh | THREE.LineSegments {
  if (triangles) {
    const material = new THREE.MeshStandardMaterial({
      color,
      side: THREE.DoubleSide,
      metalness: 0.0,
      roughness: 0.65,
      transparent: true,
      opacity: 0.3,
      depthWrite: false,
      depthFunc: THREE.GreaterDepth,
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
  geometry: THREE.BufferGeometry;
  triangles: boolean;
}

export function SceneView({ scene }: { scene: ScenePayload | null }) {
  const container = useRef<HTMLDivElement | null>(null);
  const partHandles = useRef<PartHandle[] | null>(null);
  const renderScene = useRef<(() => void) | null>(null);
  const [xray, setXray] = useState(true);
  const [smooth, setSmooth] = useState(true);

  useEffect(() => {
    const element = container.current;
    if (!element || scene === null) return;

    const renderer = new THREE.WebGLRenderer({ antialias: true });
    renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2));
    renderer.setClearColor(0xf7f7f9, 1);
    renderer.autoClear = false;
    element.appendChild(renderer.domElement);

    const world = new THREE.Scene();
    world.background = new THREE.Color(0xf7f7f9);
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

    world.add(new THREE.HemisphereLight(0xffffff, 0x445566, 1.5));
    const key = new THREE.DirectionalLight(0xffffff, 2.0);
    key.position.copy(camera.position);
    world.add(key);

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
        world.add(new THREE.Mesh(geometry, material));
        const ghost = highlighted ? newGhostPart(geometry, color, true, materials) : null;
        if (ghost !== null) world.add(ghost);
        handles.push({ ghost, geometry, triangles: true });
      } else {
        const material = new THREE.LineBasicMaterial({ color });
        materials.push(material);
        world.add(new THREE.LineSegments(geometry, material));
        const ghost = highlighted ? newGhostPart(geometry, color, false, materials) : null;
        if (ghost !== null) world.add(ghost);
        handles.push({ ghost, geometry, triangles: false });
      }
    }
    partHandles.current = handles;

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
      context.font = "bold 44px system-ui, sans-serif";
      context.textAlign = "center";
      context.textBaseline = "middle";
      context.fillText(label.text, 80, 42);
      const texture = new THREE.CanvasTexture(canvas);
      const material = new THREE.SpriteMaterial({
        map: texture,
        depthTest: false,
        transparent: true,
      });
      labelTextures.push(texture);
      labelMaterials.push(material);
      const sprite = new THREE.Sprite(material);
      sprite.position.set(...label.position);
      sprite.scale.set(extent * 0.16, extent * 0.08, 1);
      world.add(sprite);
    }

    const viewHelper = new ViewHelper(camera, renderer.domElement);
    viewHelper.setLabels("X", "Y", "Z");

    const render = () => {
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
  }, [scene]);

  useEffect(() => {
    const handles = partHandles.current;
    if (handles === null) return;
    for (const handle of handles) {
      if (handle.ghost !== null) {
        handle.ghost.visible = xray;
      }
      if (handle.triangles) {
        if (smooth) {
          toCreasedNormals(handle.geometry, CREASE_ANGLE);
        } else {
          handle.geometry.computeVertexNormals();
        }
        handle.geometry.attributes.normal.needsUpdate = true;
      }
    }
    renderScene.current?.();
  }, [scene, xray, smooth]);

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
        </div>
      )}
    </div>
  );
}
