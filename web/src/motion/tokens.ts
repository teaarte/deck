import themeSchema from '../../../schemas/theme.json';

// The motion tokens of the worn theme: how long a kind of move takes and its easing; the catalog's default until the
// theme's CSS is on the page. spec: SCR-028, QUA-018
export type Pace = 'quick' | 'base' | 'move' | 'spring' | 'loop';
export type Curve = 'out' | 'in' | 'in-out' | 'spring';

type Name = keyof typeof themeSchema.catalog.tokens;

function token(name: Name): string {
  const def = themeSchema.catalog.tokens[name];
  return getComputedStyle(document.documentElement).getPropertyValue(def.var).trim() || def.light;
}

// ms is a CSS time in milliseconds, undefined for none.
function ms(v: string): number | undefined {
  const n = parseFloat(v);
  if (!Number.isFinite(n)) return undefined;
  return v.trim().endsWith('ms') ? n : n * 1000;
}

// motion is the duration of a pace in milliseconds.
export const motion = (p: Pace) => ms(token(`motion-${p}`)) ?? ms(themeSchema.catalog.tokens[`motion-${p}`].light)!;

// ease is the easing of a curve, as CSS and the Web Animations take it.
export const ease = (c: Curve) => token(`ease-${c}`);
