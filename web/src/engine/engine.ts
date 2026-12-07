import { autoDetectRenderer, BlurFilter, Container, Graphics, Rectangle, RenderTexture, Sprite, Texture, Ticker, TilingSprite, type Renderer,
  type WebGPURenderer } from 'pixi.js';
import 'pixi.js/filters';
import 'pixi.js/graphics';
import 'pixi.js/sprite-tiling';
// deck's CSP has no unsafe-eval: Pixi's renderers need their eval-free shader sync.
import 'pixi.js/unsafe-eval';
import { fillRect, forget, surface, type Rect } from './draw';
import { cachedFill, material, type Skin } from './materials';

// A screen change lasts FULL ms, surfaces coming and going over it; under reduced motion it is a cut of QUICK ms.
export const FULL = 260;
export const QUICK = 0;

// A surface with blur has its glass: the page behind it blurred, cut to its shape. Its look and its glass are baked:
// rendered once into a texture, again only when the surface changes; a float moves the texture, dots lie over it.
interface Drawn { g: Graphics; key: string; born: number; alpha: number; skin?: Skin; rect?: Rect; dots?: Graphics; phase: number; glass?: Container;
  glassKey?: string; lift: number; turn?: Turn }
// Turn is the rotation of a surface's card about its center, as CSS rotates the HTML over it.
interface Turn { a: number; x: number; y: number }
interface Leaving { g: Graphics; from: number; alpha: number }

// The canvas says how the engine runs, for the owner's tools and the browser flows: its renderer, frames drawn,
// transitions, the theme's pictures, and the surfaces it drew last with their materials.
type Seen = Rect & { kind: string; fill: string; radius: number; blur: number; turn: number; layer: string };
type Canvas = HTMLCanvasElement & { drawn?: Seen[]; built?: number };

let started = false;
let renderer: Renderer | undefined;
let lost = false;
const stage = new Container();
const ground = new Graphics();
const meadow = new Graphics();
const art = new Container();
const back = new Container();
back.addChild(ground, meadow, art);
const glasses = new Container();
const layer = new Container({ sortableChildren: true });
const fading = new Container();
stage.addChild(back, glasses, layer, fading);
// behind is the page behind the surfaces drawn once, which the glass of a surface blurs.
let behind: RenderTexture | undefined;
let behindDirty = true;
const ticker = new Ticker();
ticker.autoStart = false;
const surfaces = new Map<Element, Drawn>();
let leaving: Leaving[] = [];
let dirty = true;
let groundKey = '';
let frames = 0;
// built counts the surfaces drawn again; a turn, a float or a fade draws none.
let built = 0;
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

// turns are the rotations CSS animates now on surfaces or around them, by the element turned.
function turns(): Map<Element, Turn> {
  const out = new Map<Element, Turn>();
  for (const an of document.getAnimations()) {
    const t = (an.effect as KeyframeEffect | null)?.target;
    if (an.playState !== 'running' || !t || out.has(t) || !related(t)) continue;
    const m = /^(-?[\d.e]+)deg$/.exec(getComputedStyle(t).rotate);
    if (!m || +m[1] === 0) continue;
    const b = t.getBoundingClientRect();
    out.set(t, { a: (+m[1] * Math.PI) / 180, x: b.left + b.width / 2, y: b.top + b.height / 2 });
  }
  return out;
}

// upright is the rect of a surface before the turn of its card: its laid-out size about its center turned back.
function upright(el: Element, b: DOMRect, turned: Map<Element, Turn>): [Rect, Turn | undefined] {
  let t: Turn | undefined;
  for (let p: Element | null = el; p && !t; p = p.parentElement) t = turned.get(p);
  if (!t || !(el instanceof HTMLElement)) return [{ x: b.left, y: b.top, w: b.width, h: b.height }, undefined];
  const [dx, dy] = [b.left + b.width / 2 - t.x, b.top + b.height / 2 - t.y];
  const [cos, sin] = [Math.cos(-t.a), Math.sin(-t.a)];
  const near = (v: number) => Math.round(v * 4) / 4;
  const [w, h] = [el.offsetWidth, el.offsetHeight];
  return [{ x: near(t.x + dx * cos - dy * sin - w / 2), y: near(t.y + dx * sin + dy * cos - h / 2), w, h }, t];
}

// place sets a surface's texture, dots and glass where its card stands: turned with it, lifted by its float.
function place(d: Drawn) {
  const t = d.turn ?? { a: 0, x: 0, y: 0 };
  for (const c of [d.g, d.dots, d.glass]) {
    if (!c) continue;
    c.pivot.set(t.x, t.y);
    c.position.set(t.x, t.y + (c === d.glass ? 0 : d.lift));
    c.rotation = t.a;
  }
}

// back draws the theme's background: the canvas, the meadow at the foot, the picture wide and the pattern.
function drawBack(): boolean {
  const root = getComputedStyle(document.documentElement);
  const fill = root.getPropertyValue('--engine-canvas').trim();
  const foot = root.getPropertyValue('--engine-meadow').trim();
  const size = parseFloat(root.getPropertyValue('--engine-pattern-size')) || 320;
  const { innerWidth: w, innerHeight: h } = window;
  const key = [fill, foot, size, w, h, pictures.wide?.uid, pictures.tile?.uid, contrast.matches].join('|');
  if (key === groundKey) return false;
  groundKey = key;
  behindDirty = true;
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
  let changed = drawBack();
  const seen = new Set<Element>();
  const drawn: Seen[] = [];
  const { innerWidth: vw, innerHeight: vh } = window;
  const still = quiet();
  const turned = turns();
  document.querySelectorAll('[data-surface]').forEach((el, i) => {
    const b = el.getBoundingClientRect();
    if (b.width < 1 || b.height < 1 || b.bottom < -64 || b.top > vh + 64 || b.right < -64 || b.left > vw + 64) return;
    const m = material(el);
    if (!m) return;
    const [r, turn] = upright(el, b, turned);
    const laid = m.layer ? picture(m.layer) : undefined;
    const key = `${r.x},${r.y},${r.w},${r.h}|${m.key}|${laid ? 'laid' : ''}`;
    seen.add(el);
    drawn.push({ ...r, kind: (el as HTMLElement).dataset.surface ?? '', fill: m.key.split('|')[0], radius: m.radius, blur: m.glass, turn: turn?.a ?? 0,
      layer: laid ? m.layer! : '' });
    let d = surfaces.get(el);
    if (!d) {
      d = { g: new Graphics(), key: '', born: now, alpha: m.alpha, phase: Math.random() * Math.PI * 2, lift: 0 };
      d.g.alpha = 0;
      surfaces.set(el, d);
      layer.addChild(d.g);
    }
    d.g.zIndex = i;
    d.alpha = m.alpha;
    if (d.dots) d.dots.zIndex = i + 0.5;
    if (d.key !== key) {
      surface(d.g, r, m, laid);
      if (d.g.isCachedAsTexture) d.g.updateCacheTexture();
      else d.g.cacheAsTexture(true);
      d.key = key;
      d.skin = m.skin;
      d.rect = r;
      skinned(d, still ? 0 : now);
      changed = true;
      built++;
    }
    const glassKey = m.glass > 0 ? `${key}|${groundKey}` : '';
    if (d.glassKey !== glassKey) {
      unglass(d);
      if (glassKey) d.glass = glass(r, m.radius, m.glass);
      d.glassKey = glassKey;
      place(d);
      changed = true;
    }
    if (turn?.a !== d.turn?.a || turn?.x !== d.turn?.x || turn?.y !== d.turn?.y) {
      d.turn = turn;
      place(d);
      changed = true;
    }
  });
  for (const [el, d] of surfaces) {
    if (seen.has(el)) continue;
    unglass(d);
    d.dots?.destroy();
    surfaces.delete(el);
    layer.removeChild(d.g);
    fading.addChild(d.g);
    leaving.push({ g: d.g, from: now, alpha: d.g.alpha });
    changed = true;
  }
  const c = canvas();
  if (c) {
    c.drawn = drawn;
    c.built = built;
  }
  return changed;
}

// skinned moves what a skin makes live at the time now: the lift of its float and its particles rising.
function skinned(d: Drawn, now: number) {
  const { skin, rect } = d;
  if (!skin || !rect) return;
  d.lift = -3 * skin.float + (now ? Math.sin(now / 900 + d.phase) * 2 * skin.float : 0);
  const n = Math.round(14 * skin.particles);
  if (!n) {
    d.dots?.clear();
    return place(d);
  }
  if (!d.dots) layer.addChild((d.dots = new Graphics()));
  d.dots.zIndex = d.g.zIndex + 0.5;
  d.dots.alpha = d.g.alpha;
  place(d);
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

// moves says a skin moves the surface: never under reduced motion, where frames stand still.
const moves = (d: Drawn, still: boolean) => !still && !!d.skin && (d.skin.float > 0 || d.skin.particles > 0);

// glass is the page behind a rect blurred, cut to the rect's shape; it reads behind as the next frame draws it.
function glass(r: Rect, radius: number, blur: number): Container {
  if (!behind) behind = RenderTexture.create({ width: innerWidth, height: innerHeight, resolution: 1 });
  const pad = blur * 2;
  const x = Math.max(0, r.x - pad);
  const y = Math.max(0, r.y - pad);
  const w = Math.max(1, Math.min(behind.width, r.x + r.w + pad) - x);
  const h = Math.max(1, Math.min(behind.height, r.y + r.h + pad) - y);
  const c = new Container();
  const picture = new Sprite(new Texture({ source: behind.source, frame: new Rectangle(Math.min(x, behind.width - 1), Math.min(y, behind.height - 1), w, h) }));
  picture.position.set(x, y);
  picture.filters = [new BlurFilter({ strength: blur, quality: 3 })];
  const shape = new Graphics().roundRect(r.x, r.y, r.w, r.h, Math.min(radius, r.w / 2, r.h / 2)).fill(0xffffff);
  picture.mask = shape;
  c.addChild(picture, shape);
  c.alpha = 0;
  c.cacheAsTexture(true);
  glasses.addChild(c);
  return c;
}

function unglass(d: Drawn) {
  if (!d.glass) return;
  const picture = d.glass.children[0] as Sprite | undefined;
  picture?.texture.destroy(false);
  d.glass.destroy({ children: true });
  d.glass = undefined;
  d.glassKey = undefined;
}

// fade moves the alpha of surfaces coming and going over the length of a screen change; true while any moves.
function fade(now: number): boolean {
  const span = quiet() ? QUICK : FULL;
  let busy = false;
  for (const d of surfaces.values()) {
    const a = d.alpha * (span ? Math.min(1, (now - d.born) / span) : 1);
    if (d.glass) d.glass.alpha = a;
    if (a !== d.g.alpha) {
      d.g.alpha = a;
      if (d.dots) d.dots.alpha = a;
      busy = true;
    }
  }
  leaving = leaving.filter((l) => {
    const left = span ? 1 - (now - l.from) / span : 0;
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
  const still = quiet();
  let alive = false;
  surfaces.forEach((d) => {
    if (!moves(d, still)) return;
    skinned(d, now);
    alive = true;
  });
  const turning = moveFor > 0 && now - moveFrom < moveFor;
  const c = canvas()!;
  if ((changed || busy || turning || alive) && !lost) {
    if (behind && behindDirty) {
      renderer.render({ container: back, target: behind, clear: true });
      behindDirty = false;
    }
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

// move starts a screen change: what leaves fades out, what comes fades in; a cut ends as it starts.
function move() {
  moveFrom = performance.now();
  moveFor = quiet() ? QUICK : FULL;
  const c = canvas();
  if (c) {
    c.dataset.transitions = String(++transitions);
    c.dataset.transition = String(moveFor);
    if (moveFor) c.dataset.moving = '';
    else c.dataset.took = '0';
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
  c.dataset.pictures = [pictures.wide && 'wide', pictures.tile && 'tile'].filter(Boolean).join(' ');
  c.setAttribute('aria-hidden', 'true');
  Object.assign(c.style, { position: 'fixed', inset: '0', zIndex: '-1', pointerEvents: 'none' });
  document.querySelectorAll('canvas[data-engine]').forEach((old) => old.remove());
  document.body.prepend(c);
  c.addEventListener('webglcontextlost', () => { lost = true; });
  c.addEventListener('webglcontextrestored', () => {
    lost = false;
    groundKey = '';
    behindDirty = true;
    surfaces.forEach((d) => {
      d.key = '';
      d.glassKey = undefined;
    });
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
  surfaces.forEach((d) => {
    unglass(d);
    d.dots?.destroy();
    d.g.destroy({ children: true });
  });
  surfaces.clear();
  behind?.destroy(true);
  behind = undefined;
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
  }).observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ['data-surface', 'data-layer', 'data-cover', 'data-big', 'data-plain', 'data-waits', 'style'] });
  const near = (e: Event) => { if (related(e.target) || (e.target instanceof Element && e.target.closest('[data-surface]'))) wake(); };
  document.addEventListener('scroll', wake, { capture: true, passive: true });
  document.addEventListener('transitionrun', near, true);
  document.addEventListener('animationstart', near, true);
  document.addEventListener('animationcancel', near, true);
  document.addEventListener('animationend', near, true);
  document.addEventListener('pointerover', near, { capture: true, passive: true });
  window.addEventListener('resize', () => {
    renderer?.resize(innerWidth, innerHeight);
    behind?.resize(innerWidth, innerHeight);
    behindDirty = true;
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
// layers are the pictures of widgets' skins by their address, undefined while one loads.
const layers = new Map<string, Texture | undefined>();

// picture is the texture of a skin's picture, loaded once; the surfaces wearing it are drawn again when it comes.
function picture(url: string): Texture | undefined {
  if (layers.has(url)) return layers.get(url);
  layers.set(url, undefined);
  load(url).then((t) => {
    layers.set(url, t);
    wake();
  }, (e) => console.warn('deck engine:', url, e));
  return undefined;
}

// setPictures puts the theme's pictures behind everything: wide covers the page, tile repeats.
export async function setPictures(wide?: string, tile?: string) {
  const n = ++asked;
  const [w, t] = await Promise.all([wide ? load(wide) : undefined, tile ? load(tile) : undefined]);
  if (n !== asked) return;
  const old = pictures;
  pictures = { wide: w, tile: t };
  const c = canvas();
  if (c) c.dataset.pictures = [w && 'wide', t && 'tile'].filter(Boolean).join(' ');
  groundKey = '';
  art.removeChildren().forEach((c) => c.destroy());
  old.wide?.destroy(true);
  old.tile?.destroy(true);
  wake();
}
