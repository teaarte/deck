import { useEffect } from 'react';
import { ActionIcon, Group, Text } from '@mantine/core';
import { IconArrowLeft, IconChevronLeft, IconChevronRight } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { Actions } from '../../ui/actions/Actions';
import { Window } from '../../ui/Window';
import { Download } from './Download';
import type { Item } from './kinds';
import { Viewer } from './Viewer';
import { glyph } from '../../theme/scales';

// Lightbox opens one file of a set over the screen, with the one before and after it by button or arrow key, and a
// way back to the screen it covers. spec: SCR-014
export function Lightbox({ items, at, onAt }: { items: Item[]; at: number | null; onAt: (i: number | null) => void }) {
  const { t } = useTranslation();
  const it = at === null ? undefined : items[at];
  const step = (d: number) => at !== null && onAt((at + d + items.length) % items.length);
  useEffect(() => {
    if (at === null) return;
    const key = (e: KeyboardEvent) => {
      if (e.key === 'ArrowLeft') step(-1);
      if (e.key === 'ArrowRight') step(1);
    };
    window.addEventListener('keydown', key);
    return () => window.removeEventListener('keydown', key);
  }, [at, items.length]);
  return (
    <Window opened={!!it} onClose={() => onAt(null)} width="full" data-lightbox
      title={it && <Group gap="xs" wrap="nowrap">
        <ActionIcon variant="subtle" color="gray" onClick={() => onAt(null)} aria-label={t('Back')} data-back><IconArrowLeft {...glyph('md')} /></ActionIcon>
        <Text size="sm" fw="var(--mantine-font-weight-medium)" truncate>{it.title || it.name}</Text>
        {items.length > 1 && <Text size="xs" c="dimmed">{(at ?? 0) + 1} / {items.length}</Text>}</Group>}
      foot={it && (
        <Group justify="space-between" w="100%">
          <Group gap="2xs">
            <ActionIcon variant="default" onClick={() => step(-1)} disabled={items.length < 2} aria-label={t('Previous')} data-lightbox-prev><IconChevronLeft {...glyph('sm')} /></ActionIcon>
            <ActionIcon variant="default" onClick={() => step(1)} disabled={items.length < 2} aria-label={t('Next')} data-lightbox-next><IconChevronRight {...glyph('sm')} /></ActionIcon>
          </Group>
          <Group gap="2xs">{!it.error && <Download it={it} />}<Actions actions={it.actions} max={2} /></Group>
        </Group>
      )}>
      {it && <Viewer key={String(it.id) + at} it={it} />}
    </Window>
  );
}
