import { Text, ThemeIcon } from '@mantine/core';
import { extOf, kindOf, type Item, type Kind } from './kinds';

const COLORS: Record<Kind, string> = { image: 'teal', svg: 'teal', video: 'grape', audio: 'pink', pdf: 'red', html: 'orange', text: 'blue', other: 'gray' };

// TypeIcon is a colored badge with the extension of a file, its label growing with its side, a CSS length.
export function TypeIcon({ it, size }: { it: Item; size: string }) {
  const label = (extOf(it.name) || 'file').slice(0, 4).toUpperCase();
  return (
    <ThemeIcon variant="light" color={COLORS[kindOf(it)]} size={size} aria-hidden data-type-icon>
      <Text fw="var(--mantine-font-weight-bold)" style={{ fontSize: `calc(${size} * 0.27)` }}>{label}</Text>
    </ThemeIcon>
  );
}
