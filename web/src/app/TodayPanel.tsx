import { useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { ScreenView } from '../screen/ScreenView';
import type { Route } from './router';
import s from './island.module.css';

// SWIPE is how far up a finger moves on the sheet's grip to fold it, in pixels.
const SWIPE = 40;

// TodayPanel is Today, the island unfolded: the screen cockpit grown down from the pill over the desktop, on a phone a
// sheet from the top whose grip folds it by a swipe up. spec: SCR-023, DSCR-032
export function TodayPanel({ route, phone, onFold }: { route: Route; phone: boolean; onFold: () => void }) {
  const { t } = useTranslation();
  const from = useRef<number | null>(null);
  return (
    <div className={s.today} data-today-panel role="region" aria-label={t('Today')}>
      <ScreenView route={route} />
      {phone && (
        <div className={s.grip} role="button" tabIndex={0} aria-label={t('Fold Today')} data-today-grip
          onClick={onFold} onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') onFold(); }}
          onPointerDown={(e) => { from.current = e.clientY; }}
          onPointerUp={(e) => { if (from.current !== null && from.current - e.clientY > SWIPE) onFold(); from.current = null; }} />
      )}
    </div>
  );
}
