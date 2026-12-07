import type { CSSProperties } from 'react';
import { fill, paint, type Paint } from '../engine/materials';
import type { Skin, SkinLook } from '../lib/protocol.gen';

const AMOUNTS = ['float', 'glow', 'blur', 'reflection', 'particles'] as const;
const COLORS = ['fill', 'border'] as const;
const KEYS = new Set<string>([...AMOUNTS, ...COLORS]);
const SKIN = new Set(['look', 'states', 'layers', 'shader']);

const isObject = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v);

// fits is a look the catalog allows: known keys, amounts from 0 to 1, colors the browser reads.
function fits(l: unknown): boolean {
  if (l === undefined) return true;
  if (!isObject(l)) return false;
  return Object.entries(l).every(([k, v]) => KEYS.has(k) && ((COLORS as readonly string[]).includes(k)
    ? typeof v === 'string' && CSS.supports('color', v)
    : typeof v === 'number' && v >= 0 && v <= 1));
}

// sound is a skin whose every part the catalog allows; a broken one is not worn at all.
export function sound(s: unknown): s is Skin {
  if (!isObject(s) || !Object.keys(s).every((k) => SKIN.has(k))) return false;
  if (!fits(s.look)) return false;
  if (s.states !== undefined && !(isObject(s.states) && Object.values(s.states).every((l) => l !== undefined && fits(l)))) return false;
  if (s.layers !== undefined && !Array.isArray(s.layers)) return false;
  return s.shader === undefined || typeof s.shader === 'string';
}

// worn is the look a skin gives in a state, its state's over its own; none when the skin is missing, broken or
// gives no look, so the widget wears the theme's plain skin.
export function worn(skin: unknown, state?: string): SkinLook | undefined {
  if (!sound(skin)) return undefined;
  const look = { ...skin.look, ...(state ? skin.states?.[state] : undefined) };
  return Object.keys(look).length ? look : undefined;
}

// materialOf is a look as the engine reads it from the widget's element: its fill, its glow and border as shadows,
// and the amounts of the rest; what the look leaves out stays the plain skin's.
export function materialOf(look: SkinLook): CSSProperties {
  const v: Record<string, string> = {};
  if (look.fill) v['--engine-fill'] = look.fill;
  const glow = look.glow ?? 0;
  const lit = look.border ?? look.fill ?? 'var(--mantine-primary-color-filled)';
  const shadows = [
    glow > 0 && `0 0 ${Math.round(28 * glow)}px ${Math.round(6 * glow)}px color-mix(in srgb, ${lit} ${Math.round(70 * glow)}%, transparent)`,
    look.border && `inset 0 0 0 1px ${look.border}`,
  ].filter(Boolean);
  if (shadows.length) v['--engine-shadow'] = shadows.join(', ');
  if (look.float) v['--engine-float'] = String(look.float);
  if (look.blur) v['--engine-blur'] = String(look.blur);
  if (look.reflection) v['--engine-reflection'] = String(look.reflection);
  if (look.particles) v['--engine-particles'] = String(look.particles);
  return v as CSSProperties;
}

// luminance is the relative luminance of a color by WCAG 2.
function luminance(p: Paint): number {
  const ch = [p.color >> 16, (p.color >> 8) & 255, p.color & 255].map((c) => {
    const s = c / 255;
    return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * ch[0] + 0.7152 * ch[1] + 0.0722 * ch[2];
}

// over lays a color that may show through on an opaque one.
function over(top: Paint, under: Paint): Paint {
  const mix = (sh: number) => Math.round(((top.color >> sh) & 255) * top.alpha + ((under.color >> sh) & 255) * (1 - top.alpha));
  return { color: (mix(16) << 16) | (mix(8) << 8) | mix(0), alpha: 1 };
}

// contrast is the least WCAG contrast of the text of el over the material it wears, on the page behind it.
export function contrast(el: HTMLElement): number {
  const cs = getComputedStyle(el);
  const page = paint(getComputedStyle(document.body).backgroundColor);
  const ground = page && page.alpha > 0 ? over(page, { color: 0xffffff, alpha: 1 }) : { color: 0xffffff, alpha: 1 };
  const f = fill(cs.getPropertyValue('--engine-fill').trim());
  const text = paint(cs.color);
  if (!text || !f) return 21;
  const fore = luminance(over(text, ground));
  return Math.min(...('stops' in f ? f.stops : [f]).map((c) => {
    const back = luminance(over(c, ground));
    return (Math.max(fore, back) + 0.05) / (Math.min(fore, back) + 0.05);
  }));
}
