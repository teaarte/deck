import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { resolve } from '../lib/i18n';
import { liveRead } from '../lib/live';
import { onDevice } from '../screen/cache';

// last is the last answer of each read in this tab, so a read mounted again shows it at once while it reads anew; the
// frame's menu and layout are kept on the device too, so a load draws the desktop before its reads answer.
const last = new Map<string, unknown>();
const kept = onDevice<unknown>('frame');
const KEPT = ['deck.menu_get', 'deck.layout_get'];

// fits says an answer read in lang names no other language: one that does, read while the language changed, is never
// kept, as drawn again it would switch the language back.
const fits = (lang: string, v: unknown) => {
  const named = (v as { language?: unknown } | null)?.language;
  return typeof named !== 'string' || !named || resolve(named) === lang;
};
for (const [k, v] of kept) if (fits(k.slice(0, k.indexOf(' ')), v)) last.set(k, v);

// useLiveRead is a read of a command kept fresh by liveRead, read anew in another language; it is its last answer in
// this tab, else initial, until the first answer, and off reads nothing.
export function useLiveRead<T>(command: string, input: Record<string, unknown>, initial: T, off = false): T {
  const lang = useTranslation().i18n.language;
  const key = lang + ' ' + command + JSON.stringify(input);
  const [data, setData] = useState<{ key: string; value: T }>(() => ({ key, value: (last.get(key) as T | undefined) ?? initial }));
  useEffect(() => {
    if (off) return;
    return liveRead<T>(command, input, (value) => {
      if (fits(lang, value)) {
        last.set(key, value);
        if (KEPT.includes(command)) kept.set(key, value);
      }
      setData({ key, value });
    });
  }, [key, off]);
  if (data.key === key) return data.value;
  return (last.get(key) as T | undefined) ?? data.value;
}
