import { ActionIcon, MANTINE_TRANSITIONS, useMantineTheme, Avatar, Badge, Button, CloseButton, createTheme, Group, Input, Loader, Stack, Switch, Tabs, Text, ThemeIcon,
  type MantineColorScheme, type MantineColorSchemeManager, type MantineThemeOverride } from '@mantine/core';
import { useEffect } from 'react';
import { colors, palette } from './palette';
import type { Worn } from './worn';
import type { Action } from '../lib/catalog.gen';
import { liveRead } from '../lib/live';
import { press } from '../screen/press';
import { createStore, useStore } from '../lib/store';
import { keepMotion } from '../motion/still';
import { ease, motion } from '../motion/tokens';
import { fontSizes, fontWeights, headings, inputVars, lineHeights, spacing, vars } from './scales';

// Look is the look deck keeps for this device, cached in it for the next load: the theme itself is the whole deck's.
export interface Look {
  scheme: MantineColorScheme;
  accent: string;
  density: 'compact' | 'default' | 'comfortable';
  font: 'small' | 'default' | 'large';
  // mascot shows Deki's pictures; motion keeps the animations.
  mascot: boolean;
  motion: boolean;
}

const KEY = 'deck-look';
const ACCENTS = palette.accents;
const SCHEMES: MantineColorScheme[] = ['auto', 'light', 'dark'];
const DENSITIES: Look['density'][] = ['compact', 'default', 'comfortable'];
const FONTS: Look['font'][] = ['small', 'default', 'large'];
const DEFAULT: Look = { scheme: 'auto', accent: 'coral', density: 'default', font: 'default', mascot: true, motion: true };

// sane is a look of the parts given, each a value of its own or its default.
function sane(got: Partial<Look>): Look {
  return {
    scheme: SCHEMES.includes(got.scheme!) ? got.scheme! : DEFAULT.scheme,
    accent: ACCENTS.includes(got.accent ?? '') ? got.accent! : DEFAULT.accent,
    density: DENSITIES.includes(got.density!) ? got.density! : DEFAULT.density,
    font: FONTS.includes(got.font!) ? got.font! : DEFAULT.font,
    mascot: typeof got.mascot === 'boolean' ? got.mascot : DEFAULT.mascot,
    motion: typeof got.motion === 'boolean' ? got.motion : DEFAULT.motion,
  };
}

// read is the look cached on this device.
function read(): Look {
  try {
    return sane(JSON.parse(localStorage.getItem(KEY) ?? '{}') as Partial<Look>);
  } catch {
    return DEFAULT;
  }
}

const look = createStore(read());
keepMotion(look.get().motion);
const show = (l: Look) => {
  keepMotion(l.motion);
  look.set(l);
};
window.addEventListener('storage', (e) => {
  if (e.key === KEY) show(read());
});
export const useLook = () => useStore(look);

// Part is a part of the look deck.look_list gives: its value, the default where the device set none; keep, on a part
// the device has not set, keeps a value on deck.
interface Part { name: string; value: string; own?: boolean; keep?: Action }

// LEGACY is where Mantine kept the scheme of a device before deck kept its look.
const LEGACY = 'mantine-color-scheme-value';
let carried = false;

// carry keeps on deck, once, the look this device cached before deck kept it, when deck keeps none of it yet: each
// part that differs from deck's default, worn at once. The scheme Mantine kept goes with it, then its key goes.
function carry(parts: Part[], got: Record<string, unknown>) {
  if (carried || parts.some((p) => p.own)) return;
  carried = true;
  const legacy = localStorage.getItem(LEGACY) as MantineColorScheme | null;
  const cached: Look = { ...read(), ...(legacy && SCHEMES.includes(legacy) ? { scheme: legacy } : {}) };
  for (const p of parts) {
    const v = cached[p.name as keyof Look];
    const value = typeof v === 'boolean' ? (v ? 'on' : 'off') : v;
    if (!p.keep || value === undefined || value === p.value) continue;
    got[p.name] = v;
    void press(undefined, p.keep, { value });
  }
  localStorage.removeItem(LEGACY);
}

// keep wears a look deck keeps for this device and caches it for the next load.
function keep(l: Look) {
  localStorage.setItem(KEY, JSON.stringify(l));
  if (JSON.stringify(l) !== JSON.stringify(look.get())) show(l);
}

// keepScheme wears the color scheme a press just kept on this device before deck's read of it comes.
export const keepScheme = (scheme: 'light' | 'dark') => keep({ ...look.get(), scheme });

// useKeptLook follows the look deck keeps for this device while on: every part as deck gives it, the cache only
// standing in before the first read and carried to deck once. spec: SCR-028
export function useKeptLook(on: boolean) {
  useEffect(() => on ? liveRead<Part[]>('deck.look_list', {}, (parts) => {
    const got: Record<string, unknown> = {};
    for (const p of parts) got[p.name] = p.name === 'mascot' || p.name === 'motion' ? p.value === 'on' : p.value;
    carry(parts, got);
    keep(sane(got as Partial<Look>));
  }) : undefined, [on]);
}

// schemes hands Mantine the color scheme of the look, which deck keeps, so Mantine's own set keeps nothing. Mantine's
// subscription keeps the setter of its time, deaf while a scheme is forced: a forced scheme takes a manager anew.
export function schemes(): MantineColorSchemeManager {
  let unfollow: (() => void) | undefined;
  return {
    get: () => look.get().scheme,
    set: () => undefined,
    subscribe: (onUpdate) => {
      unfollow = look.subscribe(() => onUpdate(look.get().scheme));
      onUpdate(look.get().scheme);
    },
    unsubscribe: () => unfollow?.(),
    clear: () => undefined,
  };
}

// The faces are of the system, none in the build: text and code.
const SYSTEM = 'system-ui, -apple-system, "Segoe UI", Roboto, sans-serif';
const MONO = 'ui-monospace, "SF Mono", Menlo, Consolas, monospace';
const SPACE = { compact: 0.75, default: 1, comfortable: 1.25 };
// paced are Mantine's moving parts on the theme's motion-base and ease-out, held still (0) by deck's switch, which
// Mantine does not read itself.
const paced = (still: boolean) => {
  const duration = still ? 0 : motion('base'), timingFunction = ease('out');
  return {
    Modal: { defaultProps: { transitionProps: { transition: leaving('fade-down'), duration, timingFunction } } },
    Drawer: { defaultProps: { transitionProps: { duration, timingFunction } } },
    Popover: { defaultProps: { transitionProps: { transition: 'fade', duration, timingFunction } } },
    Tooltip: { defaultProps: { transitionProps: { transition: 'fade', duration, timingFunction } } },
    Collapse: { defaultProps: { transitionDuration: duration, transitionTimingFunction: timingFunction } },
    Spoiler: { defaultProps: { transitionDuration: duration } },
    SegmentedControl: { defaultProps: { transitionDuration: duration, transitionTimingFunction: timingFunction } },
  };
};
// leaving is a transition of Mantine's that comes on ease-out and goes on ease-in, speeding up toward its end.
const leaving = (name: 'fade-down' | 'slide-left' | 'slide-up') => {
  const { in: shown, out: gone, ...rest } = MANTINE_TRANSITIONS[name];
  return { ...rest, in: { ...shown, transitionTimingFunction: ease('out') }, out: { ...gone, transitionTimingFunction: 'var(--deck-ease-in)' } };
};
// useSheet is the pace of a Drawer at its side, which Mantine's defaults cannot name: it leaves as a dialog does.
export function useSheet(side: 'right' | 'bottom') {
  const pace = useMantineTheme().components.Drawer?.defaultProps?.transitionProps as object | undefined;
  return { ...pace, transition: leaving(side === 'right' ? 'slide-left' : 'slide-up') };
}
// sized are Mantine's sized parts on the catalog's scales, one size name one height, and the steps most places take;
// a square theme squares the round ones too.
const sized = (square: boolean) => ({
  Button: Button.extend({ defaultProps: { size: 'sm' }, vars: vars.Button }),
  ActionIcon: ActionIcon.extend({ defaultProps: { size: 'sm' }, vars: vars.ActionIcon }),
  CloseButton: CloseButton.extend({ defaultProps: { size: 'sm' }, vars: vars.CloseButton }),
  Input: Input.extend({ vars: inputVars }),
  Badge: Badge.extend({ defaultProps: { size: 'xs', ...(square ? { radius: 0 } : {}) }, vars: vars.Badge }),
  ThemeIcon: ThemeIcon.extend({ defaultProps: { size: 'sm' }, vars: vars.ThemeIcon }),
  Avatar: Avatar.extend({ defaultProps: { size: 'sm', ...(square ? { radius: 0 } : {}) }, vars: vars.Avatar }),
  Loader: Loader.extend({ defaultProps: { size: 'xs' }, vars: vars.Loader }),
  Text: Text.extend({ defaultProps: { size: 'sm' } }),
  Group: Group.extend({ defaultProps: { gap: 'xs' } }),
  Stack: Stack.extend({ defaultProps: { gap: 'sm' } }),
});
// SURFACES mark the surfaces of Mantine that wear a material: the list of tabs.
const SURFACES = { Tabs: Tabs.extend({ defaultProps: { attributes: { list: { 'data-surface': 'tabs' } } } }) };
// SQUARE is the part Mantine rounds by its own pill radius, squared in a theme of radius 0.
const SQUARE = { Switch: Switch.extend({ defaultProps: { radius: 0 } }) };

// theme is the Mantine theme of the worn theme and this device: the accent is the primary color, the font sets the
// scale every size in rem follows, the density of the device and the theme's is one variable; still holds it still.
export function theme(l: Look, w: Worn, still: boolean): MantineThemeOverride {
  const space = SPACE[l.density] * (SPACE[w.density as keyof typeof SPACE] ?? 1);
  return createTheme({
    primaryColor: l.accent,
    colors,
    primaryShade: { light: 6, dark: 6 },
    autoContrast: true,
    // The radii are the worn theme's CSS; a theme of radius 0 squares the round parts too.
    components: { ...sized(w.radius === '0'), ...SURFACES, ...(w.radius === '0' ? SQUARE : {}), ...paced(still) },
    scale: { small: 0.9, default: 1, large: 1.15 }[l.font],
    spacing,
    fontSizes,
    lineHeights,
    fontWeights,
    fontFamily: w.font.text || SYSTEM,
    fontFamilyMonospace: MONO,
    headings: { ...headings, fontFamily: w.font.headings || w.font.text || SYSTEM },
    other: { density: space },
  });
}
