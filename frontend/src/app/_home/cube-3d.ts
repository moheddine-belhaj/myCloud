import {
  ACESFilmicToneMapping,
  CanvasTexture,
  Color,
  DirectionalLight,
  Group,
  MathUtils,
  Mesh,
  MeshPhysicalMaterial,
  MeshStandardMaterial,
  PerspectiveCamera,
  PMREMGenerator,
  PointLight,
  RepeatWrapping,
  Scene,
  SRGBColorSpace,
  TorusKnotGeometry,
  Vector3,
  WebGLRenderer,
  type Material,
  type Texture,
} from "three";
import { RoomEnvironment } from "three/examples/jsm/environments/RoomEnvironment.js";
import { RoundedBoxGeometry } from "three/examples/jsm/geometries/RoundedBoxGeometry.js";
import { heights, offsets } from "./cube-geometry";

// CubeState is what the scroll timeline drives (cube-hero.tsx); the render loop only reads it.
export type CubeState = { open: number; turn: number; floating: boolean };

// CubeScene draws the cube; labelRow gives the height on screen (px from the canvas centre) of a slab when the
// cube is fully open, where its label sits.
export type CubeScene = {
  render: (dt: number) => void;
  resize: (width: number, height: number) => void;
  labelRow: (i: number) => number;
  dispose: () => void;
};

const unit = 0.01;
const width = 3;

// canvasTexture draws a texture on a 2D canvas, so no image file has to be loaded (and the CSP stays strict).
function canvasTexture(
  w: number,
  h: number,
  draw: (c: CanvasRenderingContext2D) => void,
  srgb = false,
): Texture {
  const canvas = document.createElement("canvas");
  canvas.width = w;
  canvas.height = h;
  const ctx = canvas.getContext("2d");
  if (ctx) draw(ctx);
  const t = new CanvasTexture(canvas);
  t.wrapS = t.wrapT = RepeatWrapping;
  t.anisotropy = 8;
  if (srgb) t.colorSpace = SRGBColorSpace;
  return t;
}

// flat returns a canvas filled with one grey, the neutral value of a bump map.
function flat(c: CanvasRenderingContext2D, grey = 128) {
  c.fillStyle = `rgb(${grey},${grey},${grey})`;
  c.fillRect(0, 0, c.canvas.width, c.canvas.height);
}

// engraved strokes dark lines into a bump map: they read as grooves cut into the surface.
function engraved(c: CanvasRenderingContext2D, paths: (c: CanvasRenderingContext2D) => void, line = 6) {
  flat(c);
  c.strokeStyle = "rgb(40,40,40)";
  c.lineWidth = line;
  c.lineJoin = "round";
  c.lineCap = "round";
  paths(c);
}

// brushed draws fine horizontal streaks, the roughness pattern of brushed metal.
function brushed(c: CanvasRenderingContext2D) {
  flat(c, 70);
  for (let y = 0; y < c.canvas.height; y += 2) {
    const g = 50 + Math.random() * 60;
    c.fillStyle = `rgba(${g},${g},${g},0.5)`;
    c.fillRect(0, y, c.canvas.width, 1);
  }
}

// dots draws the dot grid of the base slab as bumps.
function dots(c: CanvasRenderingContext2D) {
  flat(c, 90);
  c.fillStyle = "rgb(200,200,200)";
  for (let x = 8; x < c.canvas.width; x += 16)
    for (let y = 8; y < c.canvas.height; y += 16) c.fillRect(x, y, 4, 4);
}

// sideMaterials returns the six face materials of a box (+x, -x, +y, -y, +z, -z), with own maps on top and front.
function sideMaterials(
  base: () => Material,
  top?: (m: Material) => void,
  front?: (m: Material) => void,
): Material[] {
  const faces = Array.from({ length: 6 }, base);
  if (top && faces[2]) top(faces[2]);
  if (front && faces[4]) front(faces[4]);
  return faces;
}

// buildSlabs creates the five slabs, top to bottom: Egyptian-blue lid, brushed metal, glass with the glowing core,
// graphite with a Git branch, dark base.
function buildSlabs(): Mesh[] {
  const h = heights.map((x) => x * unit);
  const box = (height: number) => new RoundedBoxGeometry(width, height, width, 6, Math.min(0.08, height / 3));

  const lidLogo = canvasTexture(512, 512, (c) =>
    engraved(
      c,
      (g) => {
        g.font = "900 190px sans-serif";
        g.textAlign = "center";
        g.textBaseline = "middle";
        g.fillStyle = "rgb(60,60,60)";
        g.fillText("mc", 256, 270);
      },
      0,
    ),
  );
  const lidFront = canvasTexture(1024, 180, (c) =>
    engraved(c, (g) => {
      g.strokeRect(220, 30, 584, 120);
      g.beginPath();
      g.moveTo(220, 58);
      g.lineTo(804, 58);
      g.stroke();
      g.strokeRect(250, 76, 140, 56);
      g.strokeRect(410, 76, 200, 22);
      g.strokeRect(410, 110, 140, 22);
      g.strokeRect(630, 76, 150, 56);
    }),
  );
  const lid = new Mesh(
    box(h[0] ?? 0.5),
    sideMaterials(
      () =>
        new MeshPhysicalMaterial({
          color: new Color("#0c2a8c"),
          roughness: 0.34,
          envMapIntensity: 0.3,
          clearcoat: 1,
          clearcoatRoughness: 0.18,
          sheen: 0.15,
          sheenColor: new Color("#487bff"),
        }),
      (m) => Object.assign(m, { bumpMap: lidLogo, bumpScale: 4 }),
      (m) => Object.assign(m, { bumpMap: lidFront, bumpScale: 3 }),
    ),
  );

  const metalRough = canvasTexture(512, 512, brushed);
  const bays = canvasTexture(1024, 210, (c) =>
    engraved(c, (g) => {
      [30, 85, 140].forEach((y) => g.strokeRect(70, y, 884, 44));
    }),
  );
  const leds = canvasTexture(
    1024,
    210,
    (c) => {
      c.fillStyle = "black";
      c.fillRect(0, 0, 1024, 210);
      c.fillStyle = "#487bff";
      [52, 107, 162].forEach((y) => {
        c.beginPath();
        c.arc(110, y, 8, 0, Math.PI * 2);
        c.fill();
      });
    },
    true,
  );
  const metal = new Mesh(
    box(h[1] ?? 0.6),
    sideMaterials(
      () =>
        new MeshStandardMaterial({
          color: "#d9d9de",
          metalness: 1,
          roughness: 0.3,
          roughnessMap: metalRough,
        }),
      undefined,
      (m) =>
        Object.assign(m, {
          bumpMap: bays,
          bumpScale: 3,
          emissiveMap: leds,
          emissive: new Color("#ffffff"),
          emissiveIntensity: 2,
        }),
    ),
  );

  const glass = new Mesh(
    box(h[2] ?? 0.7),
    new MeshPhysicalMaterial({
      color: "#ffffff",
      metalness: 0,
      roughness: 0.04,
      transmission: 1,
      thickness: 0.8,
      ior: 1.45,
      attenuationColor: new Color("#b9c9f0"),
      attenuationDistance: 3,
      clearcoat: 1,
      specularIntensity: 1,
    }),
  );
  const knot = new Mesh(
    new TorusKnotGeometry(0.42, 0.1, 220, 24, 2, 3),
    new MeshPhysicalMaterial({
      color: "#e4ebff",
      metalness: 1,
      roughness: 0.08,
      emissive: new Color("#2ee6a6"),
      emissiveIntensity: 0.35,
      clearcoat: 1,
    }),
  );
  knot.rotation.x = Math.PI / 2;
  knot.scale.setScalar(Math.min(1, (h[2] ?? 0.7) / 0.62) * 0.9);
  knot.name = "knot";
  glass.add(knot);

  const baseDots = canvasTexture(512, 512, dots);
  baseDots.repeat.set(4, 4);
  const pulse = canvasTexture(
    1024,
    210,
    (c) => {
      c.fillStyle = "black";
      c.fillRect(0, 0, 1024, 210);
      c.strokeStyle = "#487bff";
      c.lineWidth = 7;
      c.lineJoin = "round";
      c.shadowColor = "#487bff";
      c.shadowBlur = 18;
      c.beginPath();
      const pts = [
        [60, 130],
        [240, 130],
        [290, 60],
        [345, 160],
        [400, 95],
        [450, 130],
        [650, 130],
        [700, 40],
        [750, 150],
        [800, 130],
        [964, 130],
      ];
      pts.forEach(([x, y], i) => (i === 0 ? c.moveTo(x ?? 0, y ?? 0) : c.lineTo(x ?? 0, y ?? 0)));
      c.stroke();
    },
    true,
  );
  const base = new Mesh(
    box(h[4] ?? 0.6),
    sideMaterials(
      () =>
        new MeshStandardMaterial({
          color: "#121216",
          metalness: 0.55,
          roughness: 0.42,
          bumpMap: baseDots,
          bumpScale: 2,
        }),
      undefined,
      (m) => Object.assign(m, { emissiveMap: pulse, emissive: new Color("#ffffff"), emissiveIntensity: 2.2 }),
    ),
  );

  const branchBump = canvasTexture(1024, 160, (c) =>
    engraved(
      c,
      (g) => {
        g.beginPath();
        g.moveTo(120, 80);
        g.lineTo(900, 80);
        g.moveTo(330, 80);
        g.bezierCurveTo(430, 80, 430, 36, 540, 36);
        g.lineTo(700, 36);
        g.bezierCurveTo(780, 36, 780, 80, 860, 80);
        g.stroke();
      },
      8,
    ),
  );
  const branchGlow = canvasTexture(
    1024,
    160,
    (c) => {
      c.fillStyle = "black";
      c.fillRect(0, 0, 1024, 160);
      c.fillStyle = "#9db8ff";
      c.shadowColor = "#487bff";
      c.shadowBlur = 16;
      [
        [120, 80],
        [330, 80],
        [540, 36],
        [700, 36],
        [900, 80],
      ].forEach(([x, y]) => {
        c.beginPath();
        c.arc(x ?? 0, y ?? 0, 11, 0, Math.PI * 2);
        c.fill();
      });
    },
    true,
  );
  const graphite = new Mesh(
    box(h[3] ?? 0.5),
    sideMaterials(
      () =>
        new MeshStandardMaterial({
          color: "#2b2d3a",
          metalness: 0.85,
          roughness: 0.34,
          roughnessMap: metalRough,
        }),
      undefined,
      (m) =>
        Object.assign(m, {
          bumpMap: branchBump,
          bumpScale: 3,
          emissiveMap: branchGlow,
          emissive: new Color("#ffffff"),
          emissiveIntensity: 2,
        }),
    ),
  );

  return [lid, metal, glass, graphite, base];
}

// createCubeScene builds the WebGL cube on canvas: real materials (clearcoat, brushed metal, glass with
// transmission) lit by a generated studio environment. state is read on every render.
export function createCubeScene(canvas: HTMLCanvasElement, state: CubeState): CubeScene {
  const renderer = new WebGLRenderer({
    canvas,
    antialias: true,
    alpha: true,
    powerPreference: "high-performance",
  });
  renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2));
  renderer.toneMapping = ACESFilmicToneMapping;
  renderer.toneMappingExposure = 1.05;
  renderer.outputColorSpace = SRGBColorSpace;

  const scene = new Scene();
  const pmrem = new PMREMGenerator(renderer);
  const env = pmrem.fromScene(new RoomEnvironment(), 0.04).texture;
  scene.environment = env;
  scene.environmentIntensity = 0.9;

  const camera = new PerspectiveCamera(26, 1, 0.1, 100);
  camera.position.set(10.1, 6.2, 10.1);
  camera.lookAt(0, 0, 0);

  const key = new DirectionalLight("#ffffff", 2.2);
  key.position.set(-4, 8, 5);
  scene.add(key);
  const rim = new PointLight("#487bff", 30, 12, 1.6);
  rim.position.set(-3, -1, -3);
  scene.add(rim);
  const inner = new PointLight("#2ee6a6", 6, 3, 2);
  scene.add(inner);

  const group = new Group();
  const slabs = buildSlabs();
  slabs.forEach((s) => group.add(s));
  scene.add(group);

  const closed = offsets(3).map((y) => -y * unit);
  const open = offsets(50).map((y) => -y * unit);
  const v = new Vector3();
  let clock = 0;
  let size = { w: 1, h: 1 };

  return {
    render(dt) {
      clock += dt;
      const calm = state.floating ? 1 - Math.min(1, state.open * 4) : 0;
      const breathe = calm * (0.5 - 0.5 * Math.cos(clock * 1.4)) * 0.22;
      group.rotation.y = -0.35 + state.turn;
      group.position.y = calm * Math.sin(clock * 0.9) * 0.06;
      slabs.forEach((s, i) => {
        const lift = calm * Math.sin(clock * 1.4 - i * 0.5) * 0.015 * (slabs.length - i);
        s.position.y = MathUtils.lerp(closed[i] ?? 0, open[i] ?? 0, state.open + breathe) + lift;
      });
      const knot = slabs[2]?.getObjectByName("knot");
      if (knot) knot.rotation.z += dt * 0.6;
      inner.position.copy(slabs[2]?.position ?? v.set(0, 0, 0));
      renderer.render(scene, camera);
    },
    resize(w, h) {
      size = { w, h };
      renderer.setSize(w, h, false);
      camera.aspect = w / h;
      camera.updateProjectionMatrix();
    },
    labelRow(i) {
      v.set(0, open[i] ?? 0, 0).project(camera);
      return (-v.y * size.h) / 2;
    },
    dispose() {
      renderer.dispose();
      env.dispose();
      pmrem.dispose();
    },
  };
}
