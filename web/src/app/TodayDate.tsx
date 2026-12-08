import { useTranslation } from 'react-i18next';
import { useClock } from '../hooks/useClock';
import { locale } from '../lib/i18n';

// TodayDate is the day and the time on the calm island, short, as the language of the interface says them.
export function TodayDate() {
  useTranslation();
  const now = new Date(useClock(1000));
  const day = now.toLocaleDateString(locale(), { weekday: 'short', day: 'numeric', month: 'short' });
  const time = now.toLocaleTimeString(locale(), { hour: '2-digit', minute: '2-digit' });
  return <span data-today-date>{day} <span data-today-time>{time}</span></span>;
}
