import { useTranslation } from 'react-i18next';
import { locale } from '../lib/i18n';

// TodayDate is the day on the calm island, short, as the language of the interface says it.
export function TodayDate() {
  useTranslation();
  const day = new Date().toLocaleDateString(locale(), { weekday: 'short', day: 'numeric', month: 'short' });
  return <span data-today-date>{day}</span>;
}
