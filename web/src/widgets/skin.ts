import type { Skin, SkinLook } from '../lib/protocol.gen';

// worn is the look a skin gives in a state, its state's over its own; none when the skin is missing, gives no look or
// an amount out of 0..1, so the widget wears the theme's plain skin. deck checked the rest of its shape.
export function worn(skin: Skin | undefined, state?: string): SkinLook | undefined {
  const look: SkinLook = { ...skin?.look, ...(state ? skin?.states?.[state] : undefined) };
  if (!Object.keys(look).length) return undefined;
  return Object.values(look).every((v) => typeof v === 'number' && v >= 0 && v <= 1) ? look : undefined;
}

// materialOf is what a look lays inside the card over the theme's fill: its glow, the theme's accent along the edges.
// The card's fill, border, radius and shadow stay the theme's; particles are a level this client skips.
export function materialOf(look: SkinLook): Record<string, string> {
  const glow = look.glow ?? 0;
  if (glow <= 0) return {};
  const accent = `color-mix(in srgb, var(--mantine-primary-color-filled) ${Math.round(45 * glow)}%, transparent)`;
  return { '--surface-over': `radial-gradient(ellipse at center, transparent 55%, ${accent})` };
}
