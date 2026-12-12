import { rem, type MantineSize } from '@mantine/core';
import themeSchema from '../../../schemas/theme.json';

// The scales of the catalog, the one home of every size of the client on the 4 px grid. spec: SCR-028, DSCR-024
const s = themeSchema.catalog.scales;

export type Step = keyof typeof s.icon;
export type Space = keyof typeof s.spacing;

declare module '@mantine/core' {
  export interface MantineThemeSizesOverride {
    spacing: Record<Space, string>;
  }
}

// The worn theme writes these variables from the same catalog; the fallback stands in before it is on the page.
const worn = (name: string, px: number) => `var(--deck-${name}, ${rem(px)})`;

export const isStep = (k: unknown): k is Step => typeof k === 'string' && k in s.icon;
export const control = (k: Step) => worn(`control-${k}`, s.control[k]);
export const icon = (k: Step) => worn(`icon-${k}`, s.icon[k]);
export const stroke = `var(--deck-icon-stroke, ${s.stroke})`;
// glyph sizes a Tabler icon at a step of the icon scale, in the one stroke.
export const glyph = (k: Step) => ({ style: { width: icon(k), height: icon(k), strokeWidth: stroke } });
// fold is the height a long text folds to under Show more, in lines of the text's size: a Spoiler takes a number and
// scales it with the font itself.
const lines = (n: number) => n * s.font.sm * s.line.sm;
export const fold = { few: lines(3), some: lines(5), many: lines(6) };
// cell is a desktop cell in pixels at the default font: the tiles' sizes and their gap, spacing xl.
export const cell = { width: s.sizes['tile-min'][0], height: s.sizes['tile-height'][0], gap: s.spacing.xl };

const each = <K extends string, V>(o: Record<K, V>, f: (v: V, k: K) => string) =>
  Object.fromEntries(Object.entries(o).map(([k, v]) => [k, f(v as V, k as K)])) as Record<K, string>;

// spacing is the grid's steps times the density of the theme and the device, one variable.
export const spacing = each(s.spacing, (px) => `calc(${rem(px)} * var(--deck-density, 1))`);
export const fontSizes = each(s.font, (px) => rem(px));
export const lineHeights = each(s.line, (n) => String(n));
export const fontWeights = each(s.weight, (n) => String(n));
const H = ['h1', 'h2', 'h3', 'h4', 'h5', 'h6'] as const;
export const headings = {
  fontWeight: String(s.weight.bold),
  sizes: Object.fromEntries(H.map((h) => [h, { fontSize: rem(s.heading[h]), lineHeight: String(s['heading-line'][h]) }])) as
    Record<(typeof H)[number], { fontSize: string; lineHeight: string }>,
};

// sized is the vars of a Mantine part whose size names a step: its height and what goes with it, none for another size.
const sized = (f: (k: Step) => Record<string, string>) =>
  (_: unknown, props: { size?: MantineSize | (string & {}) | number }) => ({ root: isStep(props.size) ? f(props.size) : {} });

export const vars = {
  Button: sized((k) => ({ '--button-height': control(k), '--button-padding-x': spacing[k] })),
  ActionIcon: sized((k) => ({ '--ai-size': control(k) })),
  CloseButton: sized((k) => ({ '--cb-size': control(k), '--cb-icon-size': icon(k) })),
  Badge: sized((k) => ({ '--badge-height': control(k), '--badge-padding-x': spacing[k], '--badge-fz': fontSizes[k] })),
  ThemeIcon: sized((k) => ({ '--ti-size': control(k) })),
  Avatar: sized((k) => ({ '--avatar-size': control(k) })),
  Loader: sized((k) => ({ '--loader-size': control(k) })),
};
// The field of an Input, a Select and every input of Mantine wears its step's height.
export const inputVars = (_: unknown, props: { size?: MantineSize | (string & {}) }) =>
  ({ wrapper: isStep(props.size) ? { '--input-height': control(props.size) } : {} });
