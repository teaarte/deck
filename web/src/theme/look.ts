import { ActionIcon, Avatar, Badge, Button, CloseButton, createTheme, Group, Input, Loader, Stack, Switch, Tabs, Text, ThemeIcon,
  type MantineThemeOverride } from '@mantine/core';
import { colors, palette } from './palette';
import type { Worn } from './worn';
import { createStore, useStore } from '../lib/store';
import { keepMotion } from '../motion/still';
import { ease, motion } from '../motion/tokens';
import { fontSizes, fontWeights, headings, inputVars, lineHeights, spacing, vars } from './scales';

// Look is what this device keeps of the look: the theme itself is the whole deck's, and the color scheme Mantine's.
export interface Look {
  accent: string;
  density: 'compact' | 'default' | 'comfortable';
  font: 'small' | 'default' | 'large';
  // mascot shows Deki's pictures; motion keeps the animations.
  mascot: boolean;
  motion: boolean;
}

const KEY = 'deck-look';
export const ACCENTS = palette.accents;
export const DENSITIES: Look['density'][] = ['compact', 'default', 'comfortable'];
export const FONTS: Look['font'][] = ['small', 'default', 'large'];
const DEFAULT: Look = { accent: 'coral', density: 'default', font: 'default', mascot: true, motion: true };

function read(): Look {
  try {
    const got = JSON.parse(localStorage.getItem(KEY) ?? '{}') as Partial<Look>;
    return {
      accent: ACCENTS.includes(got.accent ?? '') ? got.accent! : DEFAULT.accent,
      density: DENSITIES.includes(got.density!) ? got.density! : DEFAULT.density,
      font: FONTS.includes(got.font!) ? got.font! : DEFAULT.font,
      mascot: typeof got.mascot === 'boolean' ? got.mascot : DEFAULT.mascot,
      motion: typeof got.motion === 'boolean' ? got.motion : DEFAULT.motion,
    };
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
export function setLook(change: Partial<Look>) {
  const l = { ...look.get(), ...change };
  localStorage.setItem(KEY, JSON.stringify(l));
  show(l);
}
window.addEventListener('storage', (e) => {
  if (e.key === KEY) show(read());
});
export const useLook = () => useStore(look);

// The faces are of the system, none in the build: text and code.
const SYSTEM = 'system-ui, -apple-system, "Segoe UI", Roboto, sans-serif';
const MONO = 'ui-monospace, "SF Mono", Menlo, Consolas, monospace';
const SPACE = { compact: 0.75, default: 1, comfortable: 1.25 };
// paced are Mantine's moving parts on the theme's motion-base and ease-out, held still (0) by deck's switch, which
// Mantine does not read itself.
const paced = (still: boolean) => {
  const duration = still ? 0 : motion('base'), timingFunction = ease('out');
  return {
    Modal: { defaultProps: { transitionProps: { transition: 'fade-down', duration, timingFunction } } },
    Drawer: { defaultProps: { transitionProps: { duration, timingFunction } } },
    Popover: { defaultProps: { transitionProps: { transition: 'fade', duration, timingFunction } } },
    Tooltip: { defaultProps: { transitionProps: { transition: 'fade', duration, timingFunction } } },
    Collapse: { defaultProps: { transitionDuration: duration, transitionTimingFunction: timingFunction } },
    Spoiler: { defaultProps: { transitionDuration: duration } },
    SegmentedControl: { defaultProps: { transitionDuration: duration, transitionTimingFunction: timingFunction } },
  };
};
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
    defaultRadius: w.radius === '0' ? 0 : w.radius,
    // A theme of radius 0 squares every radius of deck, the round ones too.
    components: { ...sized(w.radius === '0'), ...SURFACES, ...(w.radius === '0' ? SQUARE : {}), ...paced(still) },
    ...(w.radius === '0' ? { radius: { xs: '0', sm: '0', md: '0', lg: '0', xl: '0' } } : {}),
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
