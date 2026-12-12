import { useEffect, useState } from 'react';
import { ActionIcon, Button, Code, Stack, Text } from '@mantine/core';
import { IconX } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import type { CustomValue } from '../../lib/catalog.gen';
import { useBlockContext } from '../../screen/press';
import { useAppBridge, type Ask } from './useAppBridge';
import { Window } from '../../ui/Window';
import { glyph } from '../../theme/scales';

// Custom hosts an MCP App written by a model: its HTML runs in a frame of the second origin without network,
// gets the data of its source as a tool result and may call only the commands of its buttons.
export function Custom({ value, id }: { value: CustomValue; id: string }) {
  const { t } = useTranslation();
  const [asking, setAsking] = useState<Ask & { done: (ok: boolean) => void }>();
  const ask = (q: Ask) => new Promise<boolean>((done) => setAsking({ ...q, done }));
  const answer = (ok: boolean) => { asking?.done(ok); setAsking(undefined); };
  const { frame, height, full, inline, failed, drawn } = useAppBridge(value, id, ask, useBlockContext());
  // The frame awaits its HTML, then the files it reads, for a few seconds at most each, so a shot of the screen
  // shows the block drawn.
  const [late, setLate] = useState(false);
  const ready = drawn || late;
  useEffect(() => {
    setLate(false);
    const id = setTimeout(() => setLate(true), 5000);
    return () => clearTimeout(id);
  }, [drawn]);
  // Allow waits a moment, so a click meant for the screen under a window the frame just opened does not land on it.
  const [armed, setArmed] = useState(false);
  useEffect(() => {
    setArmed(false);
    if (!asking) return;
    const id = setTimeout(() => setArmed(true), 500);
    return () => clearTimeout(id);
  }, [asking]);
  return (
    <>
      {failed && <Text size="sm" c="red" data-custom-error>{t('The block did not work: {{why}}', { why: failed })}</Text>}
      <iframe ref={frame} title="custom" data-custom data-full={full || undefined} data-awaits={!ready && !failed || undefined} sandbox="allow-scripts allow-forms"
        style={full ? { position: 'fixed', inset: 0, width: '100vw', height: '100dvh', border: 0, zIndex: 'var(--deck-layer-full)', background: 'var(--mantine-color-body)' }
          : { width: '100%', height, border: 0, display: 'block' }} />
      {full && (
        <ActionIcon variant="default" size="lg" onClick={inline} aria-label={t('Back into the screen')} data-custom-inline
          style={{ position: 'fixed', top: 'var(--mantine-spacing-sm)', right: 'var(--mantine-spacing-sm)', zIndex: 'var(--deck-layer-full-close)' }}><IconX {...glyph('md')} /></ActionIcon>
      )}
      <Window opened={!!asking} onClose={() => answer(false)} width="narrow" title={t('A custom block wants to run a command that goes outside deck')} foot={<>
        <Button variant="default" onClick={() => answer(false)}>{t('Deny')}</Button>
        <Button onClick={() => answer(true)} disabled={!armed} data-custom-allow>{t('Allow')}</Button>
      </>}>
        {asking && (
          <Stack gap="sm" data-custom-ask>
            <Text size="sm">{asking.act.label} ({asking.act.command})</Text>
            <Code block>{JSON.stringify(asking.input, null, 2)}</Code>
          </Stack>
        )}
      </Window>
    </>
  );
}
