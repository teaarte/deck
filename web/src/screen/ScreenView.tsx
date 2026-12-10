import { memo, useContext, useRef } from 'react';
import { Alert, Button } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { isMoving, type Route } from '../app/router';
import { tally } from '../lib/tally';
import { ProtocolView } from '../protocol/ProtocolView';
import type { Store } from '../protocol/store';
import { Pending } from '../ui/Pending';
import { ScreenLead } from './lead';
import type { ScreenHost } from './port';
import { useScreen } from './useScreen';

type Shown = { store: Store; key: string; host?: ScreenHost };

// ScreenView draws a screen of deck as the server describes it. While the next screen loads the one before stays,
// so a move does not blink; a first screen shows the frame's lead and its skeleton, at once when a card grows into it.
export const ScreenView = memo(function ScreenView({ route, visible = true }: { route: Route; visible?: boolean }) {
  const { t } = useTranslation();
  const lead = useContext(ScreenLead);
  const { store, host, error, stale, slow, retry, key } = useScreen(route, visible);
  tally('screen');
  const last = useRef<Shown>(undefined);
  const again = <Button size="xs" variant="light" mt="xs" onClick={retry} data-screen-retry>{t('Retry')}</Button>;
  if (error) return <Alert color="red" title={t('The screen could not be shown')} data-screen-error>{error}<div>{again}</div></Alert>;
  if (store) last.current = { store, key, host };
  const shown = last.current;
  // A screen deck is slow to give says so, over the skeleton or the screen before.
  const late = slow && !store && (
    <Alert color="yellow" title={t('deck is slow to answer')} mb="sm" data-screen-slow>{t('The screen is still loading; deck answers it when it can.')}<div>{again}</div></Alert>);
  if (!shown) return late || (
    <div aria-busy data-screen-frame>
      {lead.under}
      <Pending text={t('Loading…')} lines={6} after={isMoving() ? 0 : undefined} />
    </div>
  );
  // A screen drawn whose read failed later stays, under why it may be out of date.
  const old = stale && store && (
    <Alert color="red" title={t('The screen could not be shown')} mb="sm" data-screen-stale>{stale}<div>{again}</div></Alert>);
  return (
    <div aria-busy={!store || undefined} data-screen-view>
      {late}
      {old}
      <ProtocolView key={shown.key} store={shown.store} host={shown.host} />
    </div>
  );
});
