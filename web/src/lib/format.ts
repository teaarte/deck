import cronstrue from 'cronstrue';
// Only the owner's two languages: English is cronstrue's own, Russian its one locale loaded.
import 'cronstrue/locales/ru';
import i18n, { locale } from './i18n';

// Shown is how the catalog says to show a value: its format and the currency of money.
export interface Shown {
  format?: string;
  currency?: string;
}

const MOMENT = /^\d{4}-\d\d-\d\dT\d\d:\d\d(:\d\d(\.\d+)?)?(Z|[+-]\d\d:\d\d)$/;

// text is a value as plain text: an object as JSON, nothing as empty.
export const text = (v: unknown): string => (v === null || v === undefined ? '' : typeof v === 'object' ? JSON.stringify(v) : String(v));

// moment is a date with its time, in the locale and time zone of the device.
export const moment = (d: Date): string => d.toLocaleString(locale());

// day is the date of a time, in UTC for a day of the calendar; weekday says it short with its weekday and month,
// short its day and month alone, such as 13 Nov.
export const day = (d: Date, o: { utc?: boolean; weekday?: boolean; short?: boolean } = {}): string =>
  d.toLocaleDateString(locale(), { ...(o.utc ? { timeZone: 'UTC' } : {}), ...(o.weekday ? { weekday: 'short', day: 'numeric', month: 'short' }
    : o.short ? { day: 'numeric', month: 'short' } : {}) });

// hour is the time of day of a time: hours and minutes, and seconds when asked.
export const hour = (d: Date, seconds = false): string =>
  d.toLocaleTimeString(locale(), { hour: '2-digit', minute: '2-digit', ...(seconds ? { second: '2-digit' } : {}) });

// dayHour is a short date with its time of day, such as 12 Dec, 06:14.
export const dayHour = (d: Date): string => d.toLocaleString(locale(), { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });

// number is a number in the locale of the device with at most digits after the point.
export const number = (n: number, digits = 2): string => new Intl.NumberFormat(locale(), { maximumFractionDigits: digits }).format(n);

// change is a move from a previous value as a signed percent, such as +12%.
export const change = (n: number): string =>
  new Intl.NumberFormat(locale(), { style: 'percent', maximumFractionDigits: 1, signDisplay: 'exceptZero' }).format(n);

// show is a value as the owner reads it: a moment in the time of the device, the rest as text.
export const show = (v: unknown): string => (typeof v === 'string' && MOMENT.test(v) ? moment(new Date(v)) : text(v));

const ISO = /^\d{4}-\d\d-\d\d([T ]\d\d:\d\d(:\d\d(\.\d+)?)?(Z|[+-]\d\d:?\d\d)?)?$/;

// when is the time of an ISO 8601 text with a date the calendar has; anything else is no time.
export const when = (v: unknown): Date | undefined => {
  if (typeof v !== 'string' || !ISO.test(v)) return undefined;
  const d = new Date(v);
  if (isNaN(d.getTime())) return undefined;
  const [y, m, day] = v.slice(0, 10).split('-').map(Number);
  const real = new Date(Date.UTC(y, m - 1, day));
  return real.getUTCMonth() === m - 1 && real.getUTCDate() === day ? d : undefined;
};

const STEPS: [Intl.RelativeTimeFormatUnit, number][] = [['second', 60], ['minute', 60], ['hour', 24], ['day', 7], ['week', 4.35], ['month', 12], ['year', Infinity]];

export function relative(d: Date, now: number): string {
  let n = (d.getTime() - now) / 1000;
  for (const [unit, size] of STEPS) {
    if (Math.abs(n) < size) return new Intl.RelativeTimeFormat(locale(), { numeric: 'auto' }).format(Math.round(n), unit);
    n /= size;
  }
  return moment(d);
}

function duration(s: number): string {
  if (s < 0) return '−' + duration(-s);
  s = Math.round(s);
  const parts: [number, string][] = [[Math.floor(s / 86400), 'day'], [Math.floor(s / 3600) % 24, 'hour'], [Math.floor(s / 60) % 60, 'minute'], [s % 60, 'second']];
  const kept = parts.filter(([n]) => n > 0).slice(0, 2);
  if (!kept.length) kept.push([0, 'second']);
  return kept.map(([n, unit]) => new Intl.NumberFormat(locale(), { style: 'unit', unit, unitDisplay: 'short' }).format(n)).join(' ');
}

const BYTES = ['byte', 'kilobyte', 'megabyte', 'gigabyte', 'terabyte', 'petabyte'];

function bytes(n: number): string {
  let i = 0;
  while (Math.abs(n) >= 1000 && i < BYTES.length - 1) {
    n /= 1000;
    i++;
  }
  // Bytes alone are said in full, as their short unit has no plural ("0 byte").
  return new Intl.NumberFormat(locale(), { style: 'unit', unit: BYTES[i], unitDisplay: i ? 'short' : 'long', maximumFractionDigits: i ? 1 : 0 }).format(n);
}

// formatted is a value as text by its format, in the locale and time zone of the device; a value of another
// type stays as it is.
export function formatted(v: unknown, s: Shown, now = Date.now()): string {
  const n = typeof v === 'number' ? v : undefined;
  try {
    switch (s.format) {
      case 'number':
        if (n !== undefined) return number(n);
        break;
      case 'compact':
        if (n !== undefined) return new Intl.NumberFormat(locale(), { notation: 'compact', maximumFractionDigits: 1 }).format(n);
        break;
      case 'percent':
        if (n !== undefined) return new Intl.NumberFormat(locale(), { style: 'percent', maximumFractionDigits: 1 }).format(n);
        break;
      case 'money':
        // Below a cent a price shows two digits of its own, not a zero.
        if (n !== undefined && s.currency) return new Intl.NumberFormat(locale(), { style: 'currency', currency: s.currency,
          ...(n > 0 && n < 0.01 ? { maximumSignificantDigits: 2 } : {}) }).format(n);
        break;
      case 'duration':
        if (n !== undefined) return duration(n);
        break;
      case 'bytes':
        if (n !== undefined) return bytes(n);
        break;
      case 'date': {
        const d = when(v);
        if (d) return day(d, { utc: /^\d{4}-\d\d-\d\d$/.test(v as string) });
        break;
      }
      case 'datetime': {
        const d = when(v);
        if (d) return moment(d);
        break;
      }
      case 'relative': {
        const d = when(v);
        if (d) return relative(d, now);
        break;
      }
      case 'cron':
        if (typeof v === 'string' && v.trim().split(/\s+/).length === 5) {
          return cronstrue.toString(v, { use24HourTimeFormat: true, locale: i18n.language.startsWith('ru') ? 'ru' : 'en', throwExceptionOnParseError: true });
        }
        break;
    }
  } catch {
    // A currency the device does not know shows the value as it is.
  }
  return show(v);
}

// axis is a number on a chart's axis, compact, as $80K or 42%; cents stay on an axis of small sums.
export function axis(v: number, s: Shown): string {
  if (s.format === 'money' && s.currency) {
    const small = Math.abs(v) > 0 && Math.abs(v) < 10;
    try {
      return new Intl.NumberFormat(locale(), { style: 'currency', currency: s.currency, notation: 'compact', maximumFractionDigits: small ? 2 : 1 }).format(v);
    } catch {
      // A currency the device does not know falls back to the number.
    }
  }
  if (s.format === 'percent' || s.format === 'bytes' || s.format === 'duration') return formatted(v, s);
  return formatted(v, { format: 'compact' });
}

// sentAt is when something was written or answered, in the time zone and locale of the device: the time alone today.
export function sentAt(iso: string): string {
  const d = new Date(iso);
  if (isNaN(d.getTime())) return '';
  const today = d.toDateString() === new Date().toDateString();
  return new Intl.DateTimeFormat(locale(), today ? { timeStyle: 'short' } : { dateStyle: 'medium', timeStyle: 'short' }).format(d);
}

// clock is seconds as m:ss, past an hour as h:mm:ss.
export function clock(secs: number): string {
  const n = Math.max(0, Math.floor(secs));
  const ss = String(n % 60).padStart(2, '0');
  return n < 3600 ? `${Math.floor(n / 60)}:${ss}` : `${Math.floor(n / 3600)}:${String(Math.floor(n / 60) % 60).padStart(2, '0')}:${ss}`;
}

// TONES are the colors of the tones a value takes: the theme's roles, muted dimmed.
const TONES: Record<string, string> = { ok: 'var(--deck-tone-ok)', warn: 'var(--deck-tone-warn)', error: 'var(--deck-tone-error)', muted: 'dimmed' };
export const toneColor = (tone?: string | null) => (tone ? TONES[tone] : undefined);

// HUES are the colors a tag without a tone takes, none of them a tone's.
const HUES = ['blue', 'indigo', 'violet', 'grape', 'pink', 'lime', 'teal', 'cyan'];

// nameHash is a number below n for a name, the same on every device.
export function nameHash(name: string, n: number): number {
  let h = 0;
  for (const c of name) h = (h * 31 + c.charCodeAt(0)) % n;
  return h;
}

// tagColor is the color of a tag by its text, the same on every screen.
export const tagColor = (v: unknown): string => HUES[nameHash(show(v), HUES.length)];
