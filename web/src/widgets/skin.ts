import { colors, paint, type Paint } from './paint';
import type { Skin, SkinLook } from '../lib/protocol.gen';

const COLORS = ['fill', 'border'] as const;

// worn is the look a skin gives in a state, its state's over its own; none when the skin is missing, gives no look
// or a color the browser cannot read, so the widget wears the theme's plain skin. deck checked the rest of its shape.
export function worn(skin: Skin | undefined, state?: string): SkinLook | undefined {
  const look: SkinLook = { ...skin?.look, ...(state ? skin?.states?.[state] : undefined) };
  if (!Object.keys(look).length) return undefined;
  return COLORS.every((k) => look[k] === undefined || CSS.supports('color', look[k])) ? look : undefined;
}

// materialOf is a look worn by CSS on the widget's element: its fill, its glow and border as shadows, its float a shadow
// below as of a lift, its blur a frost over the fill; reflection and particles are a level this client skips.
export function materialOf(look: SkinLook): Record<string, string> {
  const v: Record<string, string> = {};
  if (look.fill) v['--surface-fill'] = look.fill;
  const glow = look.glow ?? 0;
  const float = look.float ?? 0;
  const lit = look.border ?? look.fill ?? 'var(--mantine-primary-color-filled)';
  const shadows = [
    float > 0 && `0 ${Math.round(12 * float)}px ${Math.round(24 * float)}px ${-Math.round(4 * float)}px rgb(0 0 0 / ${(0.3 * float).toFixed(2)})`,
    glow > 0 && `0 0 ${Math.round(28 * glow)}px ${Math.round(6 * glow)}px color-mix(in srgb, ${lit} ${Math.round(70 * glow)}%, transparent)`,
    look.border && `inset 0 0 0 1px ${look.border}`,
  ].filter(Boolean);
  if (shadows.length) v['--surface-shadow'] = shadows.join(', ');
  if (look.blur) v['--surface-over'] = `linear-gradient(rgb(255 255 255 / ${(0.16 * look.blur).toFixed(2)}) 0 0)`;
  return v;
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
  const fill = colors(cs.getPropertyValue('--surface-fill').trim());
  const text = paint(cs.color);
  if (!text || !fill.length) return 21;
  const fore = luminance(over(text, ground));
  return Math.min(...fill.map((c) => {
    const back = luminance(over(c, ground));
    return (Math.max(fore, back) + 0.05) / (Math.min(fore, back) + 0.05);
  }));
}
