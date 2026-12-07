import { FillGradient, type Graphics } from 'pixi.js';
import type { Fill, Gradient, Material, Paint, Shadow } from './materials';

export interface Rect { x: number; y: number; w: number; h: number }

const gradients = new Map<Gradient, FillGradient>();

// forget lets the textures of the gradients go, as a new theme or a lost context needs.
export function forget() {
  gradients.forEach((g) => g.destroy());
  gradients.clear();
}

const rgba = (p: Paint) => [((p.color >> 16) & 255) / 255, ((p.color >> 8) & 255) / 255, (p.color & 255) / 255, p.alpha];

// style is a fill as Pixi takes it; a gradient is made once for the reading the materials cache.
function style(f: Exclude<Fill, undefined>): Paint | FillGradient {
  if (!('stops' in f)) return f;
  let g = gradients.get(f);
  if (!g) {
    const colorStops = f.stops.map((s) => ({ offset: s.offset, color: rgba(s) }));
    g = f.type === 'linear'
      ? new FillGradient({ type: 'linear', start: { x: f.from[0], y: f.from[1] }, end: { x: f.to[0], y: f.to[1] }, colorStops, textureSpace: 'local' })
      : new FillGradient({ type: 'radial', center: { x: f.from[0], y: f.from[1] }, innerRadius: 0, outerCenter: { x: f.from[0], y: f.from[1] },
        outerRadius: 0.71, colorStops, textureSpace: 'local' });
    gradients.set(f, g);
  }
  return g;
}

// fillRect fills a rect with a fill.
export function fillRect(g: Graphics, r: Rect, f: Fill) {
  if (f) g.rect(r.x, r.y, r.w, r.h).fill(style(f));
}

// outer draws a shadow outside the surface as rings of its blur. Under a fill that is not opaque the surface is cut
// out, as CSS does; a ring that does not hold the whole surface is then left out.
function outer(g: Graphics, r: Rect, radius: number, s: Shadow, opaque: boolean) {
  const steps = s.blur > 0 ? Math.min(8, Math.max(2, Math.ceil(s.blur / 3))) : 1;
  for (let i = 0; i < steps; i++) {
    const grow = s.blur > 0 ? s.spread + s.blur / 2 - (s.blur * i) / steps : s.spread;
    if (r.w + 2 * grow <= 0 || r.h + 2 * grow <= 0) continue;
    const holds = grow >= Math.abs(s.x) && grow >= Math.abs(s.y);
    if (!opaque && !holds) continue;
    g.roundRect(r.x + s.x - grow, r.y + s.y - grow, r.w + 2 * grow, r.h + 2 * grow, Math.max(0, radius + grow))
      .fill({ color: s.color, alpha: s.alpha / steps });
    if (!opaque) g.roundRect(r.x, r.y, r.w, r.h, radius).cut();
  }
}

// opaque is a fill nothing shows through.
const opaque = (f: Fill) => !!f && ('stops' in f ? f.stops.every((s) => s.alpha >= 1) : f.alpha >= 1);

// surface draws a surface at its rect: its outer shadows, its fill, then its inner edges.
export function surface(g: Graphics, r: Rect, m: Material) {
  g.clear();
  const radius = Math.min(m.radius, r.w / 2, r.h / 2);
  const solid = opaque(m.fill) && m.alpha >= 1;
  for (const s of m.shadows) if (!s.inset) outer(g, r, radius, s, solid);
  if (m.fill) g.roundRect(r.x, r.y, r.w, r.h, radius).fill(style(m.fill));
  for (const s of m.shadows) {
    if (!s.inset) continue;
    const width = Math.max(1, s.spread, Math.abs(s.x), Math.abs(s.y));
    g.roundRect(r.x, r.y, r.w, r.h, radius).stroke({ width, color: s.color, alpha: s.alpha, alignment: 1 });
  }
}
