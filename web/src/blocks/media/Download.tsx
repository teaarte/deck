import { useState } from 'react';
import { Button } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { errorText, fetchFile, saveBlob } from '../../lib/api';
import { Failed } from '../../ui/actions/Failed';
import type { Item } from './kinds';

// Download saves the file of an item through the browser; why it failed shows under the button.
export function Download({ it }: { it: Item }) {
  const { t } = useTranslation();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  return (
    <Failed error={error} onClose={() => setError('')}>
      <Button size="xs" variant="default" loading={busy} data-download onClick={async () => {
        setBusy(true);
        setError('');
        try {
          saveBlob(await fetchFile(it.url!), it.name ?? 'file');
        } catch (e) {
          setError(errorText(e));
        } finally {
          setBusy(false);
        }
      }}>{t('Download')}</Button>
    </Failed>
  );
}
