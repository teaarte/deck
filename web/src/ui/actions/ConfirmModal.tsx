import { useEffect, useState } from 'react';
import { Alert, Button, List, Loader, Stack, Text } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { liveRead } from '../../lib/live';
import { errorText } from '../../lib/api';
import { own } from '../../lib/reserved';
import { Details } from '../Details';
import { Window } from '../Window';

type Part = { kind: string; name: string };

// PARTS are the words of the kinds of what a call takes.
const PARTS: Record<string, string> = { record: 'Record', file: 'File', folder: 'Folder', process: 'Process it stops', right: 'Right' };

// Parts are what a call takes, as the read the server named lists them under what the press does; onReady says
// whether they came.
function Parts({ from, label, params, onReady }: { from: string; label: string; params?: Record<string, unknown>; onReady: (ok: boolean) => void }) {
  const { t } = useTranslation();
  const [got, setGot] = useState<{ parts?: Part[]; error?: string }>();
  const key = JSON.stringify(params ?? {});
  useEffect(() => {
    onReady(false);
    return liveRead<Part[]>(from, JSON.parse(key), (parts) => { setGot({ parts }); onReady(true); },
      (e) => setGot({ error: errorText(e) }));
  }, [from, key, onReady]);
  if (got?.error) return <Alert color="red" p="xs">{got.error}</Alert>;
  if (!got?.parts) return <Loader size="xs" />;
  return (
    <Stack gap="2xs" data-confirm-parts>
      <Text size="sm" data-confirm-parts-head>{t('{{action}}:', { action: label })}</Text>
      <List size="sm" spacing={2}>
        {got.parts.map((p, i) => <List.Item key={i}>{t(PARTS[p.kind] ?? p.kind)}: {p.name}</List.Item>)}
      </List>
    </Stack>
  );
}

// ConfirmModal asks before a call goes: what it does, and what it takes, read when the server names a read of that, else
// its plain values in short, or the name of what it acts on; the command and its parameters stay under the details. spec: SCR-034
export function ConfirmModal({ opened, label, command, parts, params, what, onCancel, onConfirm }: {
  opened: boolean; label: string; command?: string; parts?: string; params?: Record<string, unknown>; what?: string; onCancel: () => void; onConfirm: () => void;
}) {
  const { t } = useTranslation();
  const [ready, setReady] = useState(false);
  useEffect(() => { if (!opened) setReady(false); }, [opened]);
  const plain = parts || what ? [] : Object.entries(own(params ?? {})).filter(([, v]) => ['string', 'number', 'boolean'].includes(typeof v) && v !== '');
  return (
    <Window opened={opened} onClose={onCancel} width="narrow" title={what ? t('{{action}} {{what}}?', { action: label, what }) : t('{{action}}?', { action: label })} foot={<>
      <Button variant="default" onClick={onCancel}>{t('Cancel')}</Button>
      <Button color="red" onClick={onConfirm} disabled={!!parts && !ready} data-confirm-yes>{label}</Button>
    </>}>
      <Stack gap="sm" data-confirm>
        {parts && opened && <Parts from={parts} label={label} params={params} onReady={setReady} />}
        {plain.length > 0 && (
          <List size="sm" spacing={2} data-confirm-values>{plain.map(([k, v]) => <List.Item key={k}>{k}: {String(v)}</List.Item>)}</List>
        )}
        <Details text={[command, JSON.stringify(own(params ?? {}), null, 2)].filter(Boolean).join('\n')} />
      </Stack>
    </Window>
  );
}
