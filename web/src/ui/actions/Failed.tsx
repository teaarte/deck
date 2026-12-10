import type { ReactNode } from 'react';
import { Group, Popover, Text } from '@mantine/core';
import { IconAlertTriangle, IconCheck } from '@tabler/icons-react';

// Failed holds why the press of a button failed under the button until a click elsewhere or the next press, else the
// line its run ended with while the press keeps it.
export function Failed({ error, said, onClose, children }: { error: string; said?: string; onClose: () => void; children: ReactNode }) {
  return (
    <Popover opened={!!error || !!said} onClose={onClose} position="bottom-start" withArrow shadow="md" withinPortal>
      <Popover.Target>{children}</Popover.Target>
      {error ? (
        <Popover.Dropdown p="xs" maw={360} data-failed-press>
          <Group gap={6} wrap="nowrap" align="flex-start">
            <IconAlertTriangle size={16} color="var(--deck-attention-error)" style={{ flex: 'none', marginTop: 2 }} />
            <Text size="sm" c="red" className="deck-wrap">{error}</Text>
          </Group>
        </Popover.Dropdown>
      ) : (
        <Popover.Dropdown p="xs" maw={360} data-press-said>
          <Group gap={6} wrap="nowrap" align="flex-start">
            <IconCheck size={16} color="var(--deck-attention-done)" style={{ flex: 'none', marginTop: 2 }} />
            <Text size="sm" className="deck-wrap">{said}</Text>
          </Group>
        </Popover.Dropdown>
      )}
    </Popover>
  );
}
