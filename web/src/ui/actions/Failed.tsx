import type { ReactNode } from 'react';
import { Group, Popover, Text } from '@mantine/core';
import { IconAlertTriangle, IconCheck } from '@tabler/icons-react';
import { glyph } from '../../theme/scales';

// Failed holds why the press of a button failed under the button until a click elsewhere or the next press, else the
// line its run ended with while the press keeps it.
export function Failed({ error, said, onClose, children }: { error: string; said?: string; onClose: () => void; children: ReactNode }) {
  return (
    <Popover opened={!!error || !!said} onClose={onClose} position="bottom-start" withArrow shadow="md" withinPortal>
      <Popover.Target>{children}</Popover.Target>
      {error ? (
        <Popover.Dropdown p="xs" maw="calc(var(--deck-control-sm) * 11)" data-failed-press>
          <Group gap="2xs" wrap="nowrap" align="flex-start">
            <IconAlertTriangle style={{ ...glyph('sm').style, flex: 'none', marginTop: 'var(--mantine-spacing-3xs)' }} color="var(--deck-attention-error)" />
            <Text size="sm" c="red" className="deck-wrap">{error}</Text>
          </Group>
        </Popover.Dropdown>
      ) : (
        <Popover.Dropdown p="xs" maw="calc(var(--deck-control-sm) * 11)" data-press-said>
          <Group gap="2xs" wrap="nowrap" align="flex-start">
            <IconCheck style={{ ...glyph('sm').style, flex: 'none', marginTop: 'var(--mantine-spacing-3xs)' }} color="var(--deck-attention-done)" />
            <Text size="sm" className="deck-wrap">{said}</Text>
          </Group>
        </Popover.Dropdown>
      )}
    </Popover>
  );
}
