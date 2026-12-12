import { Group, Stack, Text } from '@mantine/core';
import { Browser } from './Browser';
import type { Crumb } from './Crumbs';
import { Download } from './Download';
import { kindOf, PREVIEW, type Item } from './kinds';
import { Picture } from './Picture';
import { Viewer } from './Viewer';

export type { Item } from './kinds';

// Media shows the files of a source: one in place, a picture as a thumbnail that opens in full; several, or what the
// owner narrows, as tiles or a list that open in a lightbox, folders and other lines that are no file among them.
export function Media({ items, crumbs, empty, browse }: { items: Item[]; crumbs?: Crumb[]; empty?: string; browse?: boolean }) {
  if (browse || items.length > 1 || items.some((it) => it.icon) || crumbs) return <Browser items={items} crumbs={crumbs} empty={empty} />;
  return (
    <Stack gap="sm">
      {items.map((it, i) => {
        const picture = !it.error && kindOf(it) === 'image' && (it.size ?? 0) <= PREVIEW;
        return (
          <Stack key={String(it.id) + i} gap="2xs" data-item>
            {!picture && !it.error && (
              <Group justify="space-between"><Text size="sm" fw="var(--mantine-font-weight-medium)">{it.title || it.name}</Text><Download it={it} /></Group>
            )}
            {picture ? <Picture it={it} wide /> : <Viewer it={it} />}
          </Stack>
        );
      })}
    </Stack>
  );
}
