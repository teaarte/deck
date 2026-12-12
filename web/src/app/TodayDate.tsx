import { useTranslation } from 'react-i18next';
import { useClock } from '../hooks/useClock';
import { day, hour } from '../lib/format';

// TodayDate is the day and the time on the calm island, short, as the language of the interface says them.
export function TodayDate() {
  useTranslation();
  const now = new Date(useClock(1000));
  return <span data-today-date>{day(now, { weekday: true })} <span data-today-time>{hour(now)}</span></span>;
}
