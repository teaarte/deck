import { useState } from 'react';
import { Alert, Button, Stack, Text, getDefaultZIndex } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { login, useTouch } from '../lib/signin';
import { Window } from '../ui/Window';

// TouchKey asks the owner to touch their passkey for a call that changes what deck trusts for long, in deck's words of
// the call; the touch signs this browser in again, and the call goes.
export function TouchKey() {
  const { t } = useTranslation();
  const touch = useTouch();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const close = () => {
    setError('');
    touch?.drop();
  };
  const go = async () => {
    setBusy(true);
    setError('');
    try {
      await login();
      touch?.done();
    } catch {
      setError(t('The passkey did not confirm; try again'));
    } finally {
      setBusy(false);
    }
  };
  return (
    // Above every layer: the dialog whose call asked for the touch stays open beneath it.
    <Window opened={touch !== null} onClose={close} width="narrow" title={t('Confirm with your passkey')} data-touch-key zIndex={getDefaultZIndex('max')} foot={<>
      <Button variant="default" onClick={close} disabled={busy}>{t('Cancel')}</Button>
      <Button onClick={() => void go()} loading={busy} data-touch="passkey">{t('Confirm with your passkey')}</Button>
    </>}>
      <Stack gap="sm">
        <Text size="sm" data-touch-why>{touch?.why.replace(/^deck: /, '')}</Text>
        <Text size="xs" c="dimmed">{t('One touch lets such answers through for five minutes.')}</Text>
        {error && <Alert color="red" p="xs" data-touch-error>{error}</Alert>}
      </Stack>
    </Window>
  );
}
