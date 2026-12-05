import { createContext, useContext, useState } from 'react';
import { Button, Group, Text, Tooltip, UnstyledButton } from '@mantine/core';
import { IconArrowUpRight, IconChevronDown, IconChevronUp, IconCurrencyDollar } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import type { Action } from '../lib/catalog.gen';
import type { ChatData } from './chatData';
import { useClock } from '../hooks/useClock';
import { clock, toneColor } from '../lib/format';
import { ActionIconButton } from '../ui/actions/ActionIconButton';
import { Deki, DekiHead, turnPose, useMascot } from '../ui/deki/Deki';
import { Glyph } from '../ui/Glyph';
import { Logo } from '../ui/logo/Logo';
import { usePress } from '../ui/actions/usePress';
import s from './chat.module.css';

type TurnValue = NonNullable<ChatData['turn']>;
type Proc = NonNullable<TurnValue['processes']>[number];

// PaidModels are the models priced in deck's settings, by name, for the marks of the chat.
export const PaidModels = createContext<Record<string, boolean>>({});

// PaidSign is the sign of a model that costs money a call.
export function PaidSign({ size = 12 }: { size?: number }) {
  const { t } = useTranslation();
  return <span className={s.paid} role="img" aria-label={t('Paid model')} title={t('Paid model')} data-paid><IconCurrencyDollar size={size} /></span>;
}

// ModelMark is a model as its mark, its full name on hover, with the sign of a paid one.
export function ModelMark({ name, logo, size = 14 }: { name: string; logo?: string; size?: number }) {
  const paid = useContext(PaidModels);
  return (
    <Tooltip label={name} withinPortal>
      <span className={s.modelMark} role="img" aria-label={name} data-model-mark={name}>
        <Logo names={logo || name} size={size} />
        {paid[name] && <PaidSign size={size - 2} />}
      </span>
    </Tooltip>
  );
}

const firstLine = (text?: string) => (text ?? '').split('\n').find((x) => x.trim())?.trim() ?? '';

type Call = { key: string; mark: string; doing?: string; title: string; failed?: boolean };

// calls are the calls of the log, one line each: what it does and how it ended.
function calls(lines: TurnValue['lines']): Call[] {
  const ended = new Map(lines.filter((l) => l.kind === 'tool_update' && l.id).map((l) => [l.id!, l.status]));
  return lines.map((l, i) => ({ l, i })).filter(({ l }) => l.kind === 'tool' && (l.title || l.doing)).map(({ l, i }) => {
    const status = l.id ? ended.get(l.id) : undefined;
    return { key: String(i), mark: status === 'failed' ? '✗' : status ? '✓' : '›', doing: l.doing, title: l.title ?? '', failed: status === 'failed' };
  });
}

// calling is the call of the log still going, which says what the turn does now; none while it thinks or speaks.
function calling(lines: TurnValue['lines']): TurnValue['lines'][number] | undefined {
  const ended = new Set(lines.filter((l) => l.kind === 'tool_update' && l.id && l.status).map((l) => l.id));
  const last = [...lines].reverse().find((l) => l.kind === 'tool' || l.kind === 'message');
  return last?.kind === 'tool' && !(last.id && ended.has(last.id)) ? last : undefined;
}

// lastSaid is the first line of what the agent said last on the way.
const lastSaid = (lines: TurnValue['lines']) => lines.filter((l) => l.kind === 'message').map((l) => firstLine(l.text)).filter(Boolean).pop();

// dot is the color of a process's dot by its tone, grey without one.
const dot = (tone?: string | null) => {
  const c = toneColor(tone);
  return c && c !== 'dimmed' ? `var(--mantine-color-${c}-filled)` : 'var(--mantine-color-gray-5)';
};

// Processes are the processes a reply started folded in one line, how many with a dot of each in the color of its
// state, that opens into a line each with the button that opens its log.
export function Processes({ list }: { list: Proc[] }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  if (!list.length) return null;
  return (
    <div className={s.procs} data-turn-processes={list.length}>
      <UnstyledButton className={s.procsFold} onClick={() => setOpen(!open)} aria-expanded={open} data-turn-processes-fold>
        <Text span size="xs" c="dimmed">{t('Processes: {{count}}', { count: list.length })}</Text>
        <span className={s.procDots}>
          {list.map((p) => <span key={p.id} className={s.procDot} style={{ background: dot(p.tone) }}
            title={`${p.project}.${p.command}: ${p.word ?? p.state}`} data-process-dot={p.tone} />)}
        </span>
        {open ? <IconChevronUp size={13} /> : <IconChevronDown size={13} />}
      </UnstyledButton>
      {open && list.map((p) => (
        <Group key={p.id} gap={6} wrap="nowrap" className={s.proc} data-process={p.id}>
          <Text size="xs" ff="monospace" truncate className="deck-grow">{p.project}.{p.command}</Text>
          <Text size="xs" c={toneColor(p.tone) ?? 'dimmed'} data-process-tone={p.tone}>{p.word}</Text>
          <ActionIconButton act={p.open} variant="subtle" icon={<IconArrowUpRight size={13} />} />
        </Group>
      ))}
    </div>
  );
}

// Stop is the red word that stops the reply.
function Stop({ act }: { act: Action }) {
  const { t } = useTranslation();
  const { busy, send } = usePress(act);
  return <Button size="compact-xs" color="red" variant="light" loading={busy} onClick={() => void send()} data-verb="stop">{t('Stop')}</Button>;
}

// Turn is the reply going on in one line: what it does now with a timer, the mark of its model and Stop; a press on
// the line opens its calls, one line each, and the processes it started.
export function Turn({ turn }: { turn: TurnValue }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const log = usePress(turn.open ?? {});
  const running = turn.state === 'running';
  const mascot = useMascot();
  const lines = calls(turn.lines);
  const procs = turn.processes ?? [];
  const tick = useClock(1000, running);
  const started = turn.started_at ? Date.parse(turn.started_at) : NaN;
  const now = calling(turn.lines);
  const head = turn.waits || !running ? turn.word : now?.doing ?? lastSaid(turn.lines) ?? t(mascot ? 'Deki is working' : 'The master is working');
  const more = lines.length > 0 || procs.length > 0;
  return (
    <div className={s.turn} data-turn={turn.state}>
      <div className={s.turnHead} data-turn-head data-live={running || undefined} data-open={open || undefined}>
        <UnstyledButton className={s.turnFold} disabled={!more} onClick={() => setOpen(!open)} aria-expanded={more ? open : undefined} data-turn-fold={more || undefined}>
          <span className={s.turnMark}>
            {!mascot ? <Glyph busy={running} /> : running || turn.waits ? <Deki pose={turnPose(!!turn.waits, now?.act)} size={26} />
              : <DekiHead size={24} />}
          </span>
          <Text size="sm" fw={600} truncate className="deck-grow" c={running && !turn.waits ? undefined : toneColor(turn.tone)} data-turn-now>{head}</Text>
          {running && !Number.isNaN(started) && <Text size="xs" c="dimmed" className={s.turnFact} data-turn-timer>{clock(Math.max(0, (tick - started) / 1000))}</Text>}
          {turn.provider && <span className={s.turnModel} data-turn-model={turn.provider}><ModelMark name={turn.provider} logo={turn.logo} /></span>}
          {more && <span className={s.turnChevron} aria-hidden>{open ? <IconChevronUp size={14} /> : <IconChevronDown size={14} />}</span>}
        </UnstyledButton>
        {turn.stop && <Stop act={turn.stop} />}
      </div>
      {open && (
        <div className={s.turnBody} data-turn-open>
          {lines.length > 0 && (
            <div className={s.log} data-turn-log>
              <div className={s.logLines} role={turn.open ? 'button' : undefined} tabIndex={turn.open ? 0 : undefined}
                aria-label={turn.open ? t('Open the whole log') : undefined} title={turn.open ? t('Open the whole log') : undefined}
                onClick={() => turn.open && void log.send()} onKeyDown={(e) => { if (turn.open && (e.key === 'Enter' || e.key === ' ')) { e.preventDefault(); void log.send(); } }}>
                {lines.map((l) => (
                  <div key={l.key} className={s.logLine} data-failed={l.failed || undefined} data-turn-line>
                    {l.mark} {l.doing && <span className={s.callDoing}>{l.doing}</span>}{l.doing && l.title ? ' · ' : ''}{l.title}
                  </div>
                ))}
              </div>
              {turn.open && <div className={s.logButtons}><ActionIconButton act={turn.open} variant="default" icon={<IconArrowUpRight size={15} />} /></div>}
            </div>
          )}
          <Processes list={procs} />
        </div>
      )}
    </div>
  );
}
