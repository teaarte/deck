import { useEffect, useState } from 'react';
import { Button, Group, Stack, Text } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { useLiveRead } from '../hooks/useLiveRead';
import type { Action } from '../lib/catalog.gen';
import { errorText } from '../lib/api';
import { press, useBlockContext } from '../screen/press';
import { Failed } from '../ui/actions/Failed';
import { pushSupported, reconcilePush, subscribePush, unsubscribePush, type Subscription } from './push';

interface Device { id: number; name: string; push: boolean; stop_push?: Action }

// Pushes turns pushes of deck on and off for this device by the buttons of its block and lists every device that
// gets them; why a press failed shows under its button.
export function Pushes({ subscribe, unsubscribe }: { subscribe?: Action; unsubscribe?: Action }) {
  const { t } = useTranslation();
  const ctx = useBlockContext();
  const [on, setOn] = useState(false);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState('');
  const [stopFailed, setStopFailed] = useState<{ id: number; error: string }>();
  const devices = useLiveRead<Device[]>('deck.devices_list', {}, []).filter((d) => d.push && d.stop_push);
  const { key } = useLiveRead<{ key: string }>('deck.push_key_get', {}, { key: '' }, !pushSupported());
  // tell presses a button with the subscription of this device; a refusal throws.
  const tell = (act: Action | undefined) => async (sub: Subscription) => {
    if (!act) return;
    const r = await press(ctx, act, { ...sub });
    if (r.error) throw new Error(r.error);
  };
  useEffect(() => { void reconcilePush(tell(subscribe)).then(setOn, () => setOn(false)); }, []);
  const toggle = async () => {
    setBusy(true);
    setFailed('');
    try {
      if (on) await unsubscribePush(tell(unsubscribe));
      else await subscribePush(key, tell(subscribe));
      setOn(!on);
    } catch (e) {
      setFailed(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  const remove = async (d: Device) => {
    if (!d.stop_push) return;
    setStopFailed(undefined);
    const r = await press(ctx, d.stop_push);
    if (r.error) setStopFailed({ id: d.id, error: r.error });
  };
  return (
    <Stack gap={4} data-pushes>
      {pushSupported() ? (
        <Group gap="xs">
          <Failed error={failed} onClose={() => setFailed('')}>
            <Button size="xs" variant={on ? 'default' : 'filled'} loading={busy} disabled={!key} onClick={() => void toggle()} data-push-toggle>
              {(on ? unsubscribe : subscribe)?.label}
            </Button>
          </Failed>
        </Group>
      ) : <Text size="xs" c="dimmed">{t('This browser takes no pushes; on an iPhone, add deck to the home screen first')}</Text>}
      {devices.map((d) => (
        <Group key={d.id} gap="xs" data-push-device>
          <Text size="xs">{d.name}</Text>
          <Failed error={stopFailed?.id === d.id ? stopFailed.error : ''} onClose={() => setStopFailed(undefined)}>
            <Button size="compact-xs" variant="subtle" onClick={() => void remove(d)}>{d.stop_push?.label}</Button>
          </Failed>
        </Group>
      ))}
    </Stack>
  );
}
