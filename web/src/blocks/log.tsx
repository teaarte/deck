import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { defaultRangeExtractor, useVirtualizer } from '@tanstack/react-virtual';
import { Badge, Code, Collapse, Group, Spoiler, Stack, Text, UnstyledButton } from '@mantine/core';
import { IconActivity, IconAlertTriangle, IconBan, IconBulb, IconChevronDown, IconChevronRight, IconMessage, IconTerminal2, IconTool } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import type { Action, Data } from '../lib/catalog.gen';
import { formatted } from '../lib/format';
import { useClock } from '../hooks/useClock';
import { ActionButton } from '../ui/actions/ActionButton';
import { ActionInput } from '../ui/actions/ActionInput';
import { Failed } from '../ui/actions/Failed';
import { usePress } from '../ui/actions/usePress';
import { CopyText } from '../ui/CopyText';
import { scroller } from '../ui/Virtual';
import { Markdown } from '../ui/Markdown';
import { plain } from '../protocol/plain';
import s from './log.module.css';
import { locale } from '../lib/i18n';

type Line = NonNullable<Data['lines']>[number];

// CAP is how much of a text of a tool the log shows.
const CAP = 20000;

// laidOut is a text of JSON with its keys on lines of their own, any other text as it is, cut at CAP.
function laidOut(text: string): { text: string; json: boolean } {
  if (text.length > CAP) return { text: text.slice(0, CAP) + '…', json: false };
  if (!/^\s*[[{]/.test(text)) return { text, json: false };
  try {
    return { text: JSON.stringify(JSON.parse(text), null, 2), json: true };
  } catch {
    return { text, json: false };
  }
}

// Raw is a text of a tool in a monospace block that wraps its long lines, folded past a few lines.
function Raw({ text, mark }: { text: string; mark: string }) {
  const { t } = useTranslation();
  const v = laidOut(text);
  return (
    <Spoiler maxHeight={132} showLabel={t('Show more')} hideLabel={t('Show less')}>
      <Code block {...{ [mark]: '' }} data-json={v.json || undefined} className="deck-pre">{v.text}</Code>
    </Spoiler>
  );
}

// At is the time of a line, the date only when it is not today, with the whole of it on hover.
function At({ at }: { at: string }) {
  const d = new Date(at);
  const today = d.toDateString() === new Date().toDateString();
  const text = today ? d.toLocaleTimeString(locale(), { hour: '2-digit', minute: '2-digit', second: '2-digit' })
    : d.toLocaleString(locale(), { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });
  return <Text size="xs" c="dimmed" ml="auto" className="deck-fixed" title={d.toLocaleString(locale())}>{text}</Text>;
}

// Live is the head of a log still going: how long it runs and how many steps it made.
function Live({ since, steps }: { since: string; steps: number }) {
  const { t } = useTranslation();
  const now = useClock(1000);
  return (
    <Group gap="xs" className={s.live} data-log-live>
      <IconActivity size={15} color="var(--mantine-color-green-7)" aria-hidden />
      <Text size="xs" c="dimmed">
        {t('going')} · {formatted(Math.max(0, (now - Date.parse(since)) / 1000), { format: 'duration' })}{steps > 0 ? ' · ' + t('Steps: {{count}}', { count: steps }) : ''}
      </Text>
    </Group>
  );
}

// Say is the line the owner writes to the agent of a process, a message while it goes or a rework once it ended, with
// files of the project attached when it says which.
function Say({ act, project }: { act: Action; project?: string }) {
  const { busy, send, error, clear } = usePress(act);
  return (
    <Failed error={error} onClose={clear}>
      <div data-log-say-box>
        <ActionInput act={act} busy={busy} attach={project}
          onSend={async (text, files) => {
            const r = await send({ [act.input ?? 'text']: text, ...(files ? { files } : {}) });
            return !!r && !r.error;
          }} />
      </div>
    </Failed>
  );
}

// Owner is a message of the owner among the lines, with whether the agent took it and, while not, its delete.
// STATUS and KINDS are the words of the state of a message of the owner and of the kind of a line.
const STATUS: Record<string, string> = { waiting: 'not taken yet', taken: 'taken', running: 'going' };
// MARKS are the icons of the kinds of lines.
const MARKS: Record<string, typeof IconTool> = { message: IconMessage, thought: IconBulb, tool: IconTool, stderr: IconTerminal2, denied: IconBan, warning: IconAlertTriangle };
const KINDS: Record<string, string> = { message: 'Agent', thought: 'Thinking', tool: 'Tool', rate_limit: 'Limit', stderr: 'stderr', denied: 'Refused', owner: 'You', deck: 'deck' };

function Owner({ l }: { l: Line }) {
  const { t } = useTranslation();
  return (
    <Stack gap={4} align="flex-end" data-line="owner" data-status={l.status}>
      <div className={s.owner}><Text size="sm" className="deck-pre">{l.text}</Text></div>
      <Group gap={6}>
        <Text size="xs" c="dimmed">{t(STATUS[l.status ?? 'taken'] ?? l.status ?? '')}</Text>
        <At at={l.at} />
        {l.text && <CopyText text={l.text} data-log-copy />}
        {l.delete && <ActionButton act={l.delete} />}
      </Group>
    </Stack>
  );
}

// Call is a tool call as one line, its icon and the tool's name, that unfolds to its input and how it ended.
function Call({ l, end }: { l: Line; end?: Line }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const failed = end?.status === 'failed';
  const Chevron = open ? IconChevronDown : IconChevronRight;
  return (
    <Stack gap={4} miw={0} data-line="tool" data-open={open || undefined} data-failed={failed || undefined}>
      <UnstyledButton className={s.call} onClick={() => setOpen(!open)} aria-expanded={open} data-log-call>
        <Group gap={6} wrap="nowrap" miw={0}>
          <Chevron size={14} aria-hidden />
          <IconTool size={15} color={failed ? 'var(--mantine-color-red-7)' : undefined} aria-label={t('Tool')} />
          <Text size="sm" ff="monospace" truncate>{l.title || t('Tool')}</Text>
          {failed && <Badge size="xs" variant="light" color="red" className="deck-fixed">{t('failed')}</Badge>}
          <At at={l.at} />
        </Group>
      </UnstyledButton>
      <Collapse expanded={open} w="100%">
        <Stack gap={4} miw={0}>
          {l.text && <Raw text={l.text} mark="data-tool-input" />}
          {end?.text && <Raw text={end.text} mark="data-tool-result" />}
        </Stack>
      </Collapse>
    </Stack>
  );
}

// keysOf are the keys of lines given newest first, numbered from the oldest, so a key stays as lines come above it.
function keysOf(ls: Line[]): string[] {
  const seen = new Map<string, number>();
  const keys: string[] = [];
  for (let i = ls.length - 1; i >= 0; i--) {
    const l = ls[i];
    const base = `${l.at}|${l.kind}|${l.id ?? ''}|${l.title ?? ''}`;
    const n = (seen.get(base) ?? 0) + 1;
    seen.set(base, n);
    keys[i] = `${base}|${n}`;
  }
  return keys;
}

// useAnchor keeps the line under the reader where it is as new lines come on top, unless the reader is at the top.
function useAnchor(lines: unknown) {
  const box = useRef<HTMLDivElement>(null);
  const held = useRef<{ key: string; top: number } | null>(null);
  const hold = () => {
    const el = box.current;
    if (!el) return;
    const sc = scroller(el);
    const edge = sc === document.scrollingElement ? 0 : sc.getBoundingClientRect().top;
    if (el.getBoundingClientRect().top >= edge) {
      held.current = null;
      return;
    }
    const line = [...el.querySelectorAll<HTMLElement>('[data-key]')].find((x) => x.getBoundingClientRect().bottom > edge);
    held.current = line ? { key: line.dataset.key!, top: line.getBoundingClientRect().top } : null;
  };
  // keep scrolls by what the held line moved, then holds the line now under the reader.
  const keep = () => {
    const el = box.current;
    const h = held.current;
    if (el && h) {
      const line = [...el.querySelectorAll<HTMLElement>('[data-key]')].find((x) => x.dataset.key === h.key);
      const moved = line ? line.getBoundingClientRect().top - h.top : 0;
      if (moved) scroller(el).scrollBy(0, moved);
    }
    hold();
  };
  useLayoutEffect(keep, [lines]);
  // A line that changes its height after it is drawn moves those below it too.
  useEffect(() => {
    const on = () => hold();
    const seen = new ResizeObserver(keep);
    if (box.current) seen.observe(box.current);
    window.addEventListener('scroll', on, { capture: true, passive: true });
    return () => {
      seen.disconnect();
      window.removeEventListener('scroll', on, { capture: true });
    };
  }, []);
  return { box, held };
}

// output puts the lines of a program's stderr that come one after another into one line, in the order it wrote
// them, at the time of its last: a traceback reads top down as one block.
function output(ls: Line[]): Line[] {
  const out: Line[] = [];
  let run: Line[] = [];
  const flush = () => {
    if (run.length) out.push({ ...run[0], text: run.map((l) => l.text ?? '').reverse().join('\n') });
    run = [];
  };
  for (const l of ls) {
    if (l.kind !== 'stderr') flush();
    if (l.kind === 'stderr') run.push(l);
    else out.push(l);
  }
  flush();
  return out;
}

// LONG is how many lines a log draws whole; a longer one draws only the lines near the view.
const LONG = 60;

// OneLine is one line of the log by its kind.
function OneLine({ l, end, k }: { l: Line; end?: Line; k: string }) {
  const { t } = useTranslation();
  if (l.kind === 'owner') return <div data-key={k}><Owner l={l} /></div>;
  if (l.kind === 'tool' && l.id) return <div data-key={k}><Call l={l} end={end} /></div>;
  const Mark = MARKS[l.kind];
  return (
    <Stack data-key={k} gap={4} miw={0} data-line={l.kind}>
      <Group gap="xs" wrap="nowrap" miw={0}>
        <Badge size="xs" variant="light" color={l.kind === 'denied' ? 'red' : 'gray'} className="deck-fixed"
          leftSection={Mark ? <Mark size={11} stroke={2} /> : undefined}>{t(KINDS[l.kind] ?? l.kind)}</Badge>
        {l.title && <Text size="xs" ff="monospace" truncate>{l.title}</Text>}
        <At at={l.at} />
        {l.text && (l.kind === 'message' || l.kind === 'deck') && <CopyText text={l.text} data-log-copy />}
      </Group>
      {l.text && (l.kind === 'message' ? <Markdown text={l.text} />
        : l.kind === 'thought' ? <Spoiler maxHeight={72} showLabel={t('Show more')} hideLabel={t('Show less')}><Text size="sm" c="dimmed" fs="italic" className="deck-pre">{l.text}</Text></Spoiler>
        : <Raw text={l.text} mark="data-tool-input" />)}
    </Stack>
  );
}

// LogLines are the lines of a run, newest first, a long log only those near the view and the one held under the reader;
// new lines keep the line under a reader below the top in place.
function LogLines({ d }: { d: Data }) {
  const lines = d.lines ?? [];
  const { box, held } = useAnchor(d.lines);
  const list = useRef<HTMLDivElement>(null);
  const [margin, setMargin] = useState(0);
  const done = new Map(lines.filter((l) => l.kind === 'tool_update' && l.id).map((l) => [l.id, l]));
  const shown = output(lines.filter((l) => l.kind !== 'tool_update' || !l.id));
  const keys = keysOf(shown);
  const long = shown.length > LONG;
  const v = useVirtualizer({
    count: long ? shown.length : 0, estimateSize: () => 64, overscan: 6, scrollMargin: margin,
    getScrollElement: () => scroller(box.current), getItemKey: (i) => keys[i],
    rangeExtractor: (r) => {
      const i = held.current ? keys.indexOf(held.current.key) : -1;
      const out = defaultRangeExtractor(r);
      return i < 0 || out.includes(i) ? out : [...out, i].sort((a, b) => a - b);
    },
  });
  // useAnchor keeps the line under the reader in place as lines above it change.
  v.shouldAdjustScrollPositionOnItemSizeChange = () => false;
  // The list's top in the box that scrolls moves with what stands above it.
  useLayoutEffect(() => {
    const el = list.current;
    if (!el) return;
    const sc = scroller(el);
    const edge = sc === document.scrollingElement ? 0 : sc.getBoundingClientRect().top;
    const m = el.getBoundingClientRect().top - edge + sc.scrollTop;
    if (Math.abs(m - margin) > 0.5) setMargin(m);
  });
  const line = (i: number) => {
    const l = shown[i];
    return <OneLine key={keys[i]} k={keys[i]} l={l} end={l.kind === 'tool' && l.id ? done.get(l.id) : undefined} />;
  };
  return (
    <Stack gap="sm" ref={box} className={s.log}>
      {d.since && <Live since={d.since} steps={lines.filter((l) => l.kind === 'tool').length} />}
      {d.say && <Say act={d.say} project={d.attach} />}
      {!long ? shown.map((_, i) => line(i)) : (
        <div ref={list} style={{ height: v.getTotalSize(), position: 'relative' }} data-log-virtual>
          {v.getVirtualItems().map((r) => (
            <div key={r.key} ref={v.measureElement} data-index={r.index}
              style={{ position: 'absolute', top: 0, left: 0, right: 0, transform: `translateY(${r.start - v.options.scrollMargin}px)`, paddingBottom: 'var(--mantine-spacing-sm)' }}>
              {line(r.index)}
            </div>
          ))}
        </div>
      )}
    </Stack>
  );
}

export const logPlain = plain('log', (_, d) => <LogLines d={d} />);
