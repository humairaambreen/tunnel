// Generates public/index.html: the landing page with its isometric figure.
// Needs the "anatomy" kit (set ANATOMY to its folder). The output is static, so
// the site itself has no build step. Run: ANATOMY=/path/to/anatomy node tools/site.mjs
import { readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const HERE = dirname(fileURLToPath(import.meta.url));
const KIT = process.env.ANATOMY;
if (!KIT) throw new Error("set ANATOMY to the anatomy skill folder");
const k = await import(pathToFileURL(join(KIT, "kit/iso-kit.mjs")).href);
const css = readFileSync(join(KIT, "kit/iso.css"), "utf8");

const WIDTH = 640, HEIGHT = 330;

// World: x runs left to right along the rail, y across, z up.
const PLATE = { x: -172, y: -58, w: 344, d: 116, r: 8 };
const PLATE_H = 10, FOOT_H = 5;
const APP = { x: -152, y: -32, w: 66, d: 64, r: 4 };      // your machine
const SITE = { x: 86, y: -32, w: 66, d: 64, r: 4 };       // the public side
const RAIL = { x: -86, y: -9, w: 172, d: 18, r: 2 };
const GATE_X = 0;
const PACKET = { w: 16, d: 10, h: 8 };
const TRAVEL = [-86 + 8, 86 - 8 - PACKET.w];

const P = k.fitProjection(
  [...k.boxCorners(PLATE, -PLATE_H - FOOT_H, 0), [0, 0, 56], [APP.x, APP.y, 40], [SITE.x + SITE.w, SITE.y + SITE.d, 40]],
  WIDTH, HEIGHT, { pad: 26, azimuth: 40 });

const at = (p) => k.iso(p, P);
const S = (paths, style) => k.solidSvg(paths, style);
const L = (d, style) => k.lineSvg(d, style);
const D = (pts, style) => k.dotsSvg(pts, style);
const depth = (x, y) => k.depthOf([x, y, 0], P);

function plate() {
  const out = [`<path class="iso-halo" d="${k.haloOf(PLATE, -PLATE_H - FOOT_H, PLATE_H, P)}"/>`];
  const feet = [...k.corners(PLATE, 22)].sort((a, b) => depth(a[0], a[1]) - depth(b[0], b[1]));
  for (const [x, y] of feet) {
    out.push(S(k.cylinder(x, y, 7, -PLATE_H - FOOT_H, 1.6, P, 28), { tone: "lo" }));
    out.push(S(k.cylinder(x, y, 5.4, -PLATE_H - FOOT_H + 1.6, FOOT_H - 1.6, P, 28), { tone: "mid" }));
  }
  out.push(S(k.slabOf(PLATE, -PLATE_H, PLATE_H, P, 8, 1.6), { tone: "mid" }));
  out.push(L(k.planOutline(k.insetPlan(PLATE, 5), 0, P), { tone: "lo" }));
  const screws = k.corners(PLATE, 10);
  out.push(L(screws.map(([x, y]) => k.ring(x, y, 2.2, 0, P, 16)).join(""), { tone: "lo" }));
  out.push(D(screws.map(([x, y]) => at([x, y, 0])), { size: 0.5 }));
  return out.join("");
}

function rail() {
  const out = [];
  out.push(S(k.slabOf(RAIL, 0, 3, P, 3, 0.5), { tone: "lo" }));
  const ticks = k.topTicks(RAIL.x + 6, RAIL.x + RAIL.w - 6, 4, 5, RAIL.y + RAIL.d / 2 - 0.6, 3, [1.2, 2.4], P);
  out.push(L(ticks.minor, { tone: "faint" }), L(ticks.major, { tone: "lo" }));
  return out.join("");
}

const wall = (y) => {
  const out = [];
  out.push(S(k.slabOf({ x: RAIL.x, y, w: RAIL.w, d: 3.5, r: 1 }, 0, 7, P, 3, 0.5), { tone: "mid" }));
  out.push(D([RAIL.x + 8, RAIL.x + RAIL.w - 8].map((x) => at([x, y + 1.75, 7])), { size: 0.4 }));
  return out.join("");
};

function block(plan, label) {
  const out = [];
  out.push(S(k.slabOf(plan, 0, 22, P, 6, 0.8), { tone: "mid" }));
  const upper = k.insetPlan(plan, 5);
  out.push(S(k.slabOf(upper, 22, 14, P, 4, 0.8), { tone: "hi", crease: "lo" }));
  out.push(L(k.planOutline(k.insetPlan(upper, 3), 36, P, 3), { tone: "faint" }));
  out.push(D(k.corners(upper, 5).map(([x, y]) => at([x, y, 36])), { size: 0.45 }));
  out.push(k.faceTextSvg(k.topMatrix([plan.x + plan.w / 2, plan.y + plan.d / 2 + 2], 36, P, "x"), label, { size: 7, tone: "mid", anchor: "middle" }));
  return out.join("");
}

function post(y) {
  const out = [];
  out.push(S(k.cylinder(GATE_X, y, 6.5, 0, 3, P, 28), { tone: "mid" }));
  out.push(S(k.cylinder(GATE_X, y, 4, 3, 40, P, 28), { tone: "mid", crease: "none" }));
  out.push(L(k.knurl(GATE_X, y, 4, 20, 26, 20, P), { tone: "lo" }));
  return out.join("");
}

function lintel() {
  const out = [];
  const plan = { x: GATE_X - 7, y: -25, w: 14, d: 50, r: 3 };
  out.push(S(k.slabOf(plan, 40, 9, P, 4, 0.7), { tone: "hi", crease: "lo" }));
  out.push(L(k.planOutline(k.insetPlan(plan, 3), 49, P, 3), { tone: "faint" }));
  out.push(D([at([GATE_X, -20, 49]), at([GATE_X, 20, 49])], { size: 0.45 }));
  return out.join("");
}

function packet() {
  const plan = { x: 0, y: -PACKET.d / 2, w: PACKET.w, d: PACKET.d, r: 2 };
  return S(k.slabOf(plan, 3, PACKET.h, P, 4, 0.6), { tone: "hi", lit: true });
}

// Everything that does not move, back to front. Which post is nearer depends on the camera.
const postsBack = depth(0, -17) < depth(0, 17) ? -17 : 17;
const postsFront = -postsBack;
const wallBack = depth(0, -13) < depth(0, 9) ? -13 : 9.5;
const wallFront = wallBack === -13 ? 9.5 : -13;

const left = depth(APP.x, 0), right = depth(SITE.x, 0);
const blocks = [
  [left, block(APP, "3000")],
  [right, block(SITE, "/love")],
].sort((a, b) => a[0] - b[0]).map((b) => b[1]);

const startX = TRAVEL[0];
const svg = k.figureSvg({
  width: WIDTH,
  height: HEIGHT,
  label: "A packet slides along a rail from a block on the left, your app, through a gate, to a block on the right, the public address, and back.",
  body: [
    plate(),
    ...blocks,
    rail(),
    wall(wallBack),
    post(postsBack),
    `<g data-part="packet" transform="${k.translateAlong(P, [startX, 0, 0])}">${packet()}</g>`,
    wall(wallFront),
    post(postsFront),
    lintel(),
  ],
});

// translateAlong is linear in x, so the page only needs the screen offset of one world unit.
const unit = k.translateAlong(P, [1, 0, 0]).match(/-?[\d.]+/g).map(Number);
const zero = k.translateAlong(P, [0, 0, 0]).match(/-?[\d.]+/g).map(Number);
const perUnit = [unit[0] - zero[0], unit[1] - zero[1]];

const html = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>tunnel</title>
<meta name="description" content="Put localhost on the internet with one command.">
<link rel="preconnect" href="https://fonts.googleapis.com">
<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
<link href="https://fonts.googleapis.com/css2?family=Geist:wght@400;500;600&family=Geist+Mono:wght@400;500&display=swap" rel="stylesheet">
<style>
${css}
:root { color-scheme: light dark; }
* { box-sizing: border-box; }
body { margin: 0; background: var(--anatomy-page); color: var(--anatomy-text); font: 17px/1.6 "Geist", system-ui, -apple-system, "Segoe UI", sans-serif; -webkit-font-smoothing: antialiased; }
main { max-width: 720px; margin: 0 auto; padding: 14vh 24px 10vh; }
h1 { margin: 0 0 16px; color: var(--anatomy-strong); font-size: clamp(2.4rem, 8vw, 3.6rem); line-height: 1.04; letter-spacing: -0.035em; font-weight: 600; }
.lead { margin: 0 0 40px; max-width: 34ch; font-size: 1.15rem; }
code, .mono { font-family: "Geist Mono", ui-monospace, Menlo, Consolas, monospace; }
.tabs { display: flex; gap: 20px; margin-bottom: 10px; }
.tabs button { padding: 4px 0; border: 0; border-bottom: 1px solid transparent; background: none; color: var(--anatomy-muted); font: inherit; font-size: 0.95rem; cursor: pointer; }
.tabs button:hover { color: var(--anatomy-strong); }
.tabs button[aria-selected="true"] { color: var(--anatomy-strong); border-bottom-color: var(--anatomy-strong); }
.cmd { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 14px 16px; background: var(--anatomy-card); border-radius: 10px; box-shadow: var(--anatomy-lift); }
.cmd code { overflow-x: auto; white-space: nowrap; color: var(--anatomy-strong); font-size: 0.95rem; }
.cmd button { flex: none; padding: 6px 14px; border: 0; border-radius: 6px; background: var(--anatomy-strong); color: var(--anatomy-page); font: inherit; font-size: 0.9rem; font-weight: 500; cursor: pointer; }
.cmd button:hover { opacity: 0.85; }
figure { margin: 72px 0; }
figure svg { max-width: 640px; margin: 0 auto; }
.uses { margin: 0; padding: 0; list-style: none; border-top: 1px solid var(--anatomy-faint); }
.uses li { display: flex; justify-content: space-between; gap: 24px; padding: 14px 0; border-bottom: 1px solid var(--anatomy-faint); }
.uses code { color: var(--anatomy-strong); font-size: 0.95rem; }
.uses span { text-align: right; }
footer { margin-top: 56px; font-size: 0.95rem; color: var(--anatomy-muted); }
a { color: var(--anatomy-strong); }
:focus-visible { outline: 2px solid var(--anatomy-strong); outline-offset: 3px; }
@media (max-width: 520px) { .uses li { flex-direction: column; gap: 2px; } .uses span { text-align: left; } }
</style>
</head>
<body class="iso">
<main>
  <h1>Localhost,<br>on the internet.</h1>
  <p class="lead">Install once. Run one command. Share the link.</p>

  <div class="tabs" role="tablist">
    <button role="tab" aria-selected="true" data-os="unix">macOS and Linux</button>
    <button role="tab" aria-selected="false" data-os="win">Windows</button>
  </div>
  <div class="cmd">
    <code id="cmd"></code>
    <button id="copy" type="button">Copy</button>
  </div>

  <figure>${svg}</figure>

  <ul class="uses">
    <li><code>tunnel 3000</code><span>A random link</span></li>
    <li><code>tunnel 3000 love</code><span>Your own name, if it is free</span></li>
    <li><code>tunnel http://localhost:3000</code><span>Full addresses work too</span></li>
  </ul>

  <footer>Open source, GPL-3.0. <a href="https://github.com/humairaambreen/tunnel">GitHub</a></footer>
</main>
<script>
const dark = matchMedia("(prefers-color-scheme: dark)");
const theme = () => document.body.setAttribute("data-theme", dark.matches ? "dark" : "light");
theme(); dark.addEventListener("change", theme);

const cmds = { unix: "curl -fsSL " + location.origin + "/install.sh | sh", win: "irm " + location.origin + "/install.ps1 | iex" };
const out = document.getElementById("cmd");
const tabs = document.querySelectorAll("[data-os]");
function show(os) { out.textContent = cmds[os]; tabs.forEach((t) => t.setAttribute("aria-selected", String(t.dataset.os === os))); }
tabs.forEach((t) => t.addEventListener("click", () => show(t.dataset.os)));
show(/Win/i.test(navigator.platform) ? "win" : "unix");
document.getElementById("copy").addEventListener("click", async (e) => {
  await navigator.clipboard.writeText(out.textContent);
  e.target.textContent = "Copied";
  setTimeout(() => (e.target.textContent = "Copy"), 1500);
});

// The packet goes out, waits, comes back, waits. Smooth, time-based, nothing else.
const packet = document.querySelector('[data-part="packet"]');
const from = ${TRAVEL[0]}, to = ${TRAVEL[1]}, unit = ${JSON.stringify(perUnit)};
const still = matchMedia("(prefers-reduced-motion: reduce)");
const LEG = 2400, WAIT = 700, LOOP = 2 * (LEG + WAIT);
const ease = (t) => t * t * (3 - 2 * t);
function place(x) { packet.setAttribute("transform", "translate(" + (unit[0] * x).toFixed(2) + " " + (unit[1] * x).toFixed(2) + ")"); }
function xAt(ms) {
  const t = ms % LOOP;
  if (t < LEG) return from + (to - from) * ease(t / LEG);
  if (t < LEG + WAIT) return to;
  if (t < 2 * LEG + WAIT) return to - (to - from) * ease((t - LEG - WAIT) / LEG);
  return from;
}
let frame = 0, visible = true;
function tick(now) { place(xAt(now)); frame = visible ? requestAnimationFrame(tick) : 0; }
new IntersectionObserver((e) => { visible = e[e.length - 1].isIntersecting; if (visible && !frame && !still.matches) frame = requestAnimationFrame(tick); }).observe(packet.ownerSVGElement);
place(still.matches ? (from + to) / 2 : from);
if (!still.matches) frame = requestAnimationFrame(tick);
</script>
</body>
</html>
`;
writeFileSync(join(HERE, "..", "public", "index.html"), html);
console.log("wrote public/index.html", html.length, "bytes");
