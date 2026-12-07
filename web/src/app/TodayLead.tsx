import { Text } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { locale } from '../lib/i18n';

// TodayDate is the day of Today at the head of its screen, as the language of the interface says it.
export function TodayDate() {
  useTranslation();
  const day = new Date().toLocaleDateString(locale(), { weekday: 'long', day: 'numeric', month: 'long' });
  return <Text size="sm" c="dimmed" data-today-date>{day}</Text>;
}
