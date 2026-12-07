import './materials.css';

// Paint is a color of the engine: Pixi's number and its alpha.
export interface Paint { color: number; alpha: number }

// Gradient is a CSS gradient in the box of its surface, from 0 to 1 each way.
export interface Gradient { type: 'linear' | 'radial'; from: [number, number]; to: [number, number]; stops: (Paint & { offset: number })[] }

export type Fill = Paint | Gradient | undefined;

export interface Shadow extends Paint { x: number; y: number; blur: number; spread: number; inset: boolean }

// Skin is what a widget's skin adds to a surface, each from 0 to 1: a lift that floats, a frost, a reflection, particles.
export interface Skin { float: number; frost: number; reflection: number; particles: number }

// Material is how the engine draws a surface, glass how much it blurs the page behind, layer the address of a picture
// laid over its fill; key changes whenever any part of it does.
export interface Material { fill: Fill; radius: number; shadows: Shadow[]; glass: number; alpha: number; skin: Skin; layer?: string; key: string }

// SKIN are the properties a skin's parameters reach the engine by, as numbers a surface does not hand down.
const SKIN = { float: '--engine-float', frost: '--engine-blur', reflection: '--engine-reflection', particles: '--engine-particles' } as const;

for (const name of ['--engine-fill', '--engine-canvas', '--engine-meadow']) {
  try {
    CSS.registerProperty({ name, syntax: '<color> | <image> | none', inherits: false, initialValue: 'none' });
  } catch { /* registered by a module loaded twice */ }
}
for (const [name, initialValue] of [['--engine-radius', '0px'], ['--engine-glass', '0px'], ['--engine-pattern-size', '320px']]) {
  try {
    CSS.registerProperty({ name, syntax: '<length>', inherits: false, initialValue });
  } catch { /* as above */ }
}
for (const name of Object.values(SKIN)) {
  try {
    CSS.registerProperty({ name, syntax: '<number>', inherits: false, initialValue: '0' });
  } catch { /* as above */ }
}

const pen = document.createElement('canvas').getContext('2d', { willReadFrequently: true })!;

// paint is a CSS color as the browser reads it; undefined when it is no color.
export function paint(css: string): Paint | undefined {
  pen.fillStyle = '#010203';
  pen.fillStyle = css;
  const s = String(pen.fillStyle);
  if (s === '#010203' && css.trim() !== '#010203') return undefined;
  if (s.startsWith('#')) return { color: parseInt(s.slice(1, 7), 16), alpha: 1 };
  const rgb = /^rgba?\(([\d.]+),\s*([\d.]+),\s*([\d.]+)(?:,\s*([\d.]+))?\)$/.exec(s);
  if (rgb) return of(+rgb[1], +rgb[2], +rgb[3], rgb[4] === undefined ? 1 : +rgb[4]);
  const srgb = /^color\(srgb ([-\d.e]+) ([-\d.e]+) ([-\d.e]+)(?: \/ ([-\d.e]+))?\)$/.exec(s);
  if (srgb) return of(+srgb[1] * 255, +srgb[2] * 255, +srgb[3] * 255, srgb[4] === undefined ? 1 : +srgb[4]);
  pen.clearRect(0, 0, 1, 1);
  pen.fillRect(0, 0, 1, 1);
  const [r, g, b, a] = pen.getImageData(0, 0, 1, 1).data;
  return of(r, g, b, a / 255);
}

const of = (r: number, g: number, b: number, alpha: number): Paint => {
  const c = (v: number) => Math.round(Math.min(255, Math.max(0, v)));
  return { color: (c(r) << 16) | (c(g) << 8) | c(b), alpha: Math.min(1, Math.max(0, alpha)) };
};

// split cuts a CSS list at its commas, or at its spaces, outside parentheses.
function split(css: string, by: ',' | ' '): string[] {
  const out: string[] = [];
  let depth = 0;
  let from = 0;
  for (let i = 0; i < css.length; i++) {
    const ch = css[i];
    if (ch === '(') depth++;
    else if (ch === ')') depth--;
    else if (depth === 0 && (by === ',' ? ch === ',' : /\s/.test(ch))) {
      out.push(css.slice(from, i).trim());
      from = i + 1;
    }
  }
  out.push(css.slice(from).trim());
  return out.filter(Boolean);
}

const SIDES: Record<string, number> = { top: 0, right: 90, bottom: 180, left: 270, 'top right': 45, 'right top': 45, 'bottom right': 135,
  'right bottom': 135, 'bottom left': 225, 'left bottom': 225, 'top left': 315, 'left top': 315 };
const PLACES: Record<string, number> = { left: 0, top: 0, center: 0.5, right: 1, bottom: 1 };

// angle is a CSS angle in degrees.
function angle(css: string): number | undefined {
  const m = /^(-?[\d.]+)(deg|turn|rad|grad)$/.exec(css);
  if (!m) return css.startsWith('to ') ? SIDES[css.slice(3)] : undefined;
  return +m[1] * { deg: 1, turn: 360, rad: 180 / Math.PI, grad: 0.9 }[m[2] as 'deg'];
}

// gradient reads a linear or radial CSS gradient; a repeating one or another kind is undefined.
export function gradient(css: string): Gradient | undefined {
  const m = /^(linear|radial)-gradient\((.*)\)$/s.exec(css.trim());
  if (!m) return undefined;
  const parts = split(m[2], ',');
  let from: [number, number] = [0.5, 0];
  let to: [number, number] = [0.5, 1];
  const first = parts[0] ?? '';
  const turn = m[1] === 'linear' ? angle(first) : undefined;
  if (turn !== undefined || (m[1] === 'radial' && !paint(split(first, ' ')[0]))) parts.shift();
  if (m[1] === 'linear') {
    const a = ((turn ?? 180) * Math.PI) / 180;
    const len = Math.abs(Math.sin(a)) + Math.abs(Math.cos(a));
    const [dx, dy] = [(Math.sin(a) * len) / 2, (-Math.cos(a) * len) / 2];
    from = [0.5 - dx, 0.5 - dy];
    to = [0.5 + dx, 0.5 + dy];
  } else {
    const at = /(?:^| )at (.+)$/.exec(first)?.[1];
    const xy = at ? split(at, ' ').map((p) => (p.endsWith('%') ? parseFloat(p) / 100 : PLACES[p] ?? 0.5)) : [0.5, 0.5];
    from = [xy[0] ?? 0.5, xy[1] ?? 0.5];
    to = from;
  }
  const stops: (Paint & { offset: number | undefined })[] = [];
  for (const p of parts) {
    const words = split(p, ' ');
    const at = words.length > 1 && words[words.length - 1].endsWith('%') ? parseFloat(words.pop()!) / 100 : undefined;
    const c = paint(words.join(' '));
    if (c) stops.push({ ...c, offset: at });
  }
  if (stops.length === 0) return undefined;
  stops[0].offset ??= 0;
  stops[stops.length - 1].offset ??= 1;
  for (let i = 1; i < stops.length - 1; i++) {
    if (stops[i].offset !== undefined) continue;
    let j = i;
    while (stops[j].offset === undefined) j++;
    const a = stops[i - 1].offset!;
    stops[i].offset = a + (stops[j].offset! - a) / (j - i + 1);
  }
  // A clear stop takes the color of its neighbour, as CSS mixes premultiplied: no grey between a color and clear.
  stops.forEach((s, i) => {
    if (s.alpha > 0) return;
    const near = stops.slice(i + 1).find((n) => n.alpha > 0) ?? stops.slice(0, i).reverse().find((n) => n.alpha > 0);
    if (near) s.color = near.color;
  });
  return { type: m[1] as Gradient['type'], from, to, stops: stops.map((s) => ({ ...s, offset: Math.min(1, Math.max(0, s.offset!)) })) };
}

// fill is what a fill property holds: a color, a gradient, or nothing to draw.
export function fill(css: string): Fill {
  if (!css || css === 'none') return undefined;
  return css.includes('gradient(') ? gradient(css) : paint(css);
}

let probe: HTMLElement | undefined;
const shadowsOf = new Map<string, Shadow[]>();

// shadows reads a box-shadow list by the browser's own reading of it, its lengths in pixels.
export function shadows(css: string): Shadow[] {
  if (!css || css === 'none') return [];
  const known = shadowsOf.get(css);
  if (known) return known;
  if (!probe) {
    probe = document.createElement('div');
    probe.hidden = true;
    probe.dataset.engineProbe = '';
    document.head.appendChild(probe);
  }
  probe.style.boxShadow = '';
  probe.style.boxShadow = css;
  const out: Shadow[] = [];
  for (const layer of split(getComputedStyle(probe).boxShadow, ',')) {
    const m = /^(.*?)\s*(-?[\d.e]+)px\s+(-?[\d.e]+)px\s+(-?[\d.e]+)px\s+(-?[\d.e]+)px(\s+inset)?$/.exec(layer);
    const c = m && paint(m[1] || 'black');
    if (m && c && c.alpha > 0) out.push({ ...c, x: +m[2], y: +m[3], blur: +m[4], spread: +m[5], inset: !!m[6] });
  }
  if (shadowsOf.size > 200) shadowsOf.clear();
  shadowsOf.set(css, out);
  return out;
}

const fillsOf = new Map<string, Fill>();

// cached reads a fill once for its text.
export function cachedFill(css: string): Fill {
  if (!fillsOf.has(css)) {
    if (fillsOf.size > 200) fillsOf.clear();
    fillsOf.set(css, fill(css));
  }
  return fillsOf.get(css);
}

// material reads the material of a surface from its computed style; undefined when it draws nothing.
export function material(el: Element): Material | undefined {
  const cs = getComputedStyle(el);
  const fillCss = cs.getPropertyValue('--engine-fill').trim();
  const shadowCss = cs.getPropertyValue('--engine-shadow').trim();
  const f = cachedFill(fillCss);
  const s = shadows(shadowCss);
  if (!f && s.length === 0) return undefined;
  const radius = parseFloat(cs.getPropertyValue('--engine-radius')) || 0;
  const glass = parseFloat(cs.getPropertyValue('--engine-glass')) || 0;
  const alpha = parseFloat(cs.opacity);
  const amount = (name: string) => Math.min(1, Math.max(0, parseFloat(cs.getPropertyValue(name)) || 0));
  const skin = { float: amount(SKIN.float), frost: amount(SKIN.frost), reflection: amount(SKIN.reflection), particles: amount(SKIN.particles) };
  const layer = (el as HTMLElement).dataset.layer || undefined;
  const key = `${fillCss}|${radius}|${shadowCss}|${glass}|${alpha}|${Object.values(skin).join(',')}|${layer ?? ''}`;
  return { fill: f, radius, shadows: s, glass, alpha: Number.isNaN(alpha) ? 1 : alpha, skin, layer, key };
}
