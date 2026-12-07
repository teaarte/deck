import { useEffect, useState } from 'react';
import { useComputedColorScheme } from '@mantine/core';
import { setPictures } from '../engine/engine';
import { useCover } from '../lib/covers';
import type { Picture } from '../lib/catalog.gen';
import { usePreview, useWorn } from '../theme/worn';

// of is the address of a picture in a scheme: its own, else the other's.
export const of = (p: Picture | undefined, dark: boolean) => (dark ? p?.dark || p?.light : p?.light || p?.dark);

// Backdrop gives the engine the theme's pictures behind the shell, wide or as a tile repeated; the engine draws them
// with the canvas and the meadow.
export function Backdrop() {
  const { images, name } = useWorn();
  const { theme } = usePreview();
  const dark = useComputedColorScheme('light') === 'dark';
  const wide = useCover(of(images?.backdrop, dark));
  const tile = useCover(of(images?.pattern, dark));
  // What is still read says so, for deck's own shot of the page waits for it.
  const want = `${wide ?? ''} ${tile ?? ''}`;
  const [drawn, setDrawn] = useState('');
  useEffect(() => {
    let on = true;
    setPictures(wide, tile).then(() => on && setDrawn(want), (e) => { console.warn('deck engine:', e); if (on) setDrawn(want); });
    return () => { on = false; };
  }, [want]);
  const awaits = (!!of(images?.backdrop, dark) && !wide) || (!!of(images?.pattern, dark) && !tile) || (!!theme && theme !== name) || drawn !== want;
  return awaits ? <span hidden data-awaits /> : null;
}
