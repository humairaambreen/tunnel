// Generates the home page figure: components/anatomy.generated.ts and app/anatomy.css.
// It needs the "anatomy" isometric kit. Run:
//   ANATOMY=/path/to/anatomy node scripts/anatomy.mjs
// The output is plain data checked into the repo, so the site itself has no build-time dependency on the kit.
import { readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const HERE = dirname(fileURLToPath(import.meta.url));
const KIT = process.env.ANATOMY;
if (!KIT) throw new Error("set ANATOMY to the anatomy skill folder");
const k = await import(pathToFileURL(join(KIT, "kit/iso-kit.mjs")).href);
const css = readFileSync(join(KIT, "kit/iso.css"), "utf8");

const WIDTH = 760, HEIGHT = 400;

// World: x runs along the rail from your machine (left) to the public side (right), y across, z up.
const PLATE = { x: -196, y: -66, w: 392, d: 132, r: 9 };
const PLATE_H = 10, FOOT_H = 5;
const APP = { x: -176, y: -36, w: 68, d: 72, r: 4 };
const SITE = { x: 108, y: -36, w: 68, d: 72, r: 4 };
const HILL = { x0: -46, x1: 46 };
const CORRIDOR = { y: 17, h: 27 };
const RAIL_X = [-108, 108];
const CART = { x: 62, w: 17, d: 11, h: 9 };

const P = k.fitProjection(
  [...k.boxCorners(PLATE, -PLATE_H - FOOT_H, 0), [0, 0, 82], [APP.x, APP.y, 40], [SITE.x + SITE.w, SITE.y + SITE.d, 40]],
  WIDTH, HEIGHT, { pad: 22, azimuth: 40 });

const at = (p) => k.iso(p, P);
const S = (paths, style) => k.solidSvg(paths, style);
const L = (d, style) => k.lineSvg(d, style);
const D = (pts, style) => k.dotsSvg(pts, style);
const depth = (x, y) => k.depthOf([x, y, 0], P);

function plate() {
  const out = [`<path class="iso-halo" d="${k.haloOf(PLATE, -PLATE_H - FOOT_H, PLATE_H, P)}"/>`];
  const feet = [...k.corners(PLATE, 24)].sort((a, b) => depth(a[0], a[1]) - depth(b[0], b[1]));
  for (const [x, y] of feet) {
    out.push(S(k.cylinder(x, y, 7, -PLATE_H - FOOT_H, 1.6, P, 28), { tone: "lo" }));
    out.push(S(k.cylinder(x, y, 5.4, -PLATE_H - FOOT_H + 1.6, FOOT_H - 1.6, P, 28), { tone: "mid" }));
  }
  out.push(S(k.slabOf(PLATE, -PLATE_H, PLATE_H, P, 8, 1.6), { tone: "mid" }));
  out.push(L(k.planOutline(k.insetPlan(PLATE, 5), 0, P), { tone: "lo" }));
  const screws = k.corners(PLATE, 11);
  out.push(L(screws.map(([x, y]) => k.ring(x, y, 2.2, 0, P, 16)).join(""), { tone: "lo" }));
  out.push(D(screws.map(([x, y]) => at([x, y, 0])), { size: 0.5 }));
  // a ruler strip along the front edge
  const strip = { x: -170, y: PLATE.y + PLATE.d - 16, w: 340, d: 7, r: 1 };
  out.push(S(k.slabOf(strip, 0, 0.6, P, 3), { tone: "lo", crease: "none" }));
  const ticks = k.topTicks(strip.x + 4, strip.x + strip.w - 4, 4, 5, strip.y + 0.8, 0.6, [2, 3.6], P);
  out.push(L(ticks.minor, { tone: "lo" }), L(ticks.major, { tone: "mid" }));
  return out.join("");
}

function track() {
  const out = [];
  // sleepers first, rails on top
  for (let x = RAIL_X[0] + 6; x < RAIL_X[1] - 4; x += 9) {
    out.push(S(k.slabOf({ x, y: -9, w: 3.4, d: 18, r: 0.6 }, 0, 1.4, P, 2, 0.3), { tone: "lo", crease: "none" }));
  }
  for (const y of [-6, 3.2]) {
    out.push(S(k.slabOf({ x: RAIL_X[0], y, w: RAIL_X[1] - RAIL_X[0], d: 2.8, r: 0.6 }, 1.4, 2.4, P, 2, 0.3), { tone: "mid", crease: "none" }));
  }
  return out.join("");
}

function machine(plan, label, lit) {
  const out = [];
  out.push(`<path class="iso-halo" d="${k.haloOf(plan, 0, 20, P)}" style="filter:blur(6px)"/>`);
  out.push(S(k.slabOf(plan, 0, 20, P, 6, 0.8), { tone: "mid" }));
  const upper = k.insetPlan(plan, 5);
  out.push(S(k.slabOf(upper, 20, 14, P, 4, 0.8), { tone: "hi", crease: "lo", lit }));
  out.push(L(k.planOutline(k.insetPlan(upper, 3), 34, P, 3), { tone: "faint" }));
  out.push(D(k.corners(upper, 5).map(([x, y]) => at([x, y, 34])), { size: 0.45 }));
  out.push(k.faceTextSvg(k.topMatrix([plan.x + plan.w / 2, plan.y + plan.d / 2 + 2.6], 34, P, "x"), label, { size: 9, tone: "hi", anchor: "middle" }));
  // a vent slot row on the lower body
  for (let i = 0; i < 4; i++) {
    out.push(L(k.lineOnTop([plan.x + 8 + i * 4, plan.y + plan.d - 0.1], [plan.x + 8 + i * 4, plan.y + plan.d - 0.1], 12, P), { tone: "faint" }));
  }
  return out.join("");
}

// The hill is a block with a corridor cut through it, built from pieces so the opening is real.
const hillW = HILL.x1 - HILL.x0;
const farSlab = { x: HILL.x0, y: -52, w: hillW, d: 52 - CORRIDOR.y, r: 3 };
const nearSlab = { x: HILL.x0, y: CORRIDOR.y, w: hillW, d: 52 - CORRIDOR.y, r: 3 };
const roof = { x: HILL.x0, y: -CORRIDOR.y, w: hillW, d: CORRIDOR.y * 2, r: 2 };
const HILL_H = 46;

const hillPart = (plan, z, h) => S(k.slabOf(plan, z, h, P, 5, 0.8), { tone: "mid" });

function tiers() {
  const out = [];
  const t = [
    { x: HILL.x0 + 8, y: -42, w: hillW - 16, d: 84, r: 5, z: HILL_H, h: 12 },
    { x: HILL.x0 + 19, y: -31, w: hillW - 38, d: 62, r: 5, z: HILL_H + 12, h: 11 },
    { x: HILL.x0 + 30, y: -20, w: hillW - 60, d: 40, r: 4, z: HILL_H + 23, h: 9 },
  ];
  t.forEach(({ z, h, ...plan }, i) => {
    out.push(S(k.slabOf(plan, z, h, P, 5, 0.8), { tone: "mid", crease: "lo" }));
    out.push(L(k.planOutline(k.insetPlan(plan, 3), z + h, P, 3), { tone: "faint" }));
  });
  // a pennant pole on top: the public end of the tunnel
  const top = HILL_H + 32;
  out.push(S(k.cylinder(0, 0, 1.4, top, 22, P, 16), { tone: "mid", crease: "none" }));
  out.push(S(k.slabOf({ x: 0.5, y: -0.8, w: 13, d: 1.6, r: 0.4 }, top + 14, 6, P, 2, 0.3), { tone: "hi", lit: true }));
  out.push(D([at([0, 0, top + 22])], { size: 0.6, tone: "hi" }));
  return out.join("");
}

function portal() {
  const out = [];
  const x = HILL.x1;
  const f = 3.4;
  for (const y of [-CORRIDOR.y - 3.2, CORRIDOR.y]) {
    out.push(S(k.slabOf({ x, y, w: f, d: 3.2, r: 0.6 }, 0, CORRIDOR.h + 5, P, 2, 0.5), { tone: "hi", crease: "lo" }));
  }
  out.push(S(k.slabOf({ x, y: -CORRIDOR.y - 3.2, w: f, d: CORRIDOR.y * 2 + 6.4, r: 0.8 }, CORRIDOR.h, 5, P, 2, 0.5), { tone: "hi", crease: "lo" }));
  out.push(D([at([x + f / 2, -CORRIDOR.y - 1.6, CORRIDOR.h + 2.5]), at([x + f / 2, CORRIDOR.y + 1.6, CORRIDOR.h + 2.5])], { size: 0.45 }));
  return out.join("");
}

function cart() {
  const plan = { x: CART.x, y: -CART.d / 2 - 1.4, w: CART.w, d: CART.d, r: 2 };
  const out = [];
  out.push(S(k.slabOf(plan, 3.8, CART.h, P, 4, 0.6), { tone: "hi", lit: true }));
  for (const wx of [CART.x + 3.5, CART.x + CART.w - 3.5]) {
    for (const wy of [-6, 3.5]) out.push(S(k.cylinder(wx, wy, 1.7, 2.2, 1.8, P, 14), { tone: "lo" }));
  }
  return out.join("");
}

const sorted = (items) => items.sort((a, b) => a[0] - b[0]).map((i) => i[1]);
const body = [
  plate(),
  track(),
  machine(APP, "3000", false),
  hillPart(farSlab, 0, HILL_H),
  hillPart(roof, CORRIDOR.h, HILL_H - CORRIDOR.h),
  hillPart(nearSlab, 0, HILL_H),
  portal(),
  tiers(),
  cart(),
  machine(SITE, "/love", true),
];

const svg = k.figureSvg({
  width: WIDTH,
  height: HEIGHT,
  label: "Your machine on the left sends a cart along a rail, through a tunnel in a hill, out to the public address on the right.",
  body,
});

// The kit's styles use a data-theme attribute. The site follows the visitor's system theme instead,
// so the light palette is wrapped in a media query.
const light = css.match(/\.iso\[data-theme="light"\]\{([\s\S]*?)\n\}/)[1];
const base = css.replace(/\.iso\[data-theme="light"\]\{[\s\S]*?\n\}/, "");
const themed = `${base}\n@media (prefers-color-scheme: light){.iso{${light}}}\n`;

writeFileSync(join(HERE, "..", "app", "anatomy.css"), themed);
writeFileSync(
  join(HERE, "..", "components", "anatomy.generated.ts"),
  `// Generated by scripts/anatomy.mjs. Do not edit by hand.\nexport const ANATOMY_SVG = ${JSON.stringify(svg)};\n`,
);
console.log("figure", svg.length, "bytes");
