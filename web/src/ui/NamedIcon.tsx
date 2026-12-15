import { createElement, useEffect } from 'react';
import { Box } from '@mantine/core';
import { loadIcon, useIcon } from '../lib/icons';
import { icon as step, isStep, stroke, type Step } from '../theme/scales';
import { DekiHead, useMascot } from './deki/Deki';

// NamedIcon draws a Tabler icon by its name at a step of the icon scale, or a picture's at a CSS length, in the one
// stroke; an unknown name, or none, shows the fallback's first letter; "deki" is Deki's face while the mascot shows.
export function NamedIcon({ name: asked, fallback, size = 'md' }: { name?: string; fallback: string; size?: Step | string }) {
  const mascot = useMascot();
  const face = asked === 'deki' && mascot;
  const name = asked === 'deki' ? 'sparkles' : asked;
  const icon = useIcon(name);
  useEffect(() => { if (name && icon === undefined) loadIcon(name); }, [name, icon]);
  const side = isStep(size) ? step(size) : size;
  if (face) return <DekiHead size={side} />;
  if (!icon) {
    return (
      <Box component="span" data-icon-letter data-size={isStep(size) ? size : undefined}
        style={{ width: side, height: side, fontSize: `calc(${side} * 0.62)`, fontWeight: 'var(--mantine-font-weight-bold)',
          display: 'inline-flex', alignItems: 'center', justifyContent: 'center', lineHeight: 1, textTransform: 'uppercase' }}>
        {icon === undefined ? '' : fallback.slice(0, 1)}
      </Box>
    );
  }
  return (
    <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" style={{ width: side, height: side, strokeWidth: stroke }}
      strokeLinecap="round" strokeLinejoin="round" data-icon={name} data-size={isStep(size) ? size : undefined} aria-hidden>
      {icon.map(([tag, { key, ...attrs }], i) => createElement(tag, { key: key ?? i, ...attrs }))}
    </svg>
  );
}
