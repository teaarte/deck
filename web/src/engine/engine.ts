import { autoDetectRenderer, Container, Graphics, Sprite, Texture, Ticker, TilingSprite, type Renderer, type WebGPURenderer } from 'pixi.js';
import 'pixi.js/graphics';
import 'pixi.js/sprite-tiling';
// deck's CSP has no unsafe-eval: Pixi's renderers need their eval-free shader sync.
import 'pixi.js/unsafe-eval';
import { fillRect, forget, surface, type Rect } from './draw';
import { cachedFill, material, type Skin } from './materials';

// A screen change lasts FULL ms, or QUICK under reduced motion; surfaces come and go over it.
export const FULL = 260;
export const QUICK = 100;

interface Drawn { g: Graphics; key: string; born: number; alpha: number; skin?: Skin; rect?: Rect; dots?: Graphics; phase: number }
interface Leaving { g: Graphics; from: number; alpha: number }

// The canvas says how the engine runs, for the owner's tools and the browser flows: its renderer, frames drawn,
// transitions, and the rects of the surfaces it drew last.
type Canvas = HTMLCanvasElement & { drawn?: (Rect & { kind: string })[] };

let started = false;
let renderer: Renderer | undefined;
let lost = false;
const stage = new Container();
const ground = new Graphics();
const meadow = new Graphics();
const art = new Container();
const layer = new Container({ sortableChildren: true });
const fading = new Container();
stage.addChild(ground, meadow, art, layer, fading);
const ticker = new Ticker();
ticker.autoStart = false;
const surfaces = new Map<Element, Drawn>();
let leaving: Leaving[] = [];
let dirty = true;
let groundKey = '';
let frames = 0;
let transitions = 0;
let moveFrom = 0;
let moveFor = 0;
let pictures: { wide?: Texture; tile?: Texture } = {};

const quiet = () => document.documentElement.dataset.deckMotion === 'off' || matchMedia('(prefers-reduced-motion: reduce)').matches;
const contrast = matchMedia('(prefers-contrast: more)');
const canvas = () => renderer?.canvas as Canvas | undefined;

// wake asks for a frame: the ticker runs until nothing moves, and never while the page is hidden.
function wake() {
  dirty = true;
  if (renderer && !document.hidden && !ticker.started) {
    ticker.start();
    if (canvas()) canvas()!.dataset.ticking = '';
  }
}

function sleep() {
  ticker.stop();
  delete canvas()?.dataset.ticking;
}

// related is an element that is a surface or holds one: its motion moves what the engine draws.
const related = (t: unknown) => t instanceof Element && (t.hasAttribute('data-surface') || !!t.querySelector('[data-surface]'));

// moving is a CSS animation or transition running on a surface or around one.
const moving = () => document.getAnimations().some((a) => a.playState === 'running' && related((a.effect as KeyframeEffect | null)?.target));

// back draws the theme's background: the canvas, the meadow at the foot, the picture wide and the pattern.
function back(): boolean {
  const root = getComputedStyle(document.documentElement);
  const fill = root.getPropertyValue('--engine-canvas').trim();
  const foot = root.getPropertyValue('--engine-meadow').trim();
  const size = parseFloat(root.getPropertyValue('--engine-pattern-size')) || 320;
  const { innerWidth: w, innerHeight: h } = window;
  const key = [fill, foot, size, w, h, pictures.wide?.uid, pictures.tile?.uid, contrast.matches].join('|');
  if (key === groundKey) return false;
  groundKey = key;
  ground.clear();
  fillRect(ground, { x: 0, y: 0, w, h }, cachedFill(fill));
  meadow.clear();
  fillRect(meadow, { x: 0, y: Math.max(0, h - 300), w, h: Math.min(h, 300) }, cachedFill(foot));
  art.removeChildren().forEach((c) => c.destroy());
  if (contrast.matches) return true;
  if (pictures.wide) {
    const s = new Sprite(pictures.wide);
    const k = Math.max(w / s.texture.width, h / s.texture.height);
    s.scale.set(k);
    s.position.set((w - s.texture.width * k) / 2, (h - s.texture.height * k) / 2);
    art.addChild(s);
  }
  if (pictures.tile) {
    const t = new TilingSprite({ texture: pictures.tile, width: w, height: h });
    t.tileScale.set(size / pictures.tile.width);
    art.addChild(t);
  }
  return true;
}

// sync follows the surfaces of the page: new ones come in, gone ones fade out, moved or changed ones are drawn again.
function sync(now: number): boolean {
  let changed = back();
  const seen = new Set<Element>();
  const drawn: (Rect & { kind: string })[] = [];
  const { innerWidth: vw, innerHeight: vh } = window;
  document.querySelectorAll('[data-surface]').forEach((el, i) => {
    const b = el.getBoundingClientRect();
    if (b.width < 1 || b.height < 1 || b.bottom < -64 || b.top > vh + 64 || b.right < -64 || b.left > vw + 64) return;
    const m = material(el);
    if (!m) return;
    const r = { x: b.left, y: b.top, w: b.width, h: b.height };
    const key = `${r.x},${r.y},${r.w},${r.h}|${m.key}`;
    seen.add(el);
    drawn.push({ ...r, kind: (el as HTMLElement).dataset.surface ?? '' });
    let d = surfaces.get(el);
    if (!d) {
      d = { g: new Graphics(), key: '', born: now, alpha: m.alpha, phase: Math.random() * Math.PI * 2 };
      d.g.alpha = 0;
      surfaces.set(el, d);
      layer.addChild(d.g);
    }
    d.g.zIndex = i;
    d.alpha = m.alpha;
    if (d.key !== key) {
      surface(d.g, r, m);
      d.key = key;
      d.skin = m.skin;
      d.rect = r;
      skinned(d, quiet() ? 0 : now);
      changed = true;
    }
  });
  for (const [el, d] of surfaces) {
    if (seen.has(el)) continue;
    surfaces.delete(el);
    layer.removeChild(d.g);
    fading.addChild(d.g);
    leaving.push({ g: d.g, from: now, alpha: d.g.alpha });
    changed = true;
  }
  const c = canvas();
  if (c) c.drawn = drawn;
  return changed;
}

// skinned moves what a skin makes live at the time now: the lift of its float and its particles rising.
function skinned(d: Drawn, now: number) {
  const { skin, rect } = d;
  if (!skin || !rect) return;
  d.g.y = -3 * skin.float + (now ? Math.sin(now / 900 + d.phase) * 2 * skin.float : 0);
  const n = Math.round(14 * skin.particles);
  if (!n) {
    d.dots?.clear();
    return;
  }
  if (!d.dots) d.g.addChild((d.dots = new Graphics()));
  d.dots.clear();
  for (let i = 0; i < n; i++) {
    const a = ((i * 0.618034 + d.phase) % 1 + 1) % 1;
    const b = ((i * 0.381966 + d.phase * 0.7) % 1 + 1) % 1;
    const y = (((b - now / (9000 + 4000 * a)) % 1) + 1) % 1;
    const edge = Math.min(1, y * 5, (1 - y) * 5);
    d.dots.circle(rect.x + 6 + a * (rect.w - 12), rect.y + 6 + y * (rect.h - 12), 1.2 + 1.6 * b)
      .fill({ color: 0xffffff, alpha: 0.55 * skin.particles * edge });
  }
}

// living are the surfaces a skin moves: none under reduced motion, where frames stand still.
const living = () => !quiet() && [...surfaces.values()].some((d) => d.skin && (d.skin.float > 0 || d.skin.particles > 0));

// fade moves the alpha of surfaces coming and going over the length of a screen change; true while any moves.
function fade(now: number): boolean {
  const span = quiet() ? QUICK : FULL;
  let busy = false;
  for (const d of surfaces.values()) {
    const a = d.alpha * Math.min(1, (now - d.born) / span);
    if (a !== d.g.alpha) {
      d.g.alpha = a;
      busy = true;
    }
  }
  leaving = leaving.filter((l) => {
    const left = 1 - (now - l.from) / span;
    if (left > 0) {
      l.g.alpha = l.alpha * left;
      return true;
    }
    l.g.destroy({ children: true });
    return false;
  });
  return busy || leaving.length > 0;
}

function frame() {
  if (!renderer || document.hidden) return sleep();
  const now = performance.now();
  const css = moving();
  const changed = dirty || css ? sync(now) : false;
  dirty = false;
  const busy = fade(now);
  const alive = living();
  if (alive) surfaces.forEach((d) => skinned(d, now));
  const turning = moveFor > 0 && now - moveFrom < moveFor;
  const c = canvas()!;
  if ((changed || busy || turning || alive) && !lost) {
    renderer.render(stage);
    c.dataset.frames = String(++frames);
  }
  if (moveFor > 0 && !turning && !busy) {
    c.dataset.took = String(Math.round(now - moveFrom));
    moveFor = 0;
    delete c.dataset.moving;
  }
  if (!css && !busy && !turning && !alive && !dirty) sleep();
}
ticker.add(frame);

// move starts a screen change: what leaves fades out, what comes fades in.
function move() {
  moveFrom = performance.now();
  moveFor = quiet() ? QUICK : FULL;
  const c = canvas();
  if (c) {
    c.dataset.transitions = String(++transitions);
    c.dataset.transition = String(moveFor);
    c.dataset.moving = '';
  }
  wake();
}

async function begin() {
  const r = await autoDetectRenderer({
    preference: ['webgpu', 'webgl'], skipExtensionImports: true, backgroundAlpha: 0, antialias: true,
    resolution: devicePixelRatio, autoDensity: true, width: innerWidth, height: innerHeight,
  });
  renderer = r;
  const c = r.canvas as Canvas;
  c.dataset.engine = r.name === 'webgpu' ? 'webgpu' : 'webgl2';
  c.setAttribute('aria-hidden', 'true');
  Object.assign(c.style, { position: 'fixed', inset: '0', zIndex: '-1', pointerEvents: 'none' });
  document.querySelectorAll('canvas[data-engine]').forEach((old) => old.remove());
  document.body.prepend(c);
  c.addEventListener('webglcontextlost', () => { lost = true; });
  c.addEventListener('webglcontextrestored', () => {
    lost = false;
    groundKey = '';
    surfaces.forEach((d) => { d.key = ''; });
    wake();
  });
  if (r.name === 'webgpu') {
    void (r as WebGPURenderer).gpu.device.lost.then((info) => {
      if (info.reason !== 'destroyed') restart();
    });
  }
  groundKey = '';
  wake();
}

// restart makes the renderer again after its GPU device is lost, keeping one canvas.
function restart() {
  const was = renderer;
  renderer = undefined;
  surfaces.forEach((d) => d.g.destroy({ children: true }));
  surfaces.clear();
  forget();
  was?.destroy({ removeView: true });
  void begin().catch((e) => console.warn('deck engine:', e));
}

// startEngine puts the one canvas under the whole frame once and follows the page from then on; a device without
// WebGPU or WebGL2 keeps the HTML alone.
export function startEngine() {
  if (started) return;
  started = true;
  const sizes = new ResizeObserver(wake);
  sizes.observe(document.documentElement);
  const theme = new MutationObserver(wake);
  theme.observe(document.head, { childList: true, subtree: true, characterData: true });
  theme.observe(document.documentElement, { attributes: true });
  const observed = new Set<Element>();
  new MutationObserver(() => {
    observed.forEach((el) => {
      if (el.isConnected) return;
      sizes.unobserve(el);
      observed.delete(el);
    });
    document.querySelectorAll('[data-surface]').forEach((el) => {
      if (!observed.has(el)) sizes.observe(el);
      observed.add(el);
    });
    wake();
  }).observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ['data-surface', 'data-cover', 'data-big', 'data-plain', 'data-waits', 'style'] });
  const near = (e: Event) => { if (related(e.target) || (e.target instanceof Element && e.target.closest('[data-surface]'))) wake(); };
  document.addEventListener('scroll', wake, { capture: true, passive: true });
  document.addEventListener('transitionrun', near, true);
  document.addEventListener('animationstart', near, true);
  document.addEventListener('pointerover', near, { capture: true, passive: true });
  window.addEventListener('resize', () => {
    renderer?.resize(innerWidth, innerHeight);
    wake();
  });
  window.addEventListener('hashchange', move);
  document.addEventListener('visibilitychange', () => (document.hidden ? sleep() : wake()));
  contrast.addEventListener('change', wake);
  void begin().catch((e) => console.warn('deck engine:', e));
}

// load reads a picture into a texture.
async function load(url: string): Promise<Texture> {
  const img = new Image();
  img.src = url;
  await img.decode();
  return Texture.from(img);
}

let asked = 0;

// setPictures puts the theme's pictures behind everything: wide covers the page, tile repeats.
export async function setPictures(wide?: string, tile?: string) {
  const n = ++asked;
  const [w, t] = await Promise.all([wide ? load(wide) : undefined, tile ? load(tile) : undefined]);
  if (n !== asked) return;
  const old = pictures;
  pictures = { wide: w, tile: t };
  groundKey = '';
  art.removeChildren().forEach((c) => c.destroy());
  old.wide?.destroy(true);
  old.tile?.destroy(true);
  wake();
}
